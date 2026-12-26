package handlers_http

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ambi/idmagic/backend/shared/spec"
	signingdomain "github.com/ambi/idmagic/backend/signingkeys/domain"
)

type authorizeRequest struct {
	ClientID            string
	RedirectURI         string
	ResponseType        string
	Scope               string
	StateParam          string
	Nonce               string
	CodeChallenge       string
	CodeChallengeMethod string
	Prompt              string
	MaxAge              *int
	AcrValues           string
	// ResponseMode は対応する一つの値のときだけ入る。空は query であり、拒否も query で返す
	// (REQ-OAUTH2-103)。
	ResponseMode spec.ResponseMode
}

var singleValueAuthorizationParameters = map[string]struct{}{
	"client_id": {}, "redirect_uri": {}, "response_type": {}, "scope": {}, "state": {}, "nonce": {},
	"code_challenge": {}, "code_challenge_method": {}, "prompt": {}, "max_age": {}, "acr_values": {},
	"request_uri": {}, "authorization_details": {}, "response_mode": {},
}

// redirectionParameters は、認可のエラーを返す先を決めるパラメーターである。重複すると、どの値で
// リダイレクトしてもクライアントか攻撃者の一方の意図に従うことになるので、リダイレクトせずに拒否する
// (REQ-OAUTH2-005)。request_uri は、保存した PAR の値で返す先を決めるので同じく扱う。
var redirectionParameters = []string{"client_id", "redirect_uri", "state", "request_uri"}

func validateRedirectionParameterCardinality(values url.Values) error {
	for _, key := range redirectionParameters {
		if len(values[key]) > 1 {
			return fmt.Errorf("authorization parameter %s must occur exactly once", key)
		}
	}
	return nil
}

func validateAuthorizationParameterCardinality(values url.Values) error {
	for key, values := range values {
		if _, securitySensitive := singleValueAuthorizationParameters[key]; securitySensitive && len(values) != 1 {
			return fmt.Errorf("authorization parameter %s must occur exactly once", key)
		}
	}
	return nil
}

// parseAuthorizeRequest は要求に現れた parameter だけを読む。必須の判定は parameter の
// 有無で行い、空の値は現れたものとして扱う。
// 失敗しても読めた値を返すのは、呼び出し元が client_id と redirect_uri でエラーを返す先を決めるためである。
func parseAuthorizeRequest(values url.Values) (authorizeRequest, error) {
	var issues validationIssues
	if err := validateAuthorizationParameterCardinality(values); err != nil {
		issues.add("", err.Error())
	}
	required := func(key string) string {
		if !values.Has(key) {
			issues.add(key, "is required")
		}
		return values.Get(key)
	}
	request := authorizeRequest{
		ClientID:            required("client_id"),
		RedirectURI:         values.Get("redirect_uri"),
		ResponseType:        required("response_type"),
		Scope:               values.Get("scope"),
		StateParam:          values.Get("state"),
		Nonce:               values.Get("nonce"),
		CodeChallenge:       values.Get("code_challenge"),
		CodeChallengeMethod: values.Get("code_challenge_method"),
		Prompt:              values.Get("prompt"),
		AcrValues:           values.Get("acr_values"),
	}
	for _, key := range []string{"code_challenge", "code_challenge_method"} {
		if values.Has(key) && values.Get(key) == "" {
			issues.add(key, "must not be empty")
		}
	}
	// 省けるかは登録件数と openid の有無で決まるので、use case が判断する。
	if values.Has("redirect_uri") && !spec.IsURL(request.RedirectURI) {
		issues.add("redirect_uri", "must be a valid URL")
	}
	// 重複は上の単一値の検査が報告する。fragment は Implicit と Hybrid を提供しないので受け付けない。
	if modes := values["response_mode"]; len(modes) == 1 {
		if mode := spec.ResponseMode(modes[0]); mode.Valid() {
			request.ResponseMode = mode
		} else {
			issues.add("response_mode", fmt.Sprintf("must be one of [%s %s]", spec.ResponseModeQuery, spec.ResponseModeFormPost))
		}
	}
	if values.Has("max_age") {
		maxAge, err := strconv.Atoi(values.Get("max_age"))
		switch {
		case err != nil:
			issues.add("max_age", "number is invalid")
		case maxAge < 0:
			request.MaxAge = &maxAge
			issues.add("max_age", "number must be greater than or equal to 0")
		default:
			request.MaxAge = &maxAge
		}
	}
	return request, issues.err()
}

