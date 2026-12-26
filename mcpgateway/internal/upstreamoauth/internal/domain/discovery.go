package domain

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"
)

// RegistrationMethod はコネクタのクライアントを認可サーバーへ登録した方法である (REQ-UPSTREAMOAUTH-021)。
type RegistrationMethod string

const (
	RegistrationManual           RegistrationMethod = "manual"
	RegistrationMetadataDocument RegistrationMethod = "client_id_metadata_document"
	RegistrationDynamic          RegistrationMethod = "dynamic"
)

// DiscoveredAuthentication は中継先が求める認証である。
type DiscoveredAuthentication string

const (
	AuthenticationIdmagicToken  DiscoveredAuthentication = "idmagic_token"
	AuthenticationUpstreamOAuth DiscoveredAuthentication = "upstream_oauth"
	AuthenticationUnknown       DiscoveredAuthentication = "unknown"
)

// DiscoveryFailure は検出できなかった理由である (REQ-UPSTREAMOAUTH-020)。空文字列は失敗がないことを表す。
type DiscoveryFailure string

const (
	FailureAuthenticationNotRequired DiscoveryFailure = "authentication_not_required"
	FailureMetadataNotFound          DiscoveryFailure = "metadata_not_found"
	FailureMetadataInvalid           DiscoveryFailure = "metadata_invalid"
	FailureResourceMismatch          DiscoveryFailure = "resource_mismatch"
	FailureServerMetadataNotFound    DiscoveryFailure = "authorization_server_metadata_not_found"
	FailureServerMetadataInvalid     DiscoveryFailure = "authorization_server_metadata_invalid"
	FailureIssuerMismatch            DiscoveryFailure = "issuer_mismatch"
	FailurePKCENotSupported          DiscoveryFailure = "pkce_not_supported"
	FailureUnreachable               DiscoveryFailure = "unreachable"
)

const scopeOfflineAccess = "offline_access"

// Discovery は検出の結果である。Server は AuthenticationUpstreamOAuth のとき、Failure は
// AuthenticationUnknown のときだけ持つ。
type Discovery struct {
	Authentication DiscoveredAuthentication
	Server         *DiscoveredServer
	Failure        DiscoveryFailure
}

// DiscoveryFailed は理由だけを持つ結果を返す。
func DiscoveryFailed(failure DiscoveryFailure) Discovery {
	return Discovery{Authentication: AuthenticationUnknown, Failure: failure}
}

// DiscoveredServer は検査を通った認可サーバーと、トークンの宛先である。
type DiscoveredServer struct {
	Issuer, Resource                                         string
	AuthorizationEndpoint, TokenEndpoint, RevocationEndpoint string
	RegistrationEndpoint                                     string
	Scopes                                                   []string
	// ResponseIssRequired は、認可応答に iss を含めると宣言したことを表す (RFC 9207)。
	ResponseIssRequired       bool
	metadataDocumentSupported bool
	// authMethods は対応するクライアント認証である。宣言がなければ nil である。
	authMethods []string
}

// Registration は資格情報を入力しないときの登録方法を返す。tenantIssuer の文書を認可サーバーが
// 読めなければ、文書による登録を選ばない。
func (s DiscoveredServer) Registration(tenantIssuer string) RegistrationMethod {
	_, hostable := ParseOutboundURL(tenantIssuer)
	acceptsPublic := s.authMethods == nil || slices.Contains(s.authMethods, string(AuthMethodNone))
	if s.metadataDocumentSupported && acceptsPublic && hostable == nil {
		return RegistrationMetadataDocument
	}
	if _, ok := s.DynamicAuthMethod(); ok && s.RegistrationEndpoint != "" {
		return RegistrationDynamic
	}
	return RegistrationManual
}

// DynamicAuthMethod は動的に登録するクライアントの認証方式を返す。宣言がない認可サーバーは、
// RFC 8414 §2 に従い client_secret_basic に対応するものとして扱う。
func (s DiscoveredServer) DynamicAuthMethod() (TokenEndpointAuthMethod, bool) {
	if s.authMethods == nil {
		return AuthMethodClientSecretBasic, true
	}
	for _, method := range []TokenEndpointAuthMethod{AuthMethodNone, AuthMethodClientSecretBasic, AuthMethodClientSecretPost} {
		if slices.Contains(s.authMethods, string(method)) {
			return method, true
		}
	}
	return "", false
}

