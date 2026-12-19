package handlers_http

import (
	"time"

	claimdomain "github.com/ambi/idmagic/backend/claimmapping/domain"
	wsfeddomain "github.com/ambi/idmagic/backend/wsfederation/domain"
)

// relyingPartyResponse は管理 API が返す WS-Federation の RP の外部形である。
// ドメインの型を直接直列化せず、応答に出すフィールドをここで写す。
type relyingPartyResponse struct {
	TenantID                string                               `json:"tenant_id"`
	Wtrealm                 string                               `json:"wtrealm"`
	ApplicationID           string                               `json:"application_id,omitempty"`
	DisplayName             string                               `json:"display_name,omitempty"`
	ReplyURLs               []string                             `json:"reply_urls"`
	Audience                string                               `json:"audience,omitempty"`
	TokenType               wsfeddomain.WsFedTokenType           `json:"token_type,omitempty"`
	ClaimPolicy             claimMappingPolicyResponse           `json:"claim_policy"`
	UsernameTokenIdentifier *wsfeddomain.UsernameTokenIdentifier `json:"username_token_identifier,omitempty"`
	EntraProfile            *entraFederationProfileResponse      `json:"entra_profile,omitempty"`
	CreatedAt               time.Time                            `json:"created_at"`
	UpdatedAt               time.Time                            `json:"updated_at"`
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

type entraFederationProfileResponse struct {
	EntraTenantID         string                          `json:"entra_tenant_id"`
	Domains               []entraDomainFederationResponse `json:"domains"`
	SourceAnchorAttribute string                          `json:"source_anchor_attribute"`
	ImmutableIDAttribute  string                          `json:"immutable_id_attribute"`
	PassiveLogOnURI       string                          `json:"passive_logon_uri,omitempty"`
	ActiveLogOnURI        string                          `json:"active_logon_uri,omitempty"`
	MetadataExchangeURI   string                          `json:"metadata_exchange_uri,omitempty"`
}

type entraDomainFederationResponse struct {
	Domain        string `json:"domain"`
	IssuerURI     string `json:"issuer_uri"`
	EntraTenantID string `json:"entra_tenant_id,omitempty"`
}

type entraVerificationResponse struct {
	Status                           wsfeddomain.EntraVerificationStatus `json:"status"`
	RetrievedAt                      *time.Time                          `json:"retrieved_at,omitempty"`
	CheckedAt                        *time.Time                          `json:"checked_at,omitempty"`
	ObservedEntraTenantID            string                              `json:"observed_entra_tenant_id,omitempty"`
	SigningCertificateThumbprint     string                              `json:"signing_certificate_thumbprint,omitempty"`
	NextSigningCertificateThumbprint string                              `json:"next_signing_certificate_thumbprint,omitempty"`
	Differences                      *[]entraSettingDifferenceResponse   `json:"differences,omitempty"`
}

type entraSettingDifferenceResponse struct {
	Field    string `json:"field"`
	Expected string `json:"expected"`
	Observed string `json:"observed"`
}

func toRelyingPartyResponse(rp *wsfeddomain.WsFedRelyingParty) *relyingPartyResponse {
	if rp == nil {
		return nil
	}
	return &relyingPartyResponse{
		TenantID:                rp.TenantID,
		Wtrealm:                 rp.Wtrealm,
		ApplicationID:           rp.ApplicationID,
		DisplayName:             rp.DisplayName,
		ReplyURLs:               rp.ReplyURLs,
		Audience:                rp.Audience,
		TokenType:               rp.TokenType,
		ClaimPolicy:             toClaimMappingPolicyResponse(rp.ClaimPolicy),
		UsernameTokenIdentifier: rp.UsernameTokenIdentifier,
		EntraProfile:            toEntraFederationProfileResponse(rp.EntraProfile),
		CreatedAt:               rp.CreatedAt,
		UpdatedAt:               rp.UpdatedAt,
	}
}

func toRelyingPartyResponses(rps []*wsfeddomain.WsFedRelyingParty) []*relyingPartyResponse {
	if rps == nil {
		return nil
	}
	out := make([]*relyingPartyResponse, len(rps))
	for i, rp := range rps {
		out[i] = toRelyingPartyResponse(rp)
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

func toEntraFederationProfileResponse(p *wsfeddomain.EntraFederationProfile) *entraFederationProfileResponse {
	if p == nil {
		return nil
	}
	out := &entraFederationProfileResponse{
		EntraTenantID:         p.EntraTenantID,
		SourceAnchorAttribute: p.SourceAnchorAttribute,
		ImmutableIDAttribute:  p.ImmutableIDAttribute,
		PassiveLogOnURI:       p.PassiveLogOnURI,
		ActiveLogOnURI:        p.ActiveLogOnURI,
		MetadataExchangeURI:   p.MetadataExchangeURI,
	}
	if p.Domains != nil {
		out.Domains = make([]entraDomainFederationResponse, len(p.Domains))
		for i, domain := range p.Domains {
			out.Domains[i] = toEntraDomainFederationResponse(domain)
		}
	}
	return out
}

func toEntraDomainFederationResponse(d wsfeddomain.EntraDomainFederation) entraDomainFederationResponse {
	return entraDomainFederationResponse{Domain: d.Domain, IssuerURI: d.IssuerURI, EntraTenantID: d.EntraTenantID}
}

func toEntraVerificationResponse(v wsfeddomain.EntraVerification) entraVerificationResponse {
	out := entraVerificationResponse{
		Status:                           v.Status,
		RetrievedAt:                      v.RetrievedAt,
		CheckedAt:                        v.CheckedAt,
		ObservedEntraTenantID:            v.ObservedEntraTenantID,
		SigningCertificateThumbprint:     v.SigningCertificateThumbprint,
		NextSigningCertificateThumbprint: v.NextSigningCertificateThumbprint,
	}
	// nil のポインターは省略、nil のスライスは null、空のスライスは [] として出す区別を保つ。
	if v.Differences != nil {
		var differences []entraSettingDifferenceResponse
		if *v.Differences != nil {
			differences = make([]entraSettingDifferenceResponse, len(*v.Differences))
		}
		for i, difference := range *v.Differences {
			differences[i] = entraSettingDifferenceResponse{
				Field: difference.Field, Expected: difference.Expected, Observed: difference.Observed,
			}
		}
		out.Differences = &differences
	}
	return out
}