type registerClientRequest struct {
	ClientName                        string                            `json:"client_name"`
	ClientType                        string                            `json:"client_type"`
	RedirectURIs                      []string                          `json:"redirect_uris"`
	GrantTypes                        []string                          `json:"grant_types"`
	ResponseTypes                     []string                          `json:"response_types"`
	TokenEndpointAuthMethod           string                            `json:"token_endpoint_auth_method"`
	Scope                             string                            `json:"scope"`
	JWKS                              map[string]any                    `json:"jwks"`
	JwksURI                           *string                           `json:"jwks_uri"`
	TlsClientAuthSubjectDN            *string                           `json:"tls_client_auth_subject_dn"`
	IDTokenSignedResponseAlg          *signingdomain.SignatureAlgorithm `json:"id_token_signed_response_alg"`
	RequirePAR                        bool                              `json:"require_pushed_authorization_requests"`
	RequirePKCE                       bool                              `json:"require_pkce"`
	DpopBoundAccessTokens             bool                              `json:"dpop_bound_access_tokens"`
	FapiProfile                       string                            `json:"fapi_profile"`
	BackChannelLogoutURI              *string                           `json:"backchannel_logout_uri"`
	BackChannelLogoutSessionRequired  bool                              `json:"backchannel_logout_session_required"`
	FrontChannelLogoutURI             *string                           `json:"frontchannel_logout_uri"`
	FrontChannelLogoutSessionRequired bool                              `json:"frontchannel_logout_session_required"`
}

// adminClientCreateRequest は、登録の内容か Client ID Metadata Document の URL のどちらかでクライアントを作る要求である。
type adminClientCreateRequest struct {
	registerClientRequest
	ClientIDMetadataDocument *string `json:"client_id_metadata_document"`
}

// describesClient は、文書から得る項目を要求が直接指定したかを返す。
func (r registerClientRequest) describesClient() bool {
	return r.ClientName != "" || r.ClientType != "" || len(r.RedirectURIs) > 0 || len(r.GrantTypes) > 0 ||
		len(r.ResponseTypes) > 0 || r.TokenEndpointAuthMethod != "" || r.JWKS != nil || r.JwksURI != nil || r.TlsClientAuthSubjectDN != nil
}

var (
	registrableClientTypes = []string{"public", "confidential"}
	registrableAuthMethods = []string{
		"client_secret_basic",
		"client_secret_post",
		"private_key_jwt",
		"tls_client_auth",
		"spiffe_jwt",
		"federated_jwt",
		"none",
	}
	registrableFapiProfiles = []string{"none", "fapi_2_security_profile"}
)

// validateRegisterClientRequest は空の値を未指定として扱い、指定された値だけを検査する。
// 違反は Go のフィールド名で報告する。
func validateRegisterClientRequest(request *registerClientRequest) error {
	var issues validationIssues
	if utf8.RuneCountInString(request.ClientName) > spec.LengthDisplayName {
		issues.add("ClientName", fmt.Sprintf("must be at most %d characters", spec.LengthDisplayName))
	}
	issues.oneOf("ClientType", request.ClientType, registrableClientTypes)
	for i, uri := range request.RedirectURIs {
		if uri != "" && !spec.IsURL(uri) {
			issues.add(fmt.Sprintf("RedirectURIs[%d]", i), "must be a valid URL")
		}
	}
	for i, grant := range request.GrantTypes {
		if grant != "" && !spec.GrantType(grant).Valid() {
			issues.add(fmt.Sprintf("GrantTypes[%d]", i), "grant_type is not in enum")
		}
	}
	for i, responseType := range request.ResponseTypes {
		issues.oneOf(fmt.Sprintf("ResponseTypes[%d]", i), responseType, []string{"code"})
	}
	issues.oneOf("TokenEndpointAuthMethod", request.TokenEndpointAuthMethod, registrableAuthMethods)
	if uri := deref(request.JwksURI); uri != "" {
		if !spec.IsURL(uri) {
			issues.add("JwksURI", "must be a valid URL")
		}
		if !isHTTPSWithoutUserinfoOrFragment(uri) {
			issues.add("JwksURI", "jwks_uri must be https and must not contain userinfo or fragment")
		}
	}
	issues.oneOf("FapiProfile", request.FapiProfile, registrableFapiProfiles)
	for field, uri := range map[string]*string{
		"BackChannelLogoutURI":  request.BackChannelLogoutURI,
		"FrontChannelLogoutURI": request.FrontChannelLogoutURI,
	} {
		if value := deref(uri); value != "" && !spec.IsURL(value) {
			issues.add(field, "must be a valid URL")
		}
	}
	if request.TokenEndpointAuthMethod == "tls_client_auth" && deref(request.TlsClientAuthSubjectDN) == "" {
		issues.add("", "tls_client_auth requires tls_client_auth_subject_dn")
	}
	return issues.err()
}

func isHTTPSWithoutUserinfoOrFragment(value string) bool {
	parsed, err := url.Parse(value)
	if err != nil {
		return false
	}
	return parsed.Scheme == "https" && parsed.User == nil && parsed.Fragment == ""
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// validationIssues は「フィールド: 文言」を集め、辞書順に「; 」で結んだ error にする。
// フィールド名は呼び出し側が渡した綴りのまま使う。
type validationIssues []string

func (v *validationIssues) add(field, message string) {
	if field != "" {
		message = fmt.Sprintf("%s: %s", field, message)
	}
	*v = append(*v, message)
}

func (v *validationIssues) oneOf(field, value string, options []string) {
	if value != "" && !slices.Contains(options, value) {
		v.add(field, fmt.Sprintf("string must be one of %v", options))
	}
}

func (v validationIssues) err() error {
	if len(v) == 0 {
		return nil
	}
	sort.Strings(v)
	return errors.New(strings.Join(v, "; "))
}
