package db_postgres

import (
	"context"
	"encoding/json"
	"errors"

	samlports "github.com/ambi/idmagic/idmagic/saml/ports"
	"github.com/jackc/pgx/v5/pgconn"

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

func (r *SamlServiceProviderRepository) Create(ctx context.Context, sp *samldomain.SamlServiceProvider) error {
	if sp == nil {
		return errors.New("saml service provider is required")
	}
	if err := sp.Validate(); err != nil {
		return err
	}
	columns, err := serviceProviderJSONOf(sp)
	if err != nil {
		return err
	}
	_, err = sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (struct{}, error) {
		if err := bindIDPProfile(ctx, New(tx), sp); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, New(tx).CreateSamlServiceProvider(ctx, CreateSamlServiceProviderParams{
			TenantID: sp.TenantID, EntityID: sp.EntityID, IdpProfileID: sp.IDPProfileID,
			DisplayName: sp.DisplayName, AcsUrls: columns.acsURLs, SloUrl: sp.SLOURL,
			Audience: sp.Audience, ClaimPolicy: columns.claimPolicy, SignAssertion: sp.SignAssertion,
			SignResponse: sp.SignResponse, WantAuthnRequestsSigned: sp.WantAuthnRequestsSigned,
			AuthnRequestSigningCertificatePem: sp.AuthnRequestSigningCertificatePEM,
			CreatedAt:                         sp.CreatedAt, UpdatedAt: sp.UpdatedAt,
		})
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" {
		return samlports.ErrServiceProviderAlreadyRegistered
	}
	return err
}

func (r *SamlServiceProviderRepository) Update(ctx context.Context, tenantID, entityID string, change func(*samldomain.SamlServiceProvider) error) (*samldomain.SamlServiceProvider, error) {
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (*samldomain.SamlServiceProvider, error) {
		q := New(tx)
		row, err := q.GetSamlServiceProviderForUpdate(ctx, GetSamlServiceProviderForUpdateParams{TenantID: tenantID, EntityID: entityID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		sp, err := samlServiceProviderFromRow(row)
		if err != nil {
			return nil, err
		}
		if err := change(sp); err != nil {
			return nil, err
		}
		if err := sp.Validate(); err != nil {
			return nil, err
		}
		columns, err := serviceProviderJSONOf(sp)
		if err != nil {
			return nil, err
		}
		if err := bindIDPProfile(ctx, q, sp); err != nil {
			return nil, err
		}
		if err := q.UpdateSamlServiceProvider(ctx, UpdateSamlServiceProviderParams{
			TenantID: tenantID, EntityID: entityID, IdpProfileID: sp.IDPProfileID,
			DisplayName: sp.DisplayName, AcsUrls: columns.acsURLs, SloUrl: sp.SLOURL,
			Audience: sp.Audience, ClaimPolicy: columns.claimPolicy, SignAssertion: sp.SignAssertion,
			SignResponse: sp.SignResponse, WantAuthnRequestsSigned: sp.WantAuthnRequestsSigned,
			AuthnRequestSigningCertificatePem: sp.AuthnRequestSigningCertificatePEM, UpdatedAt: sp.UpdatedAt,
		}); err != nil {
			return nil, err
		}
		return sp, nil
	})
}

// serviceProviderJSON は、JSONB の列に書く値である。
type serviceProviderJSON struct{ acsURLs, claimPolicy []byte }

func serviceProviderJSONOf(sp *samldomain.SamlServiceProvider) (out serviceProviderJSON, err error) {
	acsURLs := sp.ACSURLs
	if acsURLs == nil {
		acsURLs = []string{}
	}
	if out.acsURLs, err = json.Marshal(acsURLs); err != nil {
		return out, err
	}
	out.claimPolicy, err = json.Marshal(sp.ClaimPolicy)
	return out, err
}

// bindIDPProfile は、SP が使う IdP プロファイルを固定し、束ねられる SP の数に収まることを確かめる。
func bindIDPProfile(ctx context.Context, q *Queries, sp *samldomain.SamlServiceProvider) error {
	sp.IDPProfileID = sp.EffectiveIDPProfileID()
	if sp.IDPProfileID == samldomain.DefaultIDPProfileID {
		if _, err := q.EnsureDefaultSamlIDPProfile(ctx, EnsureDefaultSamlIDPProfileParams{TenantID: sp.TenantID, Now: sp.UpdatedAt}); err != nil {
			return err
		}
	}
	row, err := q.GetSamlIDPProfileForUpdate(ctx, GetSamlIDPProfileForUpdateParams{TenantID: sp.TenantID, ProfileID: sp.IDPProfileID})
	if errors.Is(err, pgx.ErrNoRows) {
		return samldomain.ErrInvalidIDPProfile
	}
	if err != nil {
		return err
	}
	others, err := q.CountOtherSamlServiceProvidersByIDPProfile(ctx, CountOtherSamlServiceProvidersByIDPProfileParams{
		TenantID: sp.TenantID, IdpProfileID: sp.IDPProfileID, EntityID: sp.EntityID,
	})
	if err != nil {
		return err
	}
	profile, err := samlIDPProfileFromRow(row)
	if err != nil {
		return err
	}
	return profile.ValidateBindings(int(others + 1))
}

func (r *SamlServiceProviderRepository) DeleteUnowned(ctx context.Context, tenantID, entityID string) (bool, error) {
	return New(r.Pool).DeleteUnownedSamlServiceProvider(ctx, DeleteUnownedSamlServiceProviderParams{TenantID: tenantID, EntityID: entityID})
}

func (r *SamlServiceProviderRepository) Delete(ctx context.Context, tenantID, entityID string) error {
	return New(r.Pool).DeleteSamlServiceProvider(ctx, DeleteSamlServiceProviderParams{TenantID: tenantID, EntityID: entityID})
}
