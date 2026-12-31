package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
	workloadports "github.com/ambi/idmagic/idmagic/workloadidentity/internal/ports"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// WorkloadTrustBundleRepository は WorkloadTrustBundle を PostgreSQL に
// 永続化する。すべての参照はテナント境界に閉じる。クエリは sqlc 生成。
type WorkloadTrustBundleRepository struct{ Pool sharedpg.DB }

func textPtrOrNil(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

func textOrNilPtr(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func timestamptzPtrOrNil(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	tm := t.Time
	return &tm
}

func timestamptzOrNilPtr(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func trustBundleFromRow(row *WorkloadTrustBundle) (*workloaddomain.WorkloadTrustBundle, error) {
	b := &workloaddomain.WorkloadTrustBundle{
		ID: row.ID, TenantID: row.TenantID, Name: row.Name,
		Profile:     workloaddomain.WorkloadTrustBundleProfile(row.Profile),
		TrustDomain: row.TrustDomain, Issuer: row.Issuer.String, JWKSURI: textPtrOrNil(row.JwksUri),
		MaxSubjectTokenTTLSeconds: int(row.MaxSubjectTokenTtlSeconds),
		IncludeSubjectInTokens:    row.IncludeSubjectInTokens,
		Status:                    workloaddomain.WorkloadTrustBundleStatus(row.Status),
		CreatedAt:                 row.CreatedAt, UpdatedAt: &row.UpdatedAt,
		JWKSCachedAt: timestamptzPtrOrNil(row.JwksCachedAt),
	}
	if len(row.Jwks) > 0 {
		var jwks map[string]any
		if err := json.Unmarshal(row.Jwks, &jwks); err != nil {
			return nil, err
		}
		b.JWKS = jwks
	}
	if len(row.JwksCached) > 0 {
		if err := json.Unmarshal(row.JwksCached, &b.JWKSCached); err != nil {
			return nil, err
		}
	}
	if err := json.Unmarshal(row.AcceptedAudiences, &b.AcceptedAudiences); err != nil {
		return nil, err
	}
	return b, b.Validate()
}

func (r *WorkloadTrustBundleRepository) ListAll(ctx context.Context, tenantID string) ([]*workloaddomain.WorkloadTrustBundle, error) {
	rows, err := New(r.Pool).ListWorkloadTrustBundlesByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]*workloaddomain.WorkloadTrustBundle, 0, len(rows))
	for _, row := range rows {
		b, err := trustBundleFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

func (r *WorkloadTrustBundleRepository) FindByID(ctx context.Context, tenantID, id string) (*workloaddomain.WorkloadTrustBundle, error) {
	// UUID の形でない ID の行はない。
	if !sharedpg.IsUUIDText(id) {
		return nil, nil
	}
	row, err := New(r.Pool).FindWorkloadTrustBundleByID(ctx, FindWorkloadTrustBundleByIDParams{TenantID: tenantID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return trustBundleFromRow(row)
}

func (r *WorkloadTrustBundleRepository) FindByIssuer(ctx context.Context, tenantID, issuer string) (*workloaddomain.WorkloadTrustBundle, error) {
	row, err := New(r.Pool).FindWorkloadTrustBundleByIssuer(ctx, FindWorkloadTrustBundleByIssuerParams{TenantID: tenantID, Issuer: pgtype.Text{String: issuer, Valid: issuer != ""}})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return trustBundleFromRow(row)
}

func (r *WorkloadTrustBundleRepository) FindSPIFFEByTrustDomain(ctx context.Context, tenantID, trustDomain string) (*workloaddomain.WorkloadTrustBundle, error) {
	row, err := New(r.Pool).FindSPIFFEWorkloadTrustBundleByTrustDomain(ctx, FindSPIFFEWorkloadTrustBundleByTrustDomainParams{TenantID: tenantID, TrustDomain: trustDomain})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return trustBundleFromRow(row)
}

// trustBundleJSON は、JSONB の列に書く値である。
type trustBundleJSON struct{ audiences, jwks, cached []byte }

func trustBundleJSONOf(b *workloaddomain.WorkloadTrustBundle) (out trustBundleJSON, err error) {
	audiences := b.AcceptedAudiences
	if audiences == nil {
		audiences = []string{}
	}
	if out.audiences, err = json.Marshal(audiences); err != nil {
		return out, err
	}
	if b.JWKS != nil {
		if out.jwks, err = json.Marshal(b.JWKS); err != nil {
			return out, err
		}
	}
	if b.JWKSCached != nil {
		out.cached, err = json.Marshal(b.JWKSCached)
	}
	return out, err
}

// updatedAtOr は、作成したばかりで更新のない行に、作成の時刻を更新の時刻として記録する。
func updatedAtOr(updatedAt *time.Time, createdAt time.Time) time.Time {
	if updatedAt == nil {
		return createdAt
	}
	return *updatedAt
}

func (r *WorkloadTrustBundleRepository) Create(ctx context.Context, b *workloaddomain.WorkloadTrustBundle) error {
	if err := b.Validate(); err != nil {
		return err
	}
	columns, err := trustBundleJSONOf(b)
	if err != nil {
		return err
	}
	return New(r.Pool).CreateWorkloadTrustBundle(ctx, CreateWorkloadTrustBundleParams{
		ID: b.ID, TenantID: b.TenantID, Name: b.Name, Profile: string(b.Profile), TrustDomain: b.TrustDomain,
		Issuer:  pgtype.Text{String: b.Issuer, Valid: b.Issuer != ""},
		JwksUri: textOrNilPtr(b.JWKSURI), Jwks: columns.jwks, AcceptedAudiences: columns.audiences,
		MaxSubjectTokenTtlSeconds: int32(b.MaxSubjectTokenTTLSeconds), //nolint:gosec // G115: TTL seconds is admin-configured and validated positive, well under int32 max
		IncludeSubjectInTokens:    b.IncludeSubjectInTokens,
		Status:                    string(b.Status),
		CreatedAt:                 b.CreatedAt, UpdatedAt: updatedAtOr(b.UpdatedAt, b.CreatedAt),
		JwksCachedAt: timestamptzOrNilPtr(b.JWKSCachedAt), JwksCached: columns.cached,
	})
}

func (r *WorkloadTrustBundleRepository) Update(ctx context.Context, tenantID, id string, change workloadports.TrustBundleChange) (*workloaddomain.WorkloadTrustBundle, error) {
	if !sharedpg.IsUUIDText(id) {
		return nil, nil
	}
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (*workloaddomain.WorkloadTrustBundle, error) {
		q := New(tx)
		key := LockWorkloadTrustBundleParams{TenantID: tenantID, ID: id}
		if _, err := q.LockWorkloadTrustBundle(ctx, key); errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
		row, err := q.FindWorkloadTrustBundleByID(ctx, FindWorkloadTrustBundleByIDParams(key))
		if err != nil {
			return nil, err
		}
		b, err := trustBundleFromRow(row)
		if err != nil {
			return nil, err
		}
		changed, err := change(b)
		if err != nil {
			return nil, err
		}
		if !changed {
			return b, nil
		}
		if err := b.Validate(); err != nil {
			return nil, err
		}
		columns, err := trustBundleJSONOf(b)
		if err != nil {
			return nil, err
		}
		if err := q.UpdateWorkloadTrustBundle(ctx, UpdateWorkloadTrustBundleParams{
			TenantID: tenantID, ID: id, Name: b.Name,
			JwksUri: textOrNilPtr(b.JWKSURI), Jwks: columns.jwks, AcceptedAudiences: columns.audiences,
			MaxSubjectTokenTtlSeconds: int32(b.MaxSubjectTokenTTLSeconds), //nolint:gosec // G115: TTL seconds is admin-configured and validated positive, well under int32 max
			IncludeSubjectInTokens:    b.IncludeSubjectInTokens,
			Status:                    string(b.Status),
			UpdatedAt:                 updatedAtOr(b.UpdatedAt, b.CreatedAt),
			JwksCachedAt:              timestamptzOrNilPtr(b.JWKSCachedAt), JwksCached: columns.cached,
		}); err != nil {
			return nil, err
		}
		return b, nil
	})
}

func (r *WorkloadTrustBundleRepository) RecordJWKSFetched(ctx context.Context, tenantID, id string, jwksURI *string, fetched workloaddomain.JWKSSnapshot) error {
	if !sharedpg.IsUUIDText(id) {
		return nil
	}
	keys := fetched.Keys
	if keys == nil {
		keys = []map[string]any{}
	}
	keysJSON, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	return New(r.Pool).RecordWorkloadTrustBundleJWKSFetched(ctx, RecordWorkloadTrustBundleJWKSFetchedParams{
		TenantID: tenantID, ID: id, JwksUri: textOrNilPtr(jwksURI),
		FetchedAt: timestamptzOrNilPtr(&fetched.FetchedAt), Keys: keysJSON,
	})
}

func (r *WorkloadTrustBundleRepository) Delete(ctx context.Context, tenantID, id string) error {
	if !sharedpg.IsUUIDText(id) {
		return nil
	}
	return New(r.Pool).DeleteWorkloadTrustBundle(ctx, DeleteWorkloadTrustBundleParams{TenantID: tenantID, ID: id})
}
