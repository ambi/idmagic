package domain

// OAuth2Client の双子定義。internal/shared/spec/oauth2.go から移設。
// ClientType / GrantType / ResponseType は shared/spec/policy.go の SCL permissions
// 評価エンジンおよび shared/spec に残る AuthorizationRequest からも参照されるため
// shared に残置し、本パッケージからは spec 経由で参照する。

import (
	"errors"
	"net/url"
	"slices"
	"time"

	claimdomain "github.com/ambi/idmagic/idmagic/claimmapping/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
)

type TokenEndpointAuthMethod string

const (
	AuthMethodClientSecretBasic TokenEndpointAuthMethod = "client_secret_basic"
	AuthMethodClientSecretPost  TokenEndpointAuthMethod = "client_secret_post"
	AuthMethodPrivateKeyJwt     TokenEndpointAuthMethod = "private_key_jwt"
	AuthMethodTlsClientAuth     TokenEndpointAuthMethod = "tls_client_auth"
	// AuthMethodSpiffeJwt は JWT-SVID をクライアントアサーションとして送る方式である
	// (draft-ietf-oauth-spiffe-client-auth-03 の 3.2 節)。資格情報はクライアントに持たず、
	// WorkloadIdentity の信頼設定と関連付けで検証する。
	AuthMethodSpiffeJwt TokenEndpointAuthMethod = "spiffe_jwt"
	// AuthMethodFederatedJwt は、外部の OIDC の発行者がワークロードに発行したトークンを
	// jwt-bearer のクライアントアサーションとして送る IdMagic 独自の方式である (REQ-OAUTH2-108)。
	// 資格情報はクライアントに持たず、WorkloadIdentity の oidc の信頼設定と関連付けで検証する。
	AuthMethodFederatedJwt TokenEndpointAuthMethod = "federated_jwt"
	AuthMethodNone         TokenEndpointAuthMethod = "none"
)

func (m TokenEndpointAuthMethod) Valid() bool {
	switch m {
	case AuthMethodClientSecretBasic, AuthMethodClientSecretPost,
		AuthMethodPrivateKeyJwt, AuthMethodTlsClientAuth, AuthMethodSpiffeJwt, AuthMethodFederatedJwt, AuthMethodNone:
		return true
	}
	return false
}

type FapiProfile string

const (
	FapiNone              FapiProfile = "none"
	FapiSecurityProfileV2 FapiProfile = "fapi_2_security_profile"
)

func (f FapiProfile) Valid() bool { return f == FapiNone || f == FapiSecurityProfileV2 }

