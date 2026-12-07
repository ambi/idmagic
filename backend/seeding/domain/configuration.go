package domain

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	appdomain "github.com/ambi/idmagic/backend/application/domain"
	claimdomain "github.com/ambi/idmagic/backend/claimmapping/domain"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	samldomain "github.com/ambi/idmagic/backend/saml/domain"
	"github.com/ambi/idmagic/backend/shared/spec"
	signingdomain "github.com/ambi/idmagic/backend/signingkeys/domain"
	wsfeddomain "github.com/ambi/idmagic/backend/wsfederation/domain"
)

// ClientSecretName は application の要素がクライアントシークレットの参照に使う名前である。
const ClientSecretName = "client_secret"

// ConfigurationSource は構成マニフェストの書き出し元のテナントである (REQ-SEEDING-013)。
type ConfigurationSource struct {
	TenantID string `yaml:"tenant_id" json:"tenant_id"`
	Realm    string `yaml:"realm" json:"realm"`
}

// ApplicationSeed は一つの Application と、その連携先を表す。項目の名前は Seeding が定め、
// 所有モジュールの型の改名から、利用者が保存したマニフェストの形を切り離す。
type ApplicationSeed struct {
	ID        string                    `yaml:"id" json:"id"`
	Name      string                    `yaml:"name" json:"name"`
	Kind      appdomain.ApplicationKind `yaml:"kind" json:"kind"`
	LaunchURL string                    `yaml:"launch_url,omitempty" json:"launch_url,omitempty"`
	OIDC      *OIDCClientSeed           `yaml:"oidc,omitempty" json:"oidc,omitempty"`
	SAML      *SAMLServiceProviderSeed  `yaml:"saml,omitempty" json:"saml,omitempty"`
	WsFed     *WsFedRelyingPartySeed    `yaml:"wsfed,omitempty" json:"wsfed,omitempty"`
}

type OIDCClientSeed struct {
	ClientID                           string                              `yaml:"client_id" json:"client_id"`
	ClientName                         *string                             `yaml:"client_name,omitempty" json:"client_name,omitempty"`
	ClientType                         spec.ClientType                     `yaml:"client_type" json:"client_type"`
	RedirectURIs                       []string                            `yaml:"redirect_uris" json:"redirect_uris"`
	PostLogoutRedirectURIs             []string                            `yaml:"post_logout_redirect_uris" json:"post_logout_redirect_uris"`
	GrantTypes                         []spec.GrantType                    `yaml:"grant_types" json:"grant_types"`
	ResponseTypes                      []spec.ResponseType                 `yaml:"response_types" json:"response_types"`
	TokenEndpointAuthMethod            oauthdomain.TokenEndpointAuthMethod `yaml:"token_endpoint_auth_method" json:"token_endpoint_auth_method"`
	Scope                              string                              `yaml:"scope" json:"scope"`
	JWKS                               map[string]any                      `yaml:"jwks,omitempty" json:"jwks,omitempty"`
	JwksURI                            *string                             `yaml:"jwks_uri,omitempty" json:"jwks_uri,omitempty"`
	TLSClientAuthSubjectDN             *string                             `yaml:"tls_client_auth_subject_dn,omitempty" json:"tls_client_auth_subject_dn,omitempty"`
	IDTokenSignedResponseAlg           signingdomain.SignatureAlgorithm    `yaml:"id_token_signed_response_alg" json:"id_token_signed_response_alg"`
	RequirePushedAuthorizationRequests bool                                `yaml:"require_pushed_authorization_requests" json:"require_pushed_authorization_requests"`
	RequirePKCE                        bool                                `yaml:"require_pkce" json:"require_pkce"`
	DpopBoundAccessTokens              bool                                `yaml:"dpop_bound_access_tokens" json:"dpop_bound_access_tokens"`
	FapiProfile                        oauthdomain.FapiProfile             `yaml:"fapi_profile" json:"fapi_profile"`
	BackChannelLogoutURI               *string                             `yaml:"backchannel_logout_uri,omitempty" json:"backchannel_logout_uri,omitempty"`
	BackChannelLogoutSessionRequired   bool                                `yaml:"backchannel_logout_session_required" json:"backchannel_logout_session_required"`
	FrontChannelLogoutURI              *string                             `yaml:"frontchannel_logout_uri,omitempty" json:"frontchannel_logout_uri,omitempty"`
	FrontChannelLogoutSessionRequired  bool                                `yaml:"frontchannel_logout_session_required" json:"frontchannel_logout_session_required"`
	ClaimPolicy                        *ClaimPolicySeed                    `yaml:"claim_policy,omitempty" json:"claim_policy,omitempty"`
}