// SecretAuthMethod は、手入力したシークレットを使う認証方式を返す。
func (s DiscoveredServer) SecretAuthMethod() TokenEndpointAuthMethod {
	if !slices.Contains(s.authMethods, string(AuthMethodClientSecretBasic)) && slices.Contains(s.authMethods, string(AuthMethodClientSecretPost)) {
		return AuthMethodClientSecretPost
	}
	return AuthMethodClientSecretBasic
}

// ResourceMetadata は保護リソースのメタデータのうち、検出に使う値である。
type ResourceMetadata struct {
	Resource             string
	AuthorizationServers []string
	Scopes               []string
}

// ParseResourceMetadata は RFC 9728 §3.3 に従い、resource が中継先の URL と一致する本文だけを受け入れる。
// documentURL がオリジン直下のメタデータなら、オリジンを指す resource も受け入れる。
func ParseResourceMetadata(raw []byte, documentURL, target string) (ResourceMetadata, DiscoveryFailure) {
	var document struct {
		Resource             string          `json:"resource"`
		AuthorizationServers []string        `json:"authorization_servers"`
		Scopes               json.RawMessage `json:"scopes_supported"`
	}
	if json.Unmarshal(raw, &document) != nil {
		return ResourceMetadata{}, FailureMetadataInvalid
	}
	if document.Resource != target && !namesOrigin(document.Resource, documentURL, target) {
		return ResourceMetadata{}, FailureResourceMismatch
	}
	if len(document.AuthorizationServers) == 0 || document.AuthorizationServers[0] == "" {
		return ResourceMetadata{}, FailureMetadataInvalid
	}
	metadata := ResourceMetadata{Resource: document.Resource, AuthorizationServers: document.AuthorizationServers}
	// 形の違うスコープは候補にしないだけで、検出を止めない。
	_ = json.Unmarshal(document.Scopes, &metadata.Scopes)
	return metadata, ""
}

func namesOrigin(resource, documentURL, target string) bool {
	parsed, err := url.Parse(target)
	if err != nil {
		return false
	}
	origin := parsed.Scheme + "://" + parsed.Host
	return documentURL == origin+"/.well-known/oauth-protected-resource" && strings.TrimSuffix(resource, "/") == origin
}

// AuthorizationServerMetadataURLs は、発行者のメタデータの URL を MCP の Authorization 仕様が定める順に返す。
func AuthorizationServerMetadataURLs(issuer string) ([]string, error) {
	parsed, err := ParseOutboundURL(issuer)
	if err != nil {
		return nil, err
	}
	origin := parsed.Scheme + "://" + parsed.Host
	path := strings.TrimSuffix(parsed.EscapedPath(), "/")
	urls := []string{origin + "/.well-known/oauth-authorization-server" + path, origin + "/.well-known/openid-configuration" + path}
	if path != "" {
		urls = append(urls, origin+path+"/.well-known/openid-configuration")
	}
	return urls, nil
}

