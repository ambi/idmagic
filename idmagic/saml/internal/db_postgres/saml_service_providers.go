package db_postgres

import (
	"context"
	"encoding/json"
	"errors"

	samldomain "github.com/ambi/idmagic/idmagic/saml/domain"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	"github.com/jackc/pgx/v5"
)

// SamlServiceProviderRepository は SAML 2.0 SP trust を PostgreSQL に永続化する。
// URI 識別子と claim policy は tenant scope の行と JSONB に閉じる。
type SamlServiceProviderRepository struct{ Pool sharedpg.DB }

func samlServiceProviderFromRow(row *SamlServiceProvider) (*samldomain.SamlServiceProvider, error) {
	var sp samldomain.SamlServiceProvider
	sp.TenantID, sp.EntityID, sp.IDPProfileID = row.TenantID, row.EntityID, row.IdpProfileID
	sp.DisplayName, sp.SLOURL, sp.Audience = row.DisplayName, row.SloUrl, row.Audience
	sp.ApplicationID = sharedpg.UUIDString(row.ApplicationID)
	sp.SignAssertion, sp.SignResponse, sp.WantAuthnRequestsSigned = row.SignAssertion, row.SignResponse, row.WantAuthnRequestsSigned
	sp.AuthnRequestSigningCertificatePEM, sp.CreatedAt, sp.UpdatedAt = row.AuthnRequestSigningCertificatePem, row.CreatedAt, row.UpdatedAt
	if err := json.Unmarshal(row.AcsUrls, &sp.ACSURLs); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(row.ClaimPolicy, &sp.ClaimPolicy); err != nil {
		return nil, err
	}
	return &sp, sp.Validate()
}

func (r *SamlServiceProviderRepository) FindByEntityID(ctx context.Context, tenantID, entityID string) (*samldomain.SamlServiceProvider, error) {
	row, err := New(r.Pool).GetSamlServiceProvider(ctx, GetSamlServiceProviderParams{TenantID: tenantID, EntityID: entityID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return samlServiceProviderFromRow(row)
}

func (r *SamlServiceProviderRepository) ListAll(ctx context.Context, tenantID string) ([]*samldomain.SamlServiceProvider, error) {
	rows, err := New(r.Pool).ListSamlServiceProvidersByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]*samldomain.SamlServiceProvider, 0, len(rows))
	for _, row := range rows {
		sp, err := samlServiceProviderFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, nil
}

func (r *SamlServiceProviderRepository) Save(ctx context.Context, sp *samldomain.SamlServiceProvider) error {
	if sp == nil {
		return errors.New("saml service provider is required")
	}
	if err := sp.Validate(); err != nil {
		return err
	}
	acsURLs := sp.ACSURLs
	if acsURLs == nil {
		acsURLs = []string{}
	}
	encodedACSURLs, err := json.Marshal(acsURLs)
	if err != nil {
		return err
	}
	encodedClaimPolicy, err := json.Marshal(sp.ClaimPolicy)
	if err != nil {
		return err
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := New(tx)
	sp.IDPProfileID = sp.EffectiveIDPProfileID()
	if sp.IDPProfileID == samldomain.DefaultIDPProfileID {
		if _, err := q.EnsureDefaultSamlIDPProfile(ctx, EnsureDefaultSamlIDPProfileParams{TenantID: sp.TenantID, Now: sp.UpdatedAt}); err != nil {
			return err
		}
	}
	profileRow, err := q.GetSamlIDPProfileForUpdate(ctx, GetSamlIDPProfileForUpdateParams{
		TenantID: sp.TenantID, ProfileID: sp.IDPProfileID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return samldomain.ErrInvalidIDPProfile
	}
	if err != nil {
		return err
	}
	otherBindings, err := q.CountOtherSamlServiceProvidersByIDPProfile(ctx, CountOtherSamlServiceProvidersByIDPProfileParams{
		TenantID: sp.TenantID, IdpProfileID: sp.IDPProfileID, EntityID: sp.EntityID,
	})
	if err != nil {
		return err
	}
	profile, err := samlIDPProfileFromRow(profileRow)
	if err != nil {
		return err
	}
	if err := profile.ValidateBindings(int(otherBindings + 1)); err != nil {
		return err
	}
	if err := q.UpsertSamlServiceProvider(ctx, UpsertSamlServiceProviderParams{
		TenantID: sp.TenantID, EntityID: sp.EntityID, IdpProfileID: sp.IDPProfileID,
		DisplayName: sp.DisplayName, AcsUrls: encodedACSURLs, SloUrl: sp.SLOURL,
		Audience: sp.Audience, ClaimPolicy: encodedClaimPolicy, SignAssertion: sp.SignAssertion,
		SignResponse: sp.SignResponse, WantAuthnRequestsSigned: sp.WantAuthnRequestsSigned,
		AuthnRequestSigningCertificatePem: sp.AuthnRequestSigningCertificatePEM,
		CreatedAt:                         sp.CreatedAt, UpdatedAt: sp.UpdatedAt,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *SamlServiceProviderRepository) Delete(ctx context.Context, tenantID, entityID string) error {
	return New(r.Pool).DeleteSamlServiceProvider(ctx, DeleteSamlServiceProviderParams{TenantID: tenantID, EntityID: entityID})
}
