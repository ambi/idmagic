package usecases

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/notification/template"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

var (
	ErrTenantNotFound       = errors.New("tenant not found")
	ErrTenantConflict       = errors.New("tenant already exists")
	ErrInvalidTenantID      = errors.New("invalid tenant id")
	ErrDefaultTenant        = errors.New("default tenant cannot be disabled")
	ErrDisplayNameEmpty     = errors.New("display name is required")
	ErrPolicyOverrideWeaker = errors.New("password policy override is weaker than the global default")
	// ErrUnsupportedDefaultLocale はカタログが同梱翻訳を持たない locale の指定。
	// 通知が空の本文で届くより先に、保存時点で拒否する。
	ErrUnsupportedDefaultLocale = errors.New("tenant default locale has no bundled translation")
	// ErrTenantKeysUnavailable は、鍵の提供元がテナントの署名鍵を作れなかったことを表す。
	ErrTenantKeysUnavailable = errors.New("tenant signing keys are unavailable")

	errTenantKeyProvisionerMissing = errors.New("tenant key provisioner is not configured")
)

// provisionSavedTenant は保存したテナントの署名鍵の集合を始める。鍵は tenants を参照するので、
// テナントの行の後に作る。作れなければテナントを取り消し、鍵のないテナントを残さない (REQ-SIGNINGKEYS-016)。
func provisionSavedTenant(ctx context.Context, repo tenantports.TenantRepository, keys tenantports.TenantKeyProvisioner, tenantID string, now time.Time) error {
	err := errTenantKeyProvisionerMissing
	if keys != nil {
		err = keys.ProvisionTenantKeys(ctx, tenantID, now)
	}
	if err == nil {
		return nil
	}
	if discardErr := repo.Discard(ctx, tenantID); discardErr != nil {
		return errors.Join(ErrTenantKeysUnavailable, err, discardErr)
	}
	return errors.Join(ErrTenantKeysUnavailable, err)
}

// UpdateInput はテナント設定の部分更新を表す。nil のフィールドは現状維持。
// PasswordPolicyOverride にゼロ値を渡すと override を解除する (global default 継承)。
type UpdateInput struct {
	CheckCurrent           func(*tenancydomain.Tenant) error
	DisplayName            *string
	PasswordPolicyOverride *tenancydomain.PasswordPolicyOverride
	// MaxDelegationDepth は Token Exchange の act チェーン深さ上限の上書き。
	// nil は現状維持、0 は上書きの解除 (システム既定を継承)、正の値は上書き。
	// システム既定を超える値は ErrPolicyOverrideWeaker で拒否する。
	MaxDelegationDepth *int
	// TrustedDeviceMaxAgeSeconds は信頼済みデバイスの有効期間。nil は現状維持、
	// 0 は機能無効 (上書きの解除ではない)、正の値は有効化。この設定だけは既定が
	// 最も厳しい状態なので緩める方向の値を保存でき、上限超過だけを拒否する。
	TrustedDeviceMaxAgeSeconds *int
	// DefaultLocale は通知の locale 解決の第 2 段。nil は現状維持、
	// 空文字列はシステム既定へ戻す、それ以外は同梱翻訳を持つ locale のみ受け付ける。
	DefaultLocale *string
}

// PolicyFloor holds the product-wide values a password_policy_override must not
// fall below: the lowest MinLength, the highest MaxLength, and the lowest
// HistoryDepth accepted.
type PolicyFloor struct {
	MinLength    int
	MaxLength    int
	HistoryDepth int
}

// System bounds for expiry (max_age_days). Unlike length and history, stricter
// is not safer here: an extremely short rotation period only pushes users toward
// predictable patterns, and amounts to a tenant inflicting a denial of service on
// itself, while an extremely long one makes the setting meaningless. Both
// directions are rejected against a fixed range rather than the baseline values
// (REQ-TENANCY-019).
const (
	PasswordMaxAgeDaysFloor   = 30
	PasswordMaxAgeDaysCeiling = 3650
)

