package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
	"github.com/jackc/pgx/v5"
)

type WAGRepository struct{ Pool sharedpg.DB }

func (r *WAGRepository) Settings(ctx context.Context, tenantID string) (workloaddomain.WAGSettings, error) {
	row, err := New(r.Pool).GetWAGSettings(ctx, tenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		return workloaddomain.WAGSettings{}, nil
	}
	return wagSettingsFromRow(row, err)
}

func (r *WAGRepository) SetEnabled(ctx context.Context, tenantID string, enabled bool) (workloaddomain.WAGSettings, error) {
	return wagSettingsFromRow(New(r.Pool).SetWAGSettings(ctx, SetWAGSettingsParams{TenantID: tenantID, Enabled: enabled}))
}

func wagSettingsFromRow(row *WorkloadWagSetting, err error) (workloaddomain.WAGSettings, error) {
	if err != nil {
		return workloaddomain.WAGSettings{}, err
	}
	return workloaddomain.WAGSettings{Enabled: row.Enabled, Revision: row.Revision}, nil
}

func (r *WAGRepository) List(ctx context.Context, tenantID string) ([]workloaddomain.WAGProvider, error) {
	return wagProvidersFromRows(New(r.Pool).ListWAGProviders(ctx, tenantID))
}

func (r *WAGRepository) FindByIssuer(ctx context.Context, tenantID, issuer string) ([]workloaddomain.WAGProvider, error) {
	return wagProvidersFromRows(New(r.Pool).FindWAGProvidersByIssuer(ctx, FindWAGProvidersByIssuerParams{TenantID: tenantID, Issuer: issuer}))
}

func (r *WAGRepository) Find(ctx context.Context, tenantID, id string) (*workloaddomain.WAGProvider, error) {
	if !sharedpg.IsUUIDText(id) {
		return nil, nil
	}
	row, err := New(r.Pool).FindWAGProvider(ctx, FindWAGProviderParams{TenantID: tenantID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return wagProviderFromRow(row)
}

func (r *WAGRepository) Create(ctx context.Context, provider workloaddomain.WAGProvider) error {
	partition, err := json.Marshal(provider.IssuerPartition)
	if err != nil {
		return err
	}
	keys, policies, err := encodeWAGProviderSettings(provider)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		queries := New(tx)
		if err := queries.EnsureWAGSettings(ctx, provider.TenantID); err != nil {
			return err
		}
		if err := queries.LockWAGSettingsForProviderCreation(ctx, provider.TenantID); err != nil {
			return err
		}
		existing, err := wagProvidersFromRows(queries.FindWAGProvidersByIssuer(ctx, FindWAGProvidersByIssuerParams{TenantID: provider.TenantID, Issuer: provider.Issuer}))
		if err != nil {
			return err
		}
		if slices.ContainsFunc(existing, provider.OverlapsIssuer) {
			return workloaddomain.ErrWAGProviderOverlap
		}
		return queries.CreateWAGProvider(ctx, CreateWAGProviderParams{
			ID: provider.ID, TenantID: provider.TenantID, Name: provider.Name, Issuer: provider.Issuer,
			Profile: string(provider.Profile), IssuerPartition: partition, AudienceTenant: provider.AudienceTenant,
			Jwks: keys, JwksUri: provider.JWKSURI,
			Policies: policies, Enabled: provider.Enabled, Revision: provider.Revision,
		})
	})
}

func (r *WAGRepository) Update(ctx context.Context, provider workloaddomain.WAGProvider) (bool, error) {
	keys, policies, err := encodeWAGProviderSettings(provider)
	if err != nil {
		return false, err
	}
	count, err := New(r.Pool).UpdateWAGProvider(ctx, UpdateWAGProviderParams{
		Name: provider.Name, Jwks: keys, JwksUri: provider.JWKSURI, Policies: policies, Enabled: provider.Enabled,
		TenantID: provider.TenantID, ID: provider.ID, Revision: provider.Revision,
	})
	return count == 1, err
}

func (r *WAGRepository) CommitRedemption(ctx context.Context, grant workloaddomain.VerifiedWAG, now time.Time) (workloaddomain.WAGCommitResult, error) {
	result := workloaddomain.WAGTrustChanged
	err := pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		queries := New(tx)
		settings, err := queries.ShareWAGSettings(ctx, grant.TenantID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if !settings.Enabled || settings.Revision != grant.SettingsRevision {
			return nil
		}
		provider, err := queries.ShareWAGProvider(ctx, ShareWAGProviderParams{TenantID: grant.TenantID, ID: grant.ProviderID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if !provider.Enabled || provider.Revision != grant.ProviderRevision {
			return nil
		}
		count, err := queries.ReserveWAGRedemption(ctx, ReserveWAGRedemptionParams{
			TenantID: grant.TenantID, ReplayKey: grant.ReplayKey(), ExpiresAt: grant.ExpiresAt, CheckedAt: now,
		})
		if err != nil {
			return err
		}
		result = workloaddomain.WAGReplayed
		if count == 1 {
			result = workloaddomain.WAGCommitted
		}
		return nil
	})
	return result, err
}

func (r *WAGRepository) DeleteExpiredBatch(ctx context.Context, cutoff time.Time, limit int) (int, error) {
	count, err := New(r.Pool).DeleteExpiredWAGRedemptions(ctx, DeleteExpiredWAGRedemptionsParams{
		Cutoff: cutoff, BatchLimit: int32(limit), //nolint:gosec // 定期回収のバッチ上限を受け取る。
	})
	return int(count), err
}

func encodeWAGProviderSettings(provider workloaddomain.WAGProvider) (keys, policies []byte, err error) {
	keys, err = json.Marshal(provider.JWKS)
	if err != nil {
		return nil, nil, err
	}
	policies, err = json.Marshal(provider.Policies)
	return keys, policies, err
}

func wagProvidersFromRows(rows []*WorkloadWagProvider, err error) ([]workloaddomain.WAGProvider, error) {
	if err != nil {
		return nil, err
	}
	providers := make([]workloaddomain.WAGProvider, 0, len(rows))
	for _, row := range rows {
		provider, err := wagProviderFromRow(row)
		if err != nil {
			return nil, err
		}
		providers = append(providers, *provider)
	}
	return providers, nil
}

func wagProviderFromRow(row *WorkloadWagProvider) (*workloaddomain.WAGProvider, error) {
	provider := &workloaddomain.WAGProvider{
		ID: row.ID, TenantID: row.TenantID, Name: row.Name, Issuer: row.Issuer, AudienceTenant: row.AudienceTenant,
		Profile: workloaddomain.WAGProviderProfile(row.Profile), JWKSURI: row.JwksUri, Enabled: row.Enabled, Revision: row.Revision,
	}
	if len(row.IssuerPartition) != 0 {
		if err := json.Unmarshal(row.IssuerPartition, &provider.IssuerPartition); err != nil {
			return nil, err
		}
	}
	if err := json.Unmarshal(row.Jwks, &provider.JWKS); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(row.Policies, &provider.Policies); err != nil {
		return nil, err
	}
	return provider, nil
}