type SAMLServiceProviderSeed struct {
	EntityID                          string          `yaml:"entity_id" json:"entity_id"`
	IDPProfileID                      string          `yaml:"idp_profile_id" json:"idp_profile_id"`
	DisplayName                       string          `yaml:"display_name,omitempty" json:"display_name,omitempty"`
	ACSURLs                           []string        `yaml:"acs_urls" json:"acs_urls"`
	SLOURL                            string          `yaml:"slo_url,omitempty" json:"slo_url,omitempty"`
	Audience                          string          `yaml:"audience,omitempty" json:"audience,omitempty"`
	ClaimPolicy                       ClaimPolicySeed `yaml:"claim_policy" json:"claim_policy"`
	SignAssertion                     bool            `yaml:"sign_assertion" json:"sign_assertion"`
	SignResponse                      bool            `yaml:"sign_response" json:"sign_response"`
	WantAuthnRequestsSigned           bool            `yaml:"want_authn_requests_signed" json:"want_authn_requests_signed"`
	AuthnRequestSigningCertificatePEM string          `yaml:"authn_request_signing_certificate_pem,omitempty" json:"authn_request_signing_certificate_pem,omitempty"`
}

type WsFedRelyingPartySeed struct {
	Wtrealm     string                     `yaml:"wtrealm" json:"wtrealm"`
	DisplayName string                     `yaml:"display_name,omitempty" json:"display_name,omitempty"`
	ReplyURLs   []string                   `yaml:"reply_urls" json:"reply_urls"`
	Audience    string                     `yaml:"audience,omitempty" json:"audience,omitempty"`
	TokenType   wsfeddomain.WsFedTokenType `yaml:"token_type,omitempty" json:"token_type,omitempty"`
	ClaimPolicy ClaimPolicySeed            `yaml:"claim_policy" json:"claim_policy"`
}

type ClaimPolicySeed struct {
	NameID NameIDSeed      `yaml:"name_id" json:"name_id"`
	Rules  []ClaimRuleSeed `yaml:"rules" json:"rules"`
}

type NameIDSeed struct {
	Format          string `yaml:"format" json:"format"`
	SourceAttribute string `yaml:"source_attribute" json:"source_attribute"`
}

type ClaimRuleSeed struct {
	ClaimType  string                         `yaml:"claim_type" json:"claim_type"`
	Source     claimdomain.ClaimMappingSource `yaml:"source" json:"source"`
	SourceKey  string                         `yaml:"source_key,omitempty" json:"source_key,omitempty"`
	FixedValue string                         `yaml:"fixed_value,omitempty" json:"fixed_value,omitempty"`
	Required   bool                           `yaml:"required,omitempty" json:"required,omitempty"`
}

// ApplicationLogicalKey は application の要素と Application の操作の論理キーである。
func ApplicationLogicalKey(id string) string { return "application:" + id }

// UsesClientSecret は、トークンエンドポイントでクライアントシークレットを使う認証方式かを返す。
func UsesClientSecret(method oauthdomain.TokenEndpointAuthMethod) bool {
	return method == oauthdomain.AuthMethodClientSecretBasic || method == oauthdomain.AuthMethodClientSecretPost
}

// 連携先の操作と報告の論理キー。
func OAuth2ClientLogicalKey(clientID string) string        { return "oauth2-client:" + clientID }
func SAMLServiceProviderLogicalKey(entityID string) string { return "saml-sp:" + entityID }
func WsFedRelyingPartyLogicalKey(wtrealm string) string    { return "wsfed-rp:" + wtrealm }