// ParseAuthorizationServerMetadata は RFC 8414 §3.3 に従い、issuer が一致する本文だけを受け入れる。
// Resource と Scopes は、呼び出し側が保護リソースの側から決める。
func ParseAuthorizationServerMetadata(raw []byte, issuer string) (*DiscoveredServer, DiscoveryFailure) {
	var document struct {
		Issuer                    string   `json:"issuer"`
		AuthorizationEndpoint     string   `json:"authorization_endpoint"`
		TokenEndpoint             string   `json:"token_endpoint"`
		RevocationEndpoint        string   `json:"revocation_endpoint"`
		RegistrationEndpoint      string   `json:"registration_endpoint"`
		CodeChallengeMethods      []string `json:"code_challenge_methods_supported"`
		AuthMethods               []string `json:"token_endpoint_auth_methods_supported"`
		Scopes                    []string `json:"scopes_supported"`
		ResponseIss               bool     `json:"authorization_response_iss_parameter_supported"`
		MetadataDocumentSupported bool     `json:"client_id_metadata_document_supported"`
	}
	if json.Unmarshal(raw, &document) != nil {
		return nil, FailureServerMetadataInvalid
	}
	if document.Issuer != issuer {
		return nil, FailureIssuerMismatch
	}
	endpoints := []string{document.AuthorizationEndpoint, document.TokenEndpoint}
	for _, optional := range []string{document.RevocationEndpoint, document.RegistrationEndpoint} {
		if optional != "" {
			endpoints = append(endpoints, optional)
		}
	}
	for _, endpoint := range endpoints {
		if _, err := ParseOutboundURL(endpoint); err != nil {
			return nil, FailureServerMetadataInvalid
		}
	}
	if !slices.Contains(document.CodeChallengeMethods, "S256") {
		return nil, FailurePKCENotSupported
	}
	server := &DiscoveredServer{
		Issuer: issuer, AuthorizationEndpoint: document.AuthorizationEndpoint, TokenEndpoint: document.TokenEndpoint,
		RevocationEndpoint: document.RevocationEndpoint, RegistrationEndpoint: document.RegistrationEndpoint,
		ResponseIssRequired: document.ResponseIss, metadataDocumentSupported: document.MetadataDocumentSupported, authMethods: document.AuthMethods,
	}
	if slices.Contains(document.Scopes, scopeOfflineAccess) {
		server.Scopes = []string{scopeOfflineAccess}
	}
	return server, ""
}

// Protect は、認可サーバーを保護リソースとスコープの候補に結ぶ。
func (s *DiscoveredServer) Protect(resource string, scopes []string) {
	combined := []string{}
	for _, scope := range slices.Concat(scopes, s.Scopes) {
		if scope != "" && !slices.Contains(combined, scope) {
			combined = append(combined, scope)
		}
	}
	s.Resource, s.Scopes = resource, combined
}

// BearerChallenge は 401 の WWW-Authenticate のうち、検出に使う値である。
type BearerChallenge struct {
	ResourceMetadata string
	Scopes           []string
}

// ParseBearerChallenge は WWW-Authenticate の値から、最初の Bearer のチャレンジを読む。
func ParseBearerChallenge(headers []string) BearerChallenge {
	for _, header := range headers {
		if parameters, ok := bearerParameters(header); ok {
			return BearerChallenge{ResourceMetadata: parameters["resource_metadata"], Scopes: strings.Fields(parameters["scope"])}
		}
	}
	return BearerChallenge{}
}

// bearerParameters は、方式と auth-param がカンマで並ぶ値 (RFC 9110 §11.6.1) から Bearer の auth-param を集める。
func bearerParameters(header string) (map[string]string, bool) {
	parameters, bearer, found := map[string]string{}, false, false
	rest := header
	for {
		rest = strings.TrimLeft(rest, " \t,")
		if rest == "" {
			return parameters, found
		}
		end := strings.IndexAny(rest, " \t,=")
		if end < 0 {
			end = len(rest)
		}
		name := strings.ToLower(rest[:end])
		rest = rest[end:]
		after, isParameter := strings.CutPrefix(strings.TrimLeft(rest, " \t"), "=")
		if !isParameter {
			if found {
				return parameters, true
			}
			bearer = name == "bearer"
			found = bearer
			continue
		}
		var value string
		value, rest = challengeValue(strings.TrimLeft(after, " \t"))
		if _, duplicate := parameters[name]; bearer && !duplicate {
			parameters[name] = value
		}
	}
}

// challengeValue は先頭の token か quoted-string と、残りを返す。
func challengeValue(text string) (value, rest string) {
	if !strings.HasPrefix(text, `"`) {
		if end := strings.IndexAny(text, " \t,"); end >= 0 {
			return text[:end], text[end:]
		}
		return text, ""
	}
	var decoded strings.Builder
	for i := 1; i < len(text); i++ {
		switch text[i] {
		case '"':
			return decoded.String(), text[i+1:]
		case '\\':
			i++
			if i == len(text) {
				return decoded.String(), ""
			}
		}
		decoded.WriteByte(text[i])
	}
	return decoded.String(), ""
}
