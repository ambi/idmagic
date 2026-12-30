package db_postgres

import (
	"context"
	"errors"
	"time"

	samldomain "github.com/ambi/idmagic/idmagic/saml/domain"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	"github.com/jackc/pgx/v5"
)

type SamlIdentityProviderProfileRepository struct{ Pool sharedpg.DB }

func samlIDPProfileFromRow(row *SamlIdentityProviderProfile) (*samldomain.SamlIdentityProviderProfile, error) {
	profile := &samldomain.SamlIdentityProviderProfile{
		TenantID: row.TenantID, ProfileID: row.ProfileID, Name: row.Name,
		Mode: samldomain.IDPProfileMode(row.Mode), IsDefault: row.IsDefault,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	return profile, profile.Validate()
}

func (r *SamlIdentityProviderProfileRepository) EnsureDefaultIDPProfile(ctx context.Context, tenantID string, now time.Time) (*samldomain.SamlIdentityProviderProfile, error) {
	row, err := New(r.Pool).EnsureDefaultSamlIDPProfile(ctx, EnsureDefaultSamlIDPProfileParams{TenantID: tenantID, Now: now})
	if err != nil {
		return nil, err
	}
	return samlIDPProfileFromRow(row)
}

func (r *SamlIdentityProviderProfileRepository) FindIDPProfileByID(ctx context.Context, tenantID, profileID string) (*samldomain.SamlIdentityProviderProfile, error) {
	row, err := New(r.Pool).GetSamlIDPProfile(ctx, GetSamlIDPProfileParams{TenantID: tenantID, ProfileID: profileID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return samlIDPProfileFromRow(row)
}

func (r *SamlIdentityProviderProfileRepository) ListIDPProfilesByTenant(ctx context.Context, tenantID string, now time.Time) ([]*samldomain.SamlIdentityProviderProfile, error) {
	if _, err := r.EnsureDefaultIDPProfile(ctx, tenantID, now); err != nil {
		return nil, err
	}
	rows, err := New(r.Pool).ListSamlIDPProfilesByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]*samldomain.SamlIdentityProviderProfile, 0, len(rows))
	for _, row := range rows {
		profile, err := samlIDPProfileFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, profile)
	}
	return out, nil
}

func (r *SamlIdentityProviderProfileRepository) CreateIDPProfile(ctx context.Context, profile *samldomain.SamlIdentityProviderProfile) error {
	if profile == nil || profile.UpdatedAt.IsZero() {
		return samldomain.ErrInvalidIDPProfile
	}
	if err := profile.Validate(); err != nil {
		return err
	}
	createdAt := profile.CreatedAt
	if createdAt.IsZero() {
		createdAt = profile.UpdatedAt
	}
	return New(r.Pool).CreateSamlIDPProfile(ctx, CreateSamlIDPProfileParams{
		TenantID: profile.TenantID, ProfileID: profile.ProfileID, Name: profile.Name,
		Mode: string(profile.Mode), IsDefault: profile.IsDefault, CreatedAt: createdAt, UpdatedAt: profile.UpdatedAt,
	})
}

func (r *SamlIdentityProviderProfileRepository) UpdateIDPProfile(ctx context.Context, tenantID, profileID string, change func(*samldomain.SamlIdentityProviderProfile)) (*samldomain.SamlIdentityProviderProfile, error) {
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (*samldomain.SamlIdentityProviderProfile, error) {
		q := New(tx)
		row, err := q.GetSamlIDPProfileForUpdate(ctx, GetSamlIDPProfileForUpdateParams{TenantID: tenantID, ProfileID: profileID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if row.IsDefault {
			return nil, samldomain.ErrDefaultIDPProfile
		}
		profile, err := samlIDPProfileFromRow(row)
		if err != nil {
			return nil, err
		}
		change(profile)
		if err := profile.Validate(); err != nil {
			return nil, err
		}
		count, err := q.CountSamlServiceProvidersByIDPProfile(ctx, CountSamlServiceProvidersByIDPProfileParams{TenantID: tenantID, IdpProfileID: profileID})
		if err != nil {
			return nil, err
		}
		if err := profile.ValidateBindings(int(count)); err != nil {
			return nil, err
		}
		if err := q.UpdateSamlIDPProfile(ctx, UpdateSamlIDPProfileParams{
			TenantID: tenantID, ProfileID: profileID, Name: profile.Name, Mode: string(profile.Mode), UpdatedAt: profile.UpdatedAt,
		}); err != nil {
			return nil, err
		}
		return profile, nil
	})
}

func (r *SamlIdentityProviderProfileRepository) DeleteIDPProfile(ctx context.Context, tenantID, profileID string) error {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := New(tx)
	profile, err := q.GetSamlIDPProfileForUpdate(ctx, GetSamlIDPProfileForUpdateParams{
		TenantID: tenantID, ProfileID: profileID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if profile.IsDefault {
		return samldomain.ErrDefaultIDPProfile
	}
	count, err := q.CountSamlServiceProvidersByIDPProfile(ctx, CountSamlServiceProvidersByIDPProfileParams{
		TenantID: tenantID, IdpProfileID: profileID,
	})
	if err != nil {
		return err
	}
	if count > 0 {
		return samldomain.ErrIDPProfileInUse
	}
	if err := q.DeleteSamlIDPProfile(ctx, DeleteSamlIDPProfileParams{TenantID: tenantID, ProfileID: profileID}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
