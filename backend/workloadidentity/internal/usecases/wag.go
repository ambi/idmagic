package usecases

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ambi/idmagic/backend/shared/spec"
	workloaddomain "github.com/ambi/idmagic/backend/workloadidentity/domain"
	workloadports "github.com/ambi/idmagic/backend/workloadidentity/internal/ports"
)

type WAG struct {
	Store         workloadports.WAGRepository
	ValidateKeys  func(map[string]any) error
	ReadAssertion func(string) (WAGAssertion, error)
}

// WAGAssertion は署名の検証前に登録の選択だけを許す。
type WAGAssertion interface {
	Issuer() string
	MatchesRoutingClaim(name, value string) bool
	Verify(jwks map[string]any, issuer, audience string, now time.Time) (VerifiedWAGClaims, error)
}

type VerifiedWAGClaims struct {
	Subject   string
	JTI       string
	ExpiresAt time.Time
	Strings   map[string]string
}

type WAGProviderUpdate struct {
	Name     *string
	JWKS     map[string]any
	Policies *[]workloaddomain.WAGPolicy
	Enabled  *bool
}

func (s WAG) CreateProvider(ctx context.Context, p workloaddomain.WAGProvider) (*workloaddomain.WAGProvider, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.Enabled = true
	p.Revision = 1
	if err := s.validateProvider(p); err != nil {
		return nil, err
	}
	id, err := spec.NewUUIDv4()
	if err != nil {
		return nil, err
	}
	p.ID = id
	if err := s.Store.Create(ctx, p); err != nil {
		return nil, err
	}
	return &p, nil
}

func (s WAG) UpdateProvider(ctx context.Context, tenantID, id string, in WAGProviderUpdate) (*workloaddomain.WAGProvider, error) {
	provider, err := s.Store.Find(ctx, tenantID, id)
	if err != nil || provider == nil {
		return nil, err
	}
	if in.Name != nil {
		provider.Name = strings.TrimSpace(*in.Name)
	}
	if in.JWKS != nil {
		provider.JWKS = in.JWKS
	}
	if in.Policies != nil {
		provider.Policies = *in.Policies
	}
	if in.Enabled != nil {
		provider.Enabled = *in.Enabled
	}
	if err := s.validateProvider(*provider); err != nil {
		return nil, err
	}
	updated, err := s.Store.Update(ctx, *provider)
	if err != nil {
		return nil, err
	}
	if !updated {
		return nil, workloaddomain.ErrWAGProviderChanged
	}
	return provider, nil
}

func (s WAG) validateProvider(provider workloaddomain.WAGProvider) error {
	if err := provider.Validate(); err != nil {
		return err
	}
	if err := s.ValidateKeys(provider.JWKS); err != nil {
		return workloaddomain.ErrInvalidWAGProvider
	}
	return nil
}

func (s WAG) WAGEnabled(ctx context.Context, tenantID string) (bool, error) {
	if s.Store == nil {
		return false, nil
	}
	settings, err := s.Store.Settings(ctx, tenantID)
	return settings.Enabled, err
}

// VerifyWAG は登録と署名を確かめ、OAuth2 が発行の判定を行うための情報を返す。
// 拒否理由は監査にだけ使い、検証前の主体は返さない。
func (s WAG) VerifyWAG(ctx context.Context, tenantID, audience, token string, now time.Time) (workloaddomain.VerifiedWAG, string, error) {
	settings, err := s.Store.Settings(ctx, tenantID)
	if err != nil {
		return workloaddomain.VerifiedWAG{}, "", err
	}
	if !settings.Enabled {
		return workloaddomain.VerifiedWAG{}, "wag_disabled", nil
	}
	assertion, err := s.ReadAssertion(token)
	if err != nil {
		return workloaddomain.VerifiedWAG{}, "malformed_assertion", nil //nolint:nilerr // 検証の拒否は監査の理由として返す。
	}
	candidates, err := s.Store.FindByIssuer(ctx, tenantID, assertion.Issuer())
	if err != nil {
		return workloaddomain.VerifiedWAG{}, "", err
	}
	var provider *workloaddomain.WAGProvider
	for i := range candidates {
		candidate := &candidates[i]
		match := candidate.IssuerPartition
		if match != nil && !assertion.MatchesRoutingClaim(match.Name, match.Value) {
			continue
		}
		if provider != nil {
			return workloaddomain.VerifiedWAG{}, "ambiguous_issuer", nil
		}
		provider = candidate
	}
	if provider == nil {
		return workloaddomain.VerifiedWAG{}, "unregistered_issuer", nil
	}
	result := workloaddomain.VerifiedWAG{TenantID: tenantID, ProviderID: provider.ID, ProviderRevision: provider.Revision, SettingsRevision: settings.Revision}
	if !provider.Enabled {
		return result, "provider_disabled", nil
	}
	claims, err := assertion.Verify(provider.JWKS, provider.Issuer, audience, now)
	if err != nil {
		return result, err.Error(), nil //nolint:nilerr // 検証の拒否は監査の理由として返す。
	}
	if match := provider.IssuerPartition; match != nil && claims.Strings[match.Name] != match.Value {
		return result, "issuer_partition_mismatch", nil
	}
	if provider.AudienceTenant != "" && claims.Strings["aud_tenant"] != provider.AudienceTenant {
		return result, "audience_tenant_mismatch", nil
	}
	result.ExternalSubject = claims.Subject
	result.JTI = claims.JTI
	result.ExpiresAt = claims.ExpiresAt
	result.Claims = claims.Strings
	result.Policies = provider.Policies
	return result, "", nil
}

func (s WAG) CommitWAG(ctx context.Context, verified workloaddomain.VerifiedWAG, now time.Time) (workloaddomain.WAGCommitResult, error) {
	if verified.ProviderID == "" || verified.ExternalSubject == "" {
		return "", errors.New("wag: redemption requires a verified assertion")
	}
	if !now.Before(verified.ExpiresAt) {
		return workloaddomain.WAGTrustChanged, nil
	}
	return s.Store.CommitRedemption(ctx, verified, now)
}
