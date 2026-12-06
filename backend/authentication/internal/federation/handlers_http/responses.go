package handlers_http

import (
	"time"

	federationdomain "github.com/ambi/idmagic/backend/authentication/internal/federation/domain"
)

// connectionResponse は管理 API が返す外部 IdP 接続の外部形である。秘密の参照は写さず、
// 設定の有無だけを client_secret_configured で示す。
type connectionResponse struct {
	ID                      string                                   `json:"id"`
	TenantID                string                                   `json:"tenant_id"`
	DisplayName             string                                   `json:"display_name"`
	Protocol                federationdomain.Protocol                `json:"protocol"`
	Status                  federationdomain.ConnectionStatus        `json:"status"`
	Issuer                  string                                   `json:"issuer"`
	ClientID                string                                   `json:"client_id,omitempty"`
	ClientSecretConfigured  bool                                     `json:"client_secret_configured"`
	AuthorizationEndpoint   string                                   `json:"authorization_endpoint,omitempty"`
	TokenEndpoint           string                                   `json:"token_endpoint,omitempty"`
	TokenEndpointAuthMethod federationdomain.TokenEndpointAuthMethod `json:"token_endpoint_auth_method,omitempty"`
	JWKSURI                 string                                   `json:"jwks_uri,omitempty"`
	SAMLSSOURL              string                                   `json:"saml_sso_url,omitempty"`
	SAMLEntityID            string                                   `json:"saml_entity_id,omitempty"`
	SAMLSigningCertificates []string                                 `json:"saml_signing_certificates,omitempty"`
	ClaimMapping            claimMappingResponse                     `json:"claim_mapping"`
	LinkingPolicy           federationdomain.LinkingPolicy           `json:"linking_policy"`
	JITProvisioning         bool                                     `json:"jit_provisioning"`
	AllowedEmailDomains     []string                                 `json:"allowed_email_domains,omitempty"`
	MetadataRefreshedAt     *time.Time                               `json:"metadata_refreshed_at,omitempty"`
	CreatedAt               time.Time                                `json:"created_at"`
	UpdatedAt               time.Time                                `json:"updated_at"`
}

type claimMappingResponse struct {
	Subject       string `json:"subject"`
	Username      string `json:"username"`
	Email         string `json:"email,omitempty"`
	EmailVerified string `json:"email_verified,omitempty"`
	Name          string `json:"name,omitempty"`
}

// federatedIdentityResponse は本人の連携の外部形であり、外部 IdP の subject を含めない。
type federatedIdentityResponse struct {
	TenantID    string     `json:"tenant_id"`
	ProviderID  string     `json:"provider_id"`
	LocalUserID string     `json:"local_user_id"`
	LinkedAt    time.Time  `json:"linked_at"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty"`
}

type metadataPreviewResponse struct {
	Issuer                  string                                   `json:"issuer"`
	AuthorizationEndpoint   string                                   `json:"authorization_endpoint"`
	TokenEndpoint           string                                   `json:"token_endpoint"`
	JWKSURI                 string                                   `json:"jwks_uri"`
	TokenEndpointAuthMethod federationdomain.TokenEndpointAuthMethod `json:"token_endpoint_auth_method,omitempty"`
}

type normalizedClaimsResponse struct {
	Subject       string `json:"subject"`
	Username      string `json:"username"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
}

func toConnectionResponse(c *federationdomain.IdentityProviderConnection) *connectionResponse {
	if c == nil {
		return nil
	}
	var authMethod federationdomain.TokenEndpointAuthMethod
	if c.Protocol == federationdomain.ProtocolOIDC {
		// 方式を保存する前の接続も、使う方式を返す。
		authMethod = c.TokenEndpointAuthMethod.Effective()
	}
	return &connectionResponse{
		ID:                      c.ID,
		TenantID:                c.TenantID,
		DisplayName:             c.DisplayName,
		Protocol:                c.Protocol,
		Status:                  c.Status,
		Issuer:                  c.Issuer,
		ClientID:                c.ClientID,
		ClientSecretConfigured:  c.ClientSecretConfigured,
		AuthorizationEndpoint:   c.AuthorizationEndpoint,
		TokenEndpoint:           c.TokenEndpoint,
		TokenEndpointAuthMethod: authMethod,
		JWKSURI:                 c.JWKSURI,
		SAMLSSOURL:              c.SAMLSSOURL,
		SAMLEntityID:            c.SAMLEntityID,
		SAMLSigningCertificates: c.SAMLSigningCertificates,
		ClaimMapping: claimMappingResponse{
			Subject: c.ClaimMapping.Subject, Username: c.ClaimMapping.Username, Email: c.ClaimMapping.Email,
			EmailVerified: c.ClaimMapping.EmailVerified, Name: c.ClaimMapping.Name,
		},
		LinkingPolicy:       c.LinkingPolicy,
		JITProvisioning:     c.JITProvisioning,
		AllowedEmailDomains: c.AllowedEmailDomains,
		MetadataRefreshedAt: c.MetadataRefreshedAt,
		CreatedAt:           c.CreatedAt,
		UpdatedAt:           c.UpdatedAt,
	}
}

func toConnectionResponses(connections []*federationdomain.IdentityProviderConnection) []*connectionResponse {
	if connections == nil {
		return nil
	}
	out := make([]*connectionResponse, len(connections))
	for i, c := range connections {
		out[i] = toConnectionResponse(c)
	}
	return out
}

func toFederatedIdentityResponses(identities []*federationdomain.FederatedIdentity) []*federatedIdentityResponse {
	if identities == nil {
		return nil
	}
	out := make([]*federatedIdentityResponse, len(identities))
	for i, f := range identities {
		if f == nil {
			continue
		}
		out[i] = &federatedIdentityResponse{
			TenantID: f.TenantID, ProviderID: f.ProviderID, LocalUserID: f.LocalUserID,
			LinkedAt: f.LinkedAt, LastLoginAt: f.LastLoginAt,
		}
	}
	return out
}

func toMetadataPreviewResponse(m *federationdomain.MetadataPreview) *metadataPreviewResponse {
	if m == nil {
		return nil
	}
	return &metadataPreviewResponse{
		Issuer: m.Issuer, AuthorizationEndpoint: m.AuthorizationEndpoint, TokenEndpoint: m.TokenEndpoint, JWKSURI: m.JWKSURI,
		TokenEndpointAuthMethod: m.TokenEndpointAuthMethod,
	}
}

func toNormalizedClaimsResponse(n federationdomain.NormalizedClaims) normalizedClaimsResponse {
	return normalizedClaimsResponse{
		Subject: n.Subject, Username: n.Username, Email: n.Email, EmailVerified: n.EmailVerified, Name: n.Name,
	}
}
