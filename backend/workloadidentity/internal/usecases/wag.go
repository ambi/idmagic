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
	Store          workloadports.WAGRepository
	ValidateKeys   func(map[string]any) error
	ValidateKeyURI func(string) error
	DiscoverJWKS   func(context.Context, string) (string, error)
	ResolveJWKS    func(context.Context, string, string) ([]map[string]any, error)
	ReadAssertion  func(string) (WAGAssertion, error)
}

// WAGAssertion は署名の検証前に登録の選択だけを許す。
type WAGAssertion interface {
	Issuer() string
	KeyID() string
	MatchesRoutingClaim(name, value string) bool
	Verify(provider workloaddomain.WAGProvider, remoteKeys []map[string]any, audience string, now time.Time) (VerifiedWAGClaims, error)
}

type VerifiedWAGClaims struct {
	Subject   string
	JTI       string
	ExpiresAt time.Time
	Strings   map[string]string
}

type WAGProviderUpdate struct {
	Name     *string
	Keys     WAGKeySource
	Policies *[]workloaddomain.WAGPolicy
	Enabled  *bool
}

type WAGKeySource struct {
	JWKS     map[string]any `json:"jwks"`
	JWKSURI  *string        `json:"jwks_uri"`
	Discover *bool          `json:"discover_jwks"`
}

func (s WAG) CreateProvider(ctx context.Context, p workloaddomain.WAGProvider, keys WAGKeySource) (*workloaddomain.WAGProvider, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.Enabled = true
	p.Revision = 1
	if p.Profile == "" {
		p.Profile = workloaddomain.WAGProfileGeneric
	}
	policies, err := workloaddomain.AssignWAGPolicyIDs(nil, p.Policies, spec.NewUUIDv4)
	if err != nil {
		return nil, err
	}
	p.Policies = policies
	if err := s.configureProvider(ctx, &p, keys); err != nil {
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
	if in.Policies != nil {
		policies, err := workloaddomain.AssignWAGPolicyIDs(provider.Policies, *in.Policies, spec.NewUUIDv4)
		if err != nil {
			return nil, err
		}
		provider.Policies = policies
	}
	if in.Enabled != nil {
		provider.Enabled = *in.Enabled
	}
	if err := s.configureProvider(ctx, provider, in.Keys); err != nil {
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

func (s WAG) configureProvider(ctx context.Context, provider *workloaddomain.WAGProvider, source WAGKeySource) error {
	if err := provider.Validate(); err != nil {
		return err
	}
	switch {
	case source.Discover != nil:
		if !*source.Discover || source.JWKS != nil || source.JWKSURI != nil || s.DiscoverJWKS == nil {
			return workloaddomain.ErrInvalidWAGProvider
		}
		uri, err := s.DiscoverJWKS(ctx, provider.Issuer)
		if err != nil || s.ValidateKeyURI(uri) != nil {
			return workloaddomain.ErrInvalidWAGProvider
		}
		provider.JWKS, provider.JWKSURI = nil, uri
	case source.JWKSURI != nil:
		if source.JWKS != nil || s.ValidateKeyURI(*source.JWKSURI) != nil {
			return workloaddomain.ErrInvalidWAGProvider
		}
		provider.JWKS, provider.JWKSURI = nil, *source.JWKSURI
	case source.JWKS != nil:
		if err := s.ValidateKeys(source.JWKS); err != nil {
			return workloaddomain.ErrInvalidWAGProvider
		}
		provider.JWKS, provider.JWKSURI = source.JWKS, ""
	case provider.JWKS == nil && provider.JWKSURI == "":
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
	var remoteKeys []map[string]any
	if provider.JWKSURI != "" {
		if s.ResolveJWKS == nil || assertion.KeyID() == "" {
			return result, "jwks_unavailable", nil
		}
		remoteKeys, err = s.ResolveJWKS(ctx, provider.JWKSURI, assertion.KeyID())
		if err != nil {
			return result, "jwks_unavailable", nil //nolint:nilerr // 外向きの取得エラーは監査用の理由へ写す。
		}
	}
	claims, err := assertion.Verify(*provider, remoteKeys, audience, now)
	if err != nil {
		return result, err.Error(), nil //nolint:nilerr // 検証の拒否は監査の理由として返す。
	}
	if match := provider.IssuerPartition; match != nil && claims.Strings[match.Name] != match.Value {
		return result, "issuer_partition_mismatch", nil
	}
	if provider.Profile == workloaddomain.WAGProfileClaudeManagedAgents &&
		(claims.Strings["tenant"] != provider.ClaudeTenant() || claims.Strings["platform"] != "managed_agents") {
		return result, "claude_issuer_claims_mismatch", nil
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

// WAGTokenCurrent は、発行済みのトークンが記録した発行元、設定バージョンと発行ポリシーが今も有効かを答える。
// テナントの受け入れ、発行元の有効性と設定バージョン、同じ ID のポリシーのどれかが崩れていれば偽を返す。
func (s WAG) WAGTokenCurrent(ctx context.Context, tenantID, providerID, policyID string, revision int64) (bool, error) {
	if s.Store == nil || providerID == "" || policyID == "" {
		return false, nil
	}
	settings, err := s.Store.Settings(ctx, tenantID)
	if err != nil || !settings.Enabled {
		return false, err
	}
	provider, err := s.Store.Find(ctx, tenantID, providerID)
	if err != nil || provider == nil || !provider.Enabled || provider.Revision != revision {
		return false, err
	}
	_, ok := provider.Policy(policyID)
	return ok, nil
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