// EnsureDefault は default テナントがなければ作り、欠けた署名鍵の集合を作る。
// 既存の default テナントは変えず、鍵の集合だけを補う (REQ-TENANCY-003、REQ-SIGNINGKEYS-016)。
func EnsureDefault(ctx context.Context, repo tenantports.TenantRepository, keys tenantports.TenantKeyProvisioner, now time.Time) error {
	tenant, err := repo.FindByID(ctx, tenancydomain.DefaultTenantID)
	if err != nil {
		return err
	}
	now = normalizeNow(now)
	if tenant != nil {
		if keys == nil {
			return errors.Join(ErrTenantKeysUnavailable, errTenantKeyProvisionerMissing)
		}
		if err := keys.ProvisionTenantKeys(ctx, tenant.ID, now); err != nil {
			return errors.Join(ErrTenantKeysUnavailable, err)
		}
		return nil
	}
	if err := testing_tenant.Put(ctx, repo, &tenancydomain.Tenant{
		ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm, DisplayName: "Default",
		Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		return err
	}
	return provisionSavedTenant(ctx, repo, keys, tenancydomain.DefaultTenantID, now)
}

// Create は admin が指定した realm (URL slug) で新規テナントを作成する。不変 UUID キー
// (id) はサーバが採番する。realm の重複は ErrTenantConflict。テナントの署名鍵を作れなければ
// テナントを残さず ErrTenantKeysUnavailable を返す。
func Create(ctx context.Context, repo tenantports.TenantRepository, keys tenantports.TenantKeyProvisioner, realm, displayName string, now time.Time) (*tenancydomain.Tenant, error) {
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		return nil, ErrDisplayNameEmpty
	}
	id, err := spec.NewUUIDv4()
	if err != nil {
		return nil, err
	}
	tenant := &tenancydomain.Tenant{
		ID: id, Realm: strings.TrimSpace(realm), DisplayName: displayName, Status: tenancydomain.TenantStatusActive,
		EndpointStyle: tenancydomain.TenantEndpointStylePath,
		CreatedAt:     normalizeNow(now), UpdatedAt: normalizeNow(now),
	}
	// 新規 realm には DNS ラベル規則と予約語を適用する。Tenant.Validate は
	// 既存 realm を落とさないよう緩いままなので、作成経路で別に検査する。
	if err := tenancydomain.ValidateNewRealm(tenant.Realm); err != nil {
		return nil, ErrInvalidTenantID
	}
	if err := tenant.Validate(); err != nil {
		return nil, ErrInvalidTenantID
	}
	existing, err := repo.FindByRealm(ctx, tenant.Realm)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, ErrTenantConflict
	}
	if err := repo.Create(ctx, tenant); err != nil {
		return nil, err
	}
	if err := provisionSavedTenant(ctx, repo, keys, tenant.ID, tenant.CreatedAt); err != nil {
		return nil, err
	}
	return tenant, nil
}

func Update(
	ctx context.Context,
	repo tenantports.TenantRepository,
	id string,
	input UpdateInput,
	floor PolicyFloor,
	now time.Time,
) (*tenancydomain.Tenant, error) {
	return updateExisting(ctx, repo, id, func(tenant *tenancydomain.Tenant) (*tenancydomain.Tenant, error) {
		return updateTenant(tenant, input, floor, now)
	})
}

// updateExisting は最新のテナントに change を当てて保存する。テナントがなければ ErrTenantNotFound を返す。
func updateExisting(ctx context.Context, repo tenantports.TenantRepository, id string, change func(*tenancydomain.Tenant) (*tenancydomain.Tenant, error)) (*tenancydomain.Tenant, error) {
	updated, err := repo.Update(ctx, id, change)
	if err == nil && updated == nil {
		return nil, ErrTenantNotFound
	}
	return updated, err
}

func updateTenant(tenant *tenancydomain.Tenant, input UpdateInput, floor PolicyFloor, now time.Time) (*tenancydomain.Tenant, error) {
	if input.CheckCurrent != nil {
		if err := input.CheckCurrent(tenant); err != nil {
			return nil, err
		}
	}
	updated := *tenant
	if input.DisplayName != nil {
		name := strings.TrimSpace(*input.DisplayName)
		if name == "" {
			return nil, ErrDisplayNameEmpty
		}
		updated.DisplayName = name
	}
	if input.PasswordPolicyOverride != nil {
		normalized := normalizeOverride(*input.PasswordPolicyOverride)
		if normalized != nil {
			if err := enforcePolicyFloor(*normalized, floor); err != nil {
				return nil, err
			}
		}
		updated.PasswordPolicyOverride = normalized
		// Expiry is measured from this, so only an update that touches the policy
		// moves it (REQ-AUTHENTICATION-024). Moving it on a display_name update
		// would extend the grace window without end.
		policyChangedAt := normalizeNow(now)
		updated.PasswordPolicyUpdatedAt = &policyChangedAt
	}
	if input.MaxDelegationDepth != nil {
		depth := *input.MaxDelegationDepth
		switch {
		case depth == 0:
			// 上書きの解除。システム既定へ戻す。
			updated.MaxDelegationDepth = nil
		case depth < 1 || depth > tenancydomain.DefaultMaxDelegationDepth:
			// 上書きは厳しい方向にのみ働く。システム既定を超える値は認可の境界を
			// 緩めるので拒否する。1 未満は「すべての交換を拒否」という、
			// 設定として表現するつもりのない状態になるので同じく拒否する。
			return nil, ErrPolicyOverrideWeaker
		default:
			updated.MaxDelegationDepth = &depth
		}
	}
	if input.TrustedDeviceMaxAgeSeconds != nil {
		maxAge := *input.TrustedDeviceMaxAgeSeconds
		switch {
		case maxAge == 0:
			// 機能無効へ戻す。MaxDelegationDepth の 0 と違い「上書きの解除」ではなく、
			// この設定にとって最も厳しい状態そのものである。
			updated.TrustedDeviceMaxAgeSeconds = nil
		case maxAge < 0 || maxAge > tenancydomain.TrustedDeviceMaxAgeCeilingSeconds:
			return nil, ErrPolicyOverrideWeaker
		default:
			updated.TrustedDeviceMaxAgeSeconds = &maxAge
		}
	}
	if input.DefaultLocale != nil {
		requested := strings.TrimSpace(*input.DefaultLocale)
		switch {
		case requested == "":
			updated.DefaultLocale = nil
		case template.LocaleSupported(requested):
			updated.DefaultLocale = &requested
		default:
			return nil, ErrUnsupportedDefaultLocale
		}
	}
	t := normalizeNow(now)
	updated.UpdatedAt = t
	return &updated, nil
}

