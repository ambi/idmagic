package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// TenantRepository (Tenancy)。クエリは sqlc 生成; Pool は DBTX を
// 構造的に満たす。
type TenantRepository struct{ Pool sharedpg.DB }

func (r *TenantRepository) FindByID(ctx context.Context, id string) (*tenancydomain.Tenant, error) {
	// URL のパスなど外部から来た ID が UUID の形でなければ、そのテナントはない。
	if !sharedpg.IsUUIDText(id) {
		return nil, nil
	}
	row, err := New(r.Pool).FindTenantByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return tenantFromRow(row)
}

func (r *TenantRepository) FindByRealm(ctx context.Context, realm string) (*tenancydomain.Tenant, error) {
	row, err := New(r.Pool).FindTenantByRealm(ctx, realm)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return tenantFromRow(row)
}

func (r *TenantRepository) FindAll(ctx context.Context) ([]*tenancydomain.Tenant, error) {
	rows, err := New(r.Pool).FindAllTenants(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*tenancydomain.Tenant, 0, len(rows))
	for _, row := range rows {
		tenant, err := tenantFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, tenant)
	}
	return out, nil
}

func (r *TenantRepository) ListPage(ctx context.Context, page tenantports.TenantPage) ([]*tenancydomain.Tenant, error) {
	var rows []*Tenant
	var err error
	limit := page.Limit
	if limit <= 0 || limit > math.MaxInt32 {
		limit = math.MaxInt32
	}
	if page.Backward {
		params := ListTenantsPageBeforeParams{PageLimit: int32(limit)}
		if page.AfterID != "" {
			params.BeforeID = pgtype.Text{String: page.AfterID, Valid: true}
		}
		rows, err = New(r.Pool).ListTenantsPageBefore(ctx, params)
		if err == nil {
			slices.Reverse(rows)
		}
	} else {
		params := ListTenantsPageAfterParams{PageLimit: int32(limit)}
		if page.AfterID != "" {
			params.AfterID = pgtype.Text{String: page.AfterID, Valid: true}
		}
		rows, err = New(r.Pool).ListTenantsPageAfter(ctx, params)
	}
	if err != nil {
		return nil, err
	}
	out := make([]*tenancydomain.Tenant, 0, len(rows))
	for _, row := range rows {
		tenant, err := tenantFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, tenant)
	}
	return out, nil
}

func (r *TenantRepository) Create(ctx context.Context, tenant *tenancydomain.Tenant) error {
	if err := tenant.Validate(); err != nil {
		return err
	}
	override, err := marshalPolicyOverride(tenant.PasswordPolicyOverride)
	if err != nil {
		return err
	}
	return New(r.Pool).CreateTenant(ctx, CreateTenantParams{
		ID:            tenant.ID,
		Realm:         tenant.Realm,
		DisplayName:   tenant.DisplayName,
		Status:        string(tenant.Status),
		DefaultLocale: textPtrOrNil(tenant.DefaultLocale),
		// ゼロ値の Tenant を 'path' として書く。列は NOT NULL なので、空文字列を
		// そのまま渡すと CHECK 制約で落ちる。
		EndpointStyle:           string(tenant.EffectiveEndpointStyle()),
		PasswordPolicyOverride:  override,
		PasswordPolicyUpdatedAt: timestamptzOrNil(tenant.PasswordPolicyUpdatedAt),
		MaxDelegationDepth:      int4OrNil(tenant.MaxDelegationDepth),
		// 0 は「上書きの解除」ではなく「機能無効」を意味する値なので、NULL へ畳まず
		// そのまま書く (MaxDelegationDepth との違い)。
		TrustedDeviceMaxAgeSeconds: int4OrNil(tenant.TrustedDeviceMaxAgeSeconds),
		CreatedAt:                  tenant.CreatedAt,
		UpdatedAt:                  tenant.UpdatedAt,
		DisabledAt:                 timestamptzOrNil(tenant.DisabledAt),
	})
}

