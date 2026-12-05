package handlers_http

import (
	"time"

	claimdomain "github.com/ambi/idmagic/backend/claimmapping/domain"
	samldomain "github.com/ambi/idmagic/backend/saml/domain"
)

// serviceProviderResponse は管理 API が返す SAML の SP の外部形である。ドメインの型を直接
// 直列化せず、応答に出すフィールドをここで写す。
type serviceProviderResponse struct {
	TenantID                          string                     `json:"tenant_id"`
	IDPProfileID                      string                     `json:"idp_profile_id"`
	EntityID                          string                     `json:"entity_id"`
	ApplicationID                     string                     `json:"application_id,omitempty"`
	DisplayName                       string                     `json:"display_name,omitempty"`
	ACSURLs                           []string                   `json:"acs_urls"`
	SLOURL                            string                     `json:"slo_url,omitempty"`
	Audience                          string                     `json:"audience,omitempty"`
	ClaimPolicy                       claimMappingPolicyResponse `json:"claim_policy"`
	SignAssertion                     bool                       `json:"sign_assertion"`
	SignResponse                      bool                       `json:"sign_response"`
	WantAuthnRequestsSigned           bool                       `json:"want_authn_requests_signed,omitempty"`
	AuthnRequestSigningCertificatePEM string                     `json:"authn_request_signing_certificate_pem,omitempty"`
	CreatedAt                         time.Time                  `json:"created_at"`
	UpdatedAt                         time.Time                  `json:"updated_at"`
}

type claimMappingPolicyResponse struct {
	NameID nameIDConfigurationResponse `json:"name_id"`
	Rules  []claimMappingRuleResponse  `json:"rules,omitempty"`
}

type nameIDConfigurationResponse struct {
	Format          string `json:"format"`
	SourceAttribute string `json:"source_attribute"`
}

type claimMappingRuleResponse struct {
	ClaimType  string                         `json:"claim_type"`
	Source     claimdomain.ClaimMappingSource `json:"source"`
	SourceKey  string                         `json:"source_key,omitempty"`
	FixedValue string                         `json:"fixed_value,omitempty"`
	Required   bool                           `json:"required,omitempty"`
}

type idpProfileResponseBody struct {
	TenantID  string                    `json:"tenant_id"`
	ProfileID string                    `json:"profile_id"`
	Name      string                    `json:"name"`
	Mode      samldomain.IDPProfileMode `json:"mode"`
	IsDefault bool                      `json:"is_default"`
	CreatedAt time.Time                 `json:"created_at"`
	UpdatedAt time.Time                 `json:"updated_at"`
}

func toServiceProviderResponse(sp *samldomain.SamlServiceProvider) *serviceProviderResponse {
	if sp == nil {
		return nil
	}
	return &serviceProviderResponse{
		TenantID:                          sp.TenantID,
		IDPProfileID:                      sp.IDPProfileID,
		EntityID:                          sp.EntityID,
		ApplicationID:                     sp.ApplicationID,
		DisplayName:                       sp.DisplayName,
		ACSURLs:                           sp.ACSURLs,
		SLOURL:                            sp.SLOURL,
		Audience:                          sp.Audience,
		ClaimPolicy:                       toClaimMappingPolicyResponse(sp.ClaimPolicy),
		SignAssertion:                     sp.SignAssertion,
		SignResponse:                      sp.SignResponse,
		WantAuthnRequestsSigned:           sp.WantAuthnRequestsSigned,
		AuthnRequestSigningCertificatePEM: sp.AuthnRequestSigningCertificatePEM,
		CreatedAt:                         sp.CreatedAt,
		UpdatedAt:                         sp.UpdatedAt,
	}
}

func toServiceProviderResponses(sps []*samldomain.SamlServiceProvider) []*serviceProviderResponse {
	if sps == nil {
		return nil
	}
	out := make([]*serviceProviderResponse, len(sps))
	for i, sp := range sps {
		out[i] = toServiceProviderResponse(sp)
	}
	return out
}

func toClaimMappingPolicyResponse(p claimdomain.ClaimMappingPolicy) claimMappingPolicyResponse {
	out := claimMappingPolicyResponse{
		NameID: nameIDConfigurationResponse{Format: p.NameID.Format, SourceAttribute: p.NameID.SourceAttribute},
	}
	if p.Rules != nil {
		out.Rules = make([]claimMappingRuleResponse, len(p.Rules))
		for i, rule := range p.Rules {
			out.Rules[i] = claimMappingRuleResponse{
				ClaimType: rule.ClaimType, Source: rule.Source, SourceKey: rule.SourceKey,
				FixedValue: rule.FixedValue, Required: rule.Required,
			}
		}
	}
	return out
}

func toIDPProfileResponseBody(p *samldomain.SamlIdentityProviderProfile) *idpProfileResponseBody {
	if p == nil {
		return nil
	}
	return &idpProfileResponseBody{
		TenantID: p.TenantID, ProfileID: p.ProfileID, Name: p.Name, Mode: p.Mode,
		IsDefault: p.IsDefault, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}