func normalizeOverride(o tenancydomain.PasswordPolicyOverride) *tenancydomain.PasswordPolicyOverride {
	result := tenancydomain.PasswordPolicyOverride{}
	anyOverride := false
	if o.MinLength != nil && *o.MinLength > 0 {
		v := *o.MinLength
		result.MinLength = &v
		anyOverride = true
	}
	if o.MaxLength != nil && *o.MaxLength > 0 {
		v := *o.MaxLength
		result.MaxLength = &v
		anyOverride = true
	}
	if o.HistoryDepth != nil && *o.HistoryDepth > 0 {
		v := *o.HistoryDepth
		result.HistoryDepth = &v
		anyOverride = true
	}
	if o.MaxAgeDays != nil && *o.MaxAgeDays > 0 {
		v := *o.MaxAgeDays
		result.MaxAgeDays = &v
		anyOverride = true
	}
	if !anyOverride {
		return nil
	}
	return &result
}

func enforcePolicyFloor(o tenancydomain.PasswordPolicyOverride, floor PolicyFloor) error {
	if o.MinLength != nil && floor.MinLength > 0 && *o.MinLength < floor.MinLength {
		return ErrPolicyOverrideWeaker
	}
	if o.MaxLength != nil && floor.MaxLength > 0 && *o.MaxLength > floor.MaxLength {
		return ErrPolicyOverrideWeaker
	}
	if o.HistoryDepth != nil && floor.HistoryDepth > 0 && *o.HistoryDepth < floor.HistoryDepth {
		return ErrPolicyOverrideWeaker
	}
	if o.MaxAgeDays != nil &&
		(*o.MaxAgeDays < PasswordMaxAgeDaysFloor || *o.MaxAgeDays > PasswordMaxAgeDaysCeiling) {
		return ErrPolicyOverrideWeaker
	}
	return nil
}

func SetDisabled(ctx context.Context, repo tenantports.TenantRepository, id string, disabled bool, now time.Time) (*tenancydomain.Tenant, error) {
	if id == tenancydomain.DefaultTenantID && disabled {
		return nil, ErrDefaultTenant
	}
	t := normalizeNow(now)
	return updateExisting(ctx, repo, id, func(tenant *tenancydomain.Tenant) (*tenancydomain.Tenant, error) {
		switch {
		case !disabled:
			tenant.Status, tenant.DisabledAt = tenancydomain.TenantStatusActive, nil
		case tenant.Status != tenancydomain.TenantStatusDisabled:
			// disabled_at は無効化が始まった時刻なので、すでに無効なテナントでは動かさない。
			tenant.Status, tenant.DisabledAt = tenancydomain.TenantStatusDisabled, &t
		}
		tenant.UpdatedAt = t
		return tenant, nil
	})
}

// SetEndpointStyle はテナントの正規ロケーションを切り替える破壊的操作。
// 通常の Update に混ぜないことで、呼び出し側が issuer / RP ID / cookie scope の変更を
// 明示的に扱うことを強制する。
func SetEndpointStyle(
	ctx context.Context,
	repo tenantports.TenantRepository,
	id string,
	style tenancydomain.TenantEndpointStyle,
	baseDomain string,
	now time.Time,
) (*tenancydomain.Tenant, error) {
	if err := tenancydomain.ValidateEndpointStyleSelectable(style, baseDomain); err != nil {
		return nil, err
	}
	return updateExisting(ctx, repo, id, func(tenant *tenancydomain.Tenant) (*tenancydomain.Tenant, error) {
		tenant.EndpointStyle, tenant.UpdatedAt = style, normalizeNow(now)
		return tenant, nil
	})
}

func normalizeNow(now time.Time) time.Time {
	if now.IsZero() {
		return clock.Now()
	}
	return now.UTC()
}