func (r *TenantRepository) Update(ctx context.Context, id string, change func(*tenancydomain.Tenant) (*tenancydomain.Tenant, error)) (*tenancydomain.Tenant, error) {
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (*tenancydomain.Tenant, error) {
		q := New(tx)
		if _, err := q.LockTenantForUpdate(ctx, id); errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
		bound := &TenantRepository{Pool: sharedpg.BindTransaction(tx)}
		current, err := bound.FindByID(ctx, id)
		if err != nil {
			return nil, err
		}
		updated, err := change(current)
		if err != nil {
			return nil, err
		}
		if err := updated.Validate(); err != nil {
			return nil, err
		}
		override, err := marshalPolicyOverride(updated.PasswordPolicyOverride)
		if err != nil {
			return nil, err
		}
		if err := q.UpdateTenant(ctx, UpdateTenantParams{
			ID: id, Realm: updated.Realm, DisplayName: updated.DisplayName, Status: string(updated.Status),
			DefaultLocale: textPtrOrNil(updated.DefaultLocale), EndpointStyle: string(updated.EffectiveEndpointStyle()),
			PasswordPolicyOverride: override, PasswordPolicyUpdatedAt: timestamptzOrNil(updated.PasswordPolicyUpdatedAt),
			MaxDelegationDepth: int4OrNil(updated.MaxDelegationDepth), TrustedDeviceMaxAgeSeconds: int4OrNil(updated.TrustedDeviceMaxAgeSeconds),
			UpdatedAt: updated.UpdatedAt, DisabledAt: timestamptzOrNil(updated.DisabledAt),
		}); err != nil {
			return nil, err
		}
		return bound.FindByID(ctx, id)
	})
}

func tenantFromRow(row *Tenant) (*tenancydomain.Tenant, error) {
	tenant := &tenancydomain.Tenant{
		ID:            row.ID,
		Realm:         row.Realm,
		DisplayName:   row.DisplayName,
		Status:        tenancydomain.TenantStatus(row.Status),
		EndpointStyle: tenancydomain.TenantEndpointStyle(row.EndpointStyle),
		CreatedAt:     row.CreatedAt,
		UpdatedAt:     row.UpdatedAt,
	}
	if row.DisabledAt.Valid {
		disabledAt := row.DisabledAt.Time
		tenant.DisabledAt = &disabledAt
	}
	if row.DefaultLocale.Valid && row.DefaultLocale.String != "" {
		defaultLocale := row.DefaultLocale.String
		tenant.DefaultLocale = &defaultLocale
	}
	override, err := unmarshalPolicyOverride(row.PasswordPolicyOverride)
	if err != nil {
		return nil, err
	}
	tenant.PasswordPolicyOverride = override
	if row.PasswordPolicyUpdatedAt.Valid {
		policyUpdatedAt := row.PasswordPolicyUpdatedAt.Time
		tenant.PasswordPolicyUpdatedAt = &policyUpdatedAt
	}
	if row.MaxDelegationDepth.Valid {
		depth := int(row.MaxDelegationDepth.Int32)
		tenant.MaxDelegationDepth = &depth
	}
	if row.TrustedDeviceMaxAgeSeconds.Valid {
		maxAge := int(row.TrustedDeviceMaxAgeSeconds.Int32)
		tenant.TrustedDeviceMaxAgeSeconds = &maxAge
	}
	return tenant, tenant.Validate()
}

// int4OrNil は「上書きなし」を SQL NULL に写し、解除済みと未設定を同じ行状態にする。
func int4OrNil(value *int) pgtype.Int4 {
	if value == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(*value), Valid: true} //nolint:gosec // bounded to the system ceiling by the settings use case.
}

// marshalPolicyOverride maps "no override" to SQL NULL, so a cleared override and
// one that was never set are the same row state.
func marshalPolicyOverride(override *tenancydomain.PasswordPolicyOverride) ([]byte, error) {
	if override == nil {
		return nil, nil
	}
	return json.Marshal(override)
}

func unmarshalPolicyOverride(raw []byte) (*tenancydomain.PasswordPolicyOverride, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var override tenancydomain.PasswordPolicyOverride
	if err := json.Unmarshal(raw, &override); err != nil {
		return nil, err
	}
	return &override, nil
}

// textPtrOrNil maps an unset or blank optional string to SQL NULL, so "cleared"
// and "never set" are the same row state.
func textPtrOrNil(value *string) pgtype.Text {
	if value == nil {
		return pgtype.Text{}
	}
	return textOrNil(*value)
}

func timestamptzOrNil(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func (r *TenantRepository) Discard(ctx context.Context, id string) error {
	return New(r.Pool).DiscardTenant(ctx, id)
}