// ProtocolLogicalKey は Application が参照する連携先の論理キーを返す。
func ProtocolLogicalKey(protocol appdomain.ApplicationProtocol) string {
	switch protocol.Type {
	case appdomain.ApplicationProtocolOIDC:
		return OAuth2ClientLogicalKey(protocol.ClientID)
	case appdomain.ApplicationProtocolSAML:
		return SAMLServiceProviderLogicalKey(protocol.EntityID)
	case appdomain.ApplicationProtocolWsFed:
		return WsFedRelyingPartyLogicalKey(protocol.Wtrealm)
	}
	return ""
}

// BindingLogicalKey は連携先の操作の論理キーを返す。weblink は連携先を持たない。
func (s ApplicationSeed) BindingLogicalKey() string {
	if protocol := s.Application("", time.Time{}).Protocol; protocol != nil {
		return ProtocolLogicalKey(*protocol)
	}
	return ""
}

// RequiresClientSecret は、適用にクライアントシークレットの参照が要るかを返す。
func (s ApplicationSeed) RequiresClientSecret() bool {
	return s.OIDC != nil && UsesClientSecret(s.OIDC.TokenEndpointAuthMethod)
}

// Validate は書き込みの前に分かる形の誤りを拒否する。値の妥当性は所有者の作成操作が検査する。
func (s ApplicationSeed) Validate() error {
	if strings.TrimSpace(s.ID) == "" || strings.TrimSpace(s.Name) == "" {
		return fmt.Errorf("application id and name are required")
	}
	bindings := 0
	for _, present := range []bool{s.OIDC != nil, s.SAML != nil, s.WsFed != nil} {
		if present {
			bindings++
		}
	}
	switch s.Kind {
	case appdomain.ApplicationWeblink:
		if bindings != 0 {
			return fmt.Errorf("weblink application %q must not have a protocol binding", s.ID)
		}
	case appdomain.ApplicationFederated, appdomain.ApplicationService:
		if bindings != 1 {
			return fmt.Errorf("application %q requires exactly one protocol binding", s.ID)
		}
	default:
		return fmt.Errorf("unsupported application kind %q", s.Kind)
	}
	switch {
	case s.OIDC != nil && strings.TrimSpace(s.OIDC.ClientID) == "":
		return fmt.Errorf("application %q oidc client_id is required", s.ID)
	case s.SAML != nil && strings.TrimSpace(s.SAML.EntityID) == "":
		return fmt.Errorf("application %q saml entity_id is required", s.ID)
	case s.SAML != nil && s.SAML.IDPProfileID != samldomain.DefaultIDPProfileID:
		return fmt.Errorf("application %q saml idp_profile_id must be %q", s.ID, samldomain.DefaultIDPProfileID)
	case s.WsFed != nil && strings.TrimSpace(s.WsFed.Wtrealm) == "":
		return fmt.Errorf("application %q wsfed wtrealm is required", s.ID)
	}
	return nil
}

// Application は適用で作る Application を返す。
func (s ApplicationSeed) Application(tenantID string, now time.Time) *appdomain.Application {
	app := &appdomain.Application{
		TenantID: tenantID, ID: s.ID, Name: s.Name, Kind: s.Kind, Status: appdomain.ApplicationActive,
		LaunchURL: s.LaunchURL, CreatedAt: now, UpdatedAt: now,
	}
	switch {
	case s.OIDC != nil:
		app.Protocol = &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: s.OIDC.ClientID}
	case s.SAML != nil:
		app.Protocol = &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolSAML, EntityID: s.SAML.EntityID}
	case s.WsFed != nil:
		app.Protocol = &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolWsFed, Wtrealm: s.WsFed.Wtrealm}
	}
	return app
}

// MatchesApplication は、保存済みの Application がこの要素の Application の構成と一致するかを返す。
// アイコンとカテゴリーは構成マニフェストが扱わないので比べない。
func (s ApplicationSeed) MatchesApplication(actual *appdomain.Application) bool {
	desired := s.Application(actual.TenantID, time.Time{})
	return actual.Name == desired.Name && actual.Kind == desired.Kind && actual.Status == desired.Status &&
		actual.LaunchURL == desired.LaunchURL && reflect.DeepEqual(actual.Protocol, desired.Protocol)
}