type OAuth2Client struct {
	TenantID                           string                           `json:"tenant_id"`
	ClientID                           string                           `json:"client_id"`
	ApplicationID                      string                           `json:"application_id,omitempty"`
	ClientSecretHash                   *string                          `json:"client_secret_hash,omitempty"`
	ClientName                         *string                          `json:"client_name,omitempty"`
	ClientType                         spec.ClientType                  `json:"client_type"`
	RedirectURIs                       []string                         `json:"redirect_uris"`
	GrantTypes                         []spec.GrantType                 `json:"grant_types"`
	ResponseTypes                      []spec.ResponseType              `json:"response_types"`
	TokenEndpointAuthMethod            TokenEndpointAuthMethod          `json:"token_endpoint_auth_method"`
	Scope                              string                           `json:"scope"`
	JWKS                               map[string]any                   `json:"jwks,omitempty"`
	JwksURI                            *string                          `json:"jwks_uri,omitempty"`
	TlsClientAuthSubjectDN             *string                          `json:"tls_client_auth_subject_dn,omitempty"`
	IDTokenSignedResponseAlg           signingdomain.SignatureAlgorithm `json:"id_token_signed_response_alg"`
	RequirePushedAuthorizationRequests bool                             `json:"require_pushed_authorization_requests"`
	RequirePKCE                        bool                             `json:"require_pkce"`
	DpopBoundAccessTokens              bool                             `json:"dpop_bound_access_tokens"`
	FapiProfile                        FapiProfile                      `json:"fapi_profile"`
	BackChannelLogoutURI               *string                          `json:"backchannel_logout_uri,omitempty"`
	BackChannelLogoutSessionRequired   bool                             `json:"backchannel_logout_session_required"`
	FrontChannelLogoutURI              *string                          `json:"frontchannel_logout_uri,omitempty"`
	FrontChannelLogoutSessionRequired  bool                             `json:"frontchannel_logout_session_required"`
	// PostLogoutRedirectURIs は RP-Initiated Logout の戻り先である。認可用の RedirectURIs とは
	// 独立に照合し、片方の変更がもう片方の許可を広げないようにする (REQ-OAUTH2-023)。
	PostLogoutRedirectURIs []string `json:"post_logout_redirect_uris"`
	// FirstParty は IdP 自身が所有する信頼済みクライアント (管理コンソール /
	// アカウントポータル) を表す。resource owner が IdP 利用者自身であるため、
	// authorization_code フローで consent 画面をスキップする。
	FirstParty bool `json:"first_party"`
	// MetadataDocument は、管理者が許可した Client ID Metadata Document の URL を ClientID に持つ
	// クライアントを表す。保存するのはスコープの上限とアプリケーションとの関連付けだけで、
	// リダイレクト URI、認証方式、鍵は解決のたびに文書から得る (REQ-OAUTH2-118)。
	MetadataDocument bool      `json:"metadata_document,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
	// ClaimPolicy is this client's per-application claim release override
	// (allow/rename/remap within the tenant attribute-visibility floor).
	// nil means no override: only the existing scope-gated standard claims
	// (ClaimsForScopes) are issued.
	ClaimPolicy               *claimdomain.ClaimMappingPolicy `json:"claim_policy,omitempty"`
	McpEntitlementResourceIDs []string                        `json:"mcp_entitlement_resource_ids,omitempty"`
}

// UsesFapi2SecurityProfile は クライアントが FAPI 2.0 Security Profile を選択して
// いるかを返す。プロファイルの追加制約は、選択したクライアントにだけ掛かる
// (FAPI2-PROFILE-SELECTION)。
//
// 制約は選択から毎回導く。登録時に派生フラグを立てて保存すると、そのフラグだけを
// 後から落とせてしまい、`fapi_profile` は選択のまま制約が消えた状態を作れる。
func (c OAuth2Client) UsesFapi2SecurityProfile() bool {
	return c.FapiProfile == FapiSecurityProfileV2
}

// MustUsePushedAuthorizationRequests は 認可リクエストを PAR 経由に限るかを返す。
// クライアント個別の設定に加え、FAPI 2.0 プロファイルの選択でも必須になる
// (FAPI2-PAR-PKCE)。
func (c OAuth2Client) MustUsePushedAuthorizationRequests() bool {
	return c.RequirePushedAuthorizationRequests || c.UsesFapi2SecurityProfile()
}

// MustUsePKCE は、明示設定で公開クライアントと FAPI の必須条件を解除しない。
func (c OAuth2Client) MustUsePKCE() bool {
	return c.ClientType == spec.ClientPublic || c.TokenEndpointAuthMethod == AuthMethodNone || c.UsesFapi2SecurityProfile() || c.RequirePKCE
}

// SenderConstraintSatisfied は 提示された証拠がこのクライアントに要求される送信者
// 制約を満たすかを返す。FAPI 2.0 プロファイルを選択したクライアントのアクセス
// トークンは DPoP か mTLS で送信者に束縛されていなければならない
// (FAPI2-SENDER-CONSTRAINT)。
//
// 証拠を引数で受けるのは、DPoP 証明の鍵サムプリントも mTLS 証明書のサムプリントも
// トランスポートの事実であり、クライアント自身からは取り出せないからである。判断を
// ここに置き、証拠の供給を入口に残すことで、HTTP を起動しなくてもこの判断を読める。
func (c OAuth2Client) SenderConstraintSatisfied(dpopJKT, mtlsThumbprint string) bool {
	if !c.UsesFapi2SecurityProfile() {
		return true
	}
	return dpopJKT != "" || mtlsThumbprint != ""
}

// fapi2ClientAuthMethods は FAPI 2.0 プロファイルが許すクライアント認証方式である
// (FAPI2-CLIENT-AUTH)。共有シークレットを使う 2 方式と `none` は入らない。
var fapi2ClientAuthMethods = []TokenEndpointAuthMethod{
	AuthMethodPrivateKeyJwt, AuthMethodTlsClientAuth,
}

// agentClientAuthMethods は Agent に束縛したクライアントに許す認証方式である
// (AIMS00-AGENT-CLIENT-AUTH)。共有シークレットを使う 2 方式と `none` は入らない。
// `spiffe_jwt` と `federated_jwt` は鍵の所有を要求ごとには証明しないが、実行環境が発行する
// 短命のトークンで認証し、長期のシークレットを配らないので許す。FAPI 2.0 の許可集合
// (FAPI2-CLIENT-AUTH) はこの二つを含まないため、二つの集合は分けて持つ。
var agentClientAuthMethods = []TokenEndpointAuthMethod{
	AuthMethodPrivateKeyJwt, AuthMethodTlsClientAuth, AuthMethodSpiffeJwt, AuthMethodFederatedJwt,
}

// AgentClientAuthMethodAllowed はクライアントの認証方式を Agent のクライアントに許すかを返す。
// Agent に束縛できるのは、この方式のクライアントと Client ID Metadata Document のクライアントだけである
// (AIMS00-AGENT-CLIENT-AUTH)。後者の公開クライアントが使えるグラントは AgentGrantAllowed が限る。
func (c OAuth2Client) AgentClientAuthMethodAllowed() bool {
	return c.MetadataDocument || slices.Contains(agentClientAuthMethods, c.TokenEndpointAuthMethod)
}

// AgentGrantAllowed は、Agent に束縛したクライアントのトークン要求を、認証方式とグラントから受け付けてよいかを
// 返す (REQ-OAUTH2-055)。公開クライアントは client_id を知る誰でも名乗れるので、ユーザーのサインインと同意を経る
// グラントだけを許す。
func (c OAuth2Client) AgentGrantAllowed(grant spec.GrantType) bool {
	if slices.Contains(agentClientAuthMethods, c.TokenEndpointAuthMethod) {
		return true
	}
	return c.MetadataDocument && c.TokenEndpointAuthMethod == AuthMethodNone &&
		(grant == spec.GrantAuthorizationCode || grant == spec.GrantRefreshToken)
}

func ValidateLogoutURI(raw string) bool {
	parsed, err := url.Parse(raw)
	return err == nil && parsed.Scheme == "https" && parsed.Host != "" && parsed.User == nil && parsed.Fragment == ""
}

// IDTokenSigningAlgorithm は、OIDC の省略時の RS256 と FAPI の PS256 制約を一か所で解決する。
func (c OAuth2Client) IDTokenSigningAlgorithm() (signingdomain.SignatureAlgorithm, error) {
	alg := c.IDTokenSignedResponseAlg
	if alg == "" {
		alg = signingdomain.SigAlgRS256
	}
	if alg != signingdomain.SigAlgRS256 && alg != signingdomain.SigAlgPS256 {
		return "", errors.New("unsupported id_token_signed_response_alg")
	}
	if c.UsesFapi2SecurityProfile() && alg != signingdomain.SigAlgPS256 {
		return "", errors.New("fapi_2_security_profile requires explicit PS256 for ID tokens")
	}
	return alg, nil
}

func (c OAuth2Client) Validate() error {
	_, signingErr := c.IDTokenSigningAlgorithm()
	clientIDLength := spec.Chars(1, spec.LengthClientID)
	if c.MetadataDocument {
		clientIDLength = spec.Chars(1, spec.LengthURI)
	}
	return spec.All(
		spec.Required("ClientID", c.ClientID, clientIDLength),
		spec.Condition(!c.MetadataDocument || (IsClientIDMetadataDocumentURL(c.ClientID) && len(c.ClientID) <= spec.LengthURI), "client_id must be a valid client ID metadata document URL of at most 2048 bytes"),
		spec.OptionalPtr("ClientName", c.ClientName, spec.Chars(1, spec.LengthDisplayName)),
		// 証明書の Subject DN は外部が値を決める。索引の鍵ではないので資源の上限は
		// 要らないが、保存量を無制限にしてよい理由にもならない。
		spec.OptionalPtr("TlsClientAuthSubjectDN", c.TlsClientAuthSubjectDN, spec.CharsAtMost(spec.LengthSubjectDN)),
		spec.Required("ClientType", c.ClientType, spec.Must(spec.ClientType.Valid, "client_type is not in enum")),
		spec.Each("RedirectURIs", c.RedirectURIs, spec.URL()),
		// HTTPS の制約は登録の入口が掛ける。移行で redirect_uris から複製した既存の値は
		// http の開発用 URI を含み得るので、読み出しを壊さないよう URL の形だけを検査する。
		spec.Each("PostLogoutRedirectURIs", c.PostLogoutRedirectURIs, spec.URL()),
		spec.OptionalPtr("BackChannelLogoutURI", c.BackChannelLogoutURI, spec.URL(), spec.Must(ValidateLogoutURI,
			"backchannel_logout_uri must be https and must not contain userinfo or fragment")),
		spec.OptionalPtr("FrontChannelLogoutURI", c.FrontChannelLogoutURI, spec.URL(), spec.Must(ValidateLogoutURI,
			"frontchannel_logout_uri must be https and must not contain userinfo or fragment")),
		spec.Condition(c.MetadataDocument || len(c.GrantTypes) > 0, "grant_types must not be empty"),
		spec.Each("GrantTypes", c.GrantTypes, spec.Must(spec.GrantType.Valid, "grant_type is not in enum")),
		spec.Each("ResponseTypes", c.ResponseTypes, spec.Must(spec.ResponseType.Valid, "response_type is not in enum")),
		spec.Required("TokenEndpointAuthMethod", c.TokenEndpointAuthMethod,
			spec.Must(TokenEndpointAuthMethod.Valid, "token_endpoint_auth_method is not in enum")),
		spec.Required("IDTokenSignedResponseAlg", c.IDTokenSignedResponseAlg),
		spec.Condition(signingErr == nil, "id_token_signed_response_alg is unsupported or incompatible with fapi_profile"),
		spec.Required("FapiProfile", c.FapiProfile, spec.Must(FapiProfile.Valid, "fapi_profile is not in enum")),
		spec.Required("CreatedAt", c.CreatedAt),
		spec.Required("UpdatedAt", c.UpdatedAt),
		spec.Condition(c.hasCredentialsForAuthMethod(), "client authentication method requires matching credentials"),
		// redirect 系グラント (authorization_code) は redirect_uri を必須とする
		// (RFC 6749 §3.1.2)。client_credentials のみの M2M クライアントは redirect を持たない。
		spec.Condition(!clientUsesRedirect(&c) || len(c.RedirectURIs) > 0,
			"redirect_uris is required for redirect-based grants"),
		// クライアント認証方式は保存されたクライアント自身の属性なので、要求ごとに
		// 評価せず不変項として閉じる。保存できたクライアントは必ず適合している形に
		// なり、/register と admin の作成・更新が 1 か所でそろう
		// (FAPI2-CLIENT-AUTH)。
		spec.Condition(!c.UsesFapi2SecurityProfile() || slices.Contains(fapi2ClientAuthMethods, c.TokenEndpointAuthMethod),
			"fapi_2_security_profile requires private_key_jwt or tls_client_auth"),
	)
}

func (c OAuth2Client) hasCredentialsForAuthMethod() bool {
	switch c.TokenEndpointAuthMethod {
	case AuthMethodPrivateKeyJwt:
		return hasJWKs(c.JWKS) || c.JwksURI != nil && *c.JwksURI != ""
	case AuthMethodTlsClientAuth:
		return c.TlsClientAuthSubjectDN != nil && *c.TlsClientAuthSubjectDN != ""
	default:
		return true
	}
}

func hasJWKs(jwks map[string]any) bool {
	switch keys := jwks["keys"].(type) {
	case []any:
		return len(keys) > 0
	case []map[string]any:
		return len(keys) > 0
	default:
		return false
	}
}

// clientUsesRedirect は client が redirect 系グラント (authorization_code) または
// code response_type を使うかを返す。これらは redirect_uri を必要とする。
func clientUsesRedirect(client *OAuth2Client) bool {
	return slices.Contains(client.GrantTypes, spec.GrantAuthorizationCode) ||
		slices.Contains(client.ResponseTypes, spec.ResponseTypeCode)
}

// ===============================================================
// イベント
// ===============================================================

type ClientRegistered struct {
	At         time.Time       `json:"-"`
	TenantID   string          `json:"tenantId"`
	ClientID   string          `json:"clientId"`
	ClientType spec.ClientType `json:"clientType"`
}

func (e *ClientRegistered) EventType() string     { return "ClientRegistered" }
func (e *ClientRegistered) OccurredAt() time.Time { return e.At }

type AdminOAuth2ClientCreated struct {
	At          time.Time `json:"-"`
	TenantID    string    `json:"tenantId"`
	ActorUserID string    `json:"actorUserId"`
	ClientID    string    `json:"clientId"`
}

func (e *AdminOAuth2ClientCreated) EventType() string     { return "AdminOAuth2ClientCreated" }
func (e *AdminOAuth2ClientCreated) OccurredAt() time.Time { return e.At }

type AdminOAuth2ClientUpdated struct {
	At            time.Time `json:"-"`
	TenantID      string    `json:"tenantId"`
	ActorUserID   string    `json:"actorUserId"`
	ClientID      string    `json:"clientId"`
	ChangedFields []string  `json:"changedFields"`
}

func (e *AdminOAuth2ClientUpdated) EventType() string     { return "AdminOAuth2ClientUpdated" }
func (e *AdminOAuth2ClientUpdated) OccurredAt() time.Time { return e.At }

type AdminOAuth2ClientDeleted struct {
	At          time.Time `json:"-"`
	TenantID    string    `json:"tenantId"`
	ActorUserID string    `json:"actorUserId"`
	ClientID    string    `json:"clientId"`
}

func (e *AdminOAuth2ClientDeleted) EventType() string     { return "AdminOAuth2ClientDeleted" }
func (e *AdminOAuth2ClientDeleted) OccurredAt() time.Time { return e.At }

type ClientSecretRotated struct {
	At                 time.Time  `json:"-"`
	TenantID           string     `json:"tenantId"`
	ActorUserID        string     `json:"actorUserId"`
	ClientID           string     `json:"clientId"`
	GraceUntil         *time.Time `json:"graceUntil,omitempty"`
	RevokedImmediately bool       `json:"revokedImmediately"`
}

func (e *ClientSecretRotated) EventType() string     { return "ClientSecretRotated" }
func (e *ClientSecretRotated) OccurredAt() time.Time { return e.At }

type ClientSecretIssued struct {
	At           time.Time `json:"-"`
	TenantID     string    `json:"tenantId"`
	ActorUserID  string    `json:"actorUserId"`
	ClientID     string    `json:"clientId"`
	CredentialID string    `json:"credentialId"`
	ExpiresAt    time.Time `json:"expiresAt"`
}

func (e *ClientSecretIssued) EventType() string     { return "ClientSecretIssued" }
func (e *ClientSecretIssued) OccurredAt() time.Time { return e.At }

type ClientSecretRevoked struct {
	At           time.Time `json:"-"`
	TenantID     string    `json:"tenantId"`
	ActorUserID  string    `json:"actorUserId"`
	ClientID     string    `json:"clientId"`
	CredentialID string    `json:"credentialId"`
}

func (e *ClientSecretRevoked) EventType() string     { return "ClientSecretRevoked" }
func (e *ClientSecretRevoked) OccurredAt() time.Time { return e.At }