// OIDCClientSeedFrom は保存済みのクライアントを要素の形にする。書き出しと、ドリフトの比較が共有する。
func OIDCClientSeedFrom(c *oauthdomain.OAuth2Client) OIDCClientSeed {
	return OIDCClientSeed{
		ClientID: c.ClientID, ClientName: cloneString(c.ClientName), ClientType: c.ClientType,
		RedirectURIs: cloneList(c.RedirectURIs), PostLogoutRedirectURIs: cloneList(c.PostLogoutRedirectURIs),
		GrantTypes: cloneList(c.GrantTypes), ResponseTypes: cloneList(c.ResponseTypes),
		TokenEndpointAuthMethod: c.TokenEndpointAuthMethod, Scope: c.Scope, JWKS: normalizeJSONObject(c.JWKS),
		JwksURI: cloneString(c.JwksURI), TLSClientAuthSubjectDN: cloneString(c.TlsClientAuthSubjectDN),
		IDTokenSignedResponseAlg:           c.IDTokenSignedResponseAlg,
		RequirePushedAuthorizationRequests: c.RequirePushedAuthorizationRequests,
		RequirePKCE:                        c.RequirePKCE, DpopBoundAccessTokens: c.DpopBoundAccessTokens, FapiProfile: c.FapiProfile,
		BackChannelLogoutURI: cloneString(c.BackChannelLogoutURI), BackChannelLogoutSessionRequired: c.BackChannelLogoutSessionRequired,
		FrontChannelLogoutURI: cloneString(c.FrontChannelLogoutURI), FrontChannelLogoutSessionRequired: c.FrontChannelLogoutSessionRequired,
		ClaimPolicy: claimPolicySeedFromPointer(c.ClaimPolicy),
	}
}

// Client は適用で作るクライアントを返す。secretHash はシークレットで認証するクライアントだけが持つ。
func (s OIDCClientSeed) Client(tenantID string, secretHash *string, now time.Time) *oauthdomain.OAuth2Client {
	return &oauthdomain.OAuth2Client{
		TenantID: tenantID, ClientID: s.ClientID, ClientSecretHash: secretHash, ClientName: cloneString(s.ClientName),
		ClientType: s.ClientType, RedirectURIs: cloneList(s.RedirectURIs), PostLogoutRedirectURIs: cloneList(s.PostLogoutRedirectURIs),
		GrantTypes: cloneList(s.GrantTypes), ResponseTypes: cloneList(s.ResponseTypes),
		TokenEndpointAuthMethod: s.TokenEndpointAuthMethod, Scope: s.Scope, JWKS: normalizeJSONObject(s.JWKS),
		JwksURI: cloneString(s.JwksURI), TlsClientAuthSubjectDN: cloneString(s.TLSClientAuthSubjectDN),
		IDTokenSignedResponseAlg:           s.IDTokenSignedResponseAlg,
		RequirePushedAuthorizationRequests: s.RequirePushedAuthorizationRequests,
		RequirePKCE:                        s.RequirePKCE, DpopBoundAccessTokens: s.DpopBoundAccessTokens, FapiProfile: s.FapiProfile,
		BackChannelLogoutURI: cloneString(s.BackChannelLogoutURI), BackChannelLogoutSessionRequired: s.BackChannelLogoutSessionRequired,
		FrontChannelLogoutURI: cloneString(s.FrontChannelLogoutURI), FrontChannelLogoutSessionRequired: s.FrontChannelLogoutSessionRequired,
		ClaimPolicy: s.ClaimPolicy.policyPointer(), CreatedAt: now, UpdatedAt: now,
	}
}

func SAMLServiceProviderSeedFrom(sp *samldomain.SamlServiceProvider) SAMLServiceProviderSeed {
	return SAMLServiceProviderSeed{
		EntityID: sp.EntityID, IDPProfileID: sp.IDPProfileID, DisplayName: sp.DisplayName, ACSURLs: cloneList(sp.ACSURLs),
		SLOURL: sp.SLOURL, Audience: sp.Audience, ClaimPolicy: claimPolicySeedFrom(sp.ClaimPolicy),
		SignAssertion: sp.SignAssertion, SignResponse: sp.SignResponse, WantAuthnRequestsSigned: sp.WantAuthnRequestsSigned,
		AuthnRequestSigningCertificatePEM: sp.AuthnRequestSigningCertificatePEM,
	}
}

func (s SAMLServiceProviderSeed) ServiceProvider(tenantID string, now time.Time) *samldomain.SamlServiceProvider {
	return &samldomain.SamlServiceProvider{
		TenantID: tenantID, IDPProfileID: s.IDPProfileID, EntityID: s.EntityID, DisplayName: s.DisplayName,
		ACSURLs: cloneList(s.ACSURLs), SLOURL: s.SLOURL, Audience: s.Audience, ClaimPolicy: s.ClaimPolicy.policy(),
		SignAssertion: s.SignAssertion, SignResponse: s.SignResponse, WantAuthnRequestsSigned: s.WantAuthnRequestsSigned,
		AuthnRequestSigningCertificatePEM: s.AuthnRequestSigningCertificatePEM, CreatedAt: now, UpdatedAt: now,
	}
}

func WsFedRelyingPartySeedFrom(rp *wsfeddomain.WsFedRelyingParty) WsFedRelyingPartySeed {
	return WsFedRelyingPartySeed{
		Wtrealm: rp.Wtrealm, DisplayName: rp.DisplayName, ReplyURLs: cloneList(rp.ReplyURLs),
		Audience: rp.Audience, TokenType: rp.TokenType, ClaimPolicy: claimPolicySeedFrom(rp.ClaimPolicy),
	}
}

func (s WsFedRelyingPartySeed) RelyingParty(tenantID string, now time.Time) *wsfeddomain.WsFedRelyingParty {
	return &wsfeddomain.WsFedRelyingParty{
		TenantID: tenantID, Wtrealm: s.Wtrealm, DisplayName: s.DisplayName, ReplyURLs: cloneList(s.ReplyURLs),
		Audience: s.Audience, TokenType: s.TokenType, ClaimPolicy: s.ClaimPolicy.policy(), CreatedAt: now, UpdatedAt: now,
	}
}

func claimPolicySeedFromPointer(policy *claimdomain.ClaimMappingPolicy) *ClaimPolicySeed {
	if policy == nil {
		return nil
	}
	seed := claimPolicySeedFrom(*policy)
	return &seed
}

func claimPolicySeedFrom(policy claimdomain.ClaimMappingPolicy) ClaimPolicySeed {
	rules := make([]ClaimRuleSeed, 0, len(policy.Rules))
	for _, rule := range policy.Rules {
		rules = append(rules, ClaimRuleSeed(rule))
	}
	return ClaimPolicySeed{NameID: NameIDSeed(policy.NameID), Rules: rules}
}

func (s *ClaimPolicySeed) policyPointer() *claimdomain.ClaimMappingPolicy {
	if s == nil {
		return nil
	}
	policy := s.policy()
	return &policy
}

func (s ClaimPolicySeed) policy() claimdomain.ClaimMappingPolicy {
	var rules []claimdomain.ClaimMappingRule
	for _, rule := range s.Rules {
		rules = append(rules, claimdomain.ClaimMappingRule(rule))
	}
	return claimdomain.ClaimMappingPolicy{NameID: claimdomain.NameIdConfiguration(s.NameID), Rules: rules}
}

func cloneString(value *string) *string {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

// cloneList は nil と空の違いを消す。保存先によって空の配列の表し方が異なり、ドリフトに数えないため。
func cloneList[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return slices.Clone(values)
}

// normalizeJSONObject は JWKS を JSON の値の型に揃える。YAML と保存先で数値や配列の型が異なり、
// 同じ鍵をドリフトに数えないため。空の集合は持たないものとして扱う。
func normalizeJSONObject(value map[string]any) map[string]any {
	if len(value) == 0 {
		return nil
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return value
	}
	var normalized map[string]any
	if err := json.Unmarshal(encoded, &normalized); err != nil {
		return value
	}
	return normalized
}
