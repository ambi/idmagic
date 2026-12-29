package support_http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/kernel"
	"github.com/ambi/idmagic/idmagic/shared/spec"

	"github.com/labstack/echo/v5"
)

var (
	ErrAdminAuthenticationRequired = errors.New("admin authentication required")
	ErrAdminAccessDenied           = errors.New("admin access denied")
	// ErrClientTokenRequired は、クライアントのアクセストークンを求める操作に資格情報がないことを表す。
	ErrClientTokenRequired = errors.New("client access token required")
)

// ErrAdminAccessRefused は WriteAdminAccessError が拒否の応答を書き終えたことを表す。
// ErrResponseWritten を包むので、応答済みかどうかだけを見たい呼び出し元は
// errors.Is(err, ErrResponseWritten) で足りる。
var ErrAdminAccessRefused = fmt.Errorf("%w: admin access refused", ErrResponseWritten)

type InsufficientScopeError struct{ Required string }

func (e *InsufficientScopeError) Error() string { return "insufficient scope: " + e.Required }

type InvalidTokenError struct{}

func (*InvalidTokenError) Error() string { return "invalid access token" }

// Authenticator はリクエストの認証と、管理 API と account API の認可を判定する。
//
// HTTP の資格情報の解釈、スコープ、ロールの判定はここが持つ。セッション、アクセストークン、
// API トークン、利用者の語彙はそれぞれのモジュールが持つので、インターフェースとして受け取り、
// 組み立て地点が各モジュールのアダプターを結ぶ。nil のインターフェースは、その資格情報の
// 配線がないことを表す。
type Authenticator struct {
	Sessions     SessionAuthenticator
	AccessTokens AccessTokenVerifier
	ApiTokens    ApiTokenAuthenticator
	Principals   PrincipalDirectory
	// Privileged は、制御面の操作が求める認証の保証を判定する。nil のときは、利用者の認証で
	// 届いた制御面の要求をすべて拒否する (REQ-SYSTEM-033)。
	Privileged PrivilegedAuthentication
}

// ControlPlaneAssurance は、制御面の操作が求める認証の保証の段階である (REQ-SYSTEM-033)。
type ControlPlaneAssurance string

const (
	// ControlPlaneRead は、システムの経路の読み出しが求める段階である。MFA で成立した認証を求める。
	ControlPlaneRead ControlPlaneAssurance = "privileged_read"
	// ControlPlaneChange は、制御面の変更の操作が求める段階である。直近の MFA の認証を求める。
	ControlPlaneChange ControlPlaneAssurance = "privileged_change"
)

// PrivilegedAuthentication は、認証が制御面の段階の保証を満たすかを判定する。MFA とみなす方式と
// 有効期間は Authentication が持つので、Authentication が実装し、組み立て地点が結ぶ。
type PrivilegedAuthentication interface {
	SatisfiesControlPlane(authn Authentication, level ControlPlaneAssurance, now time.Time) bool
}

// ControlPlaneAssuranceError は、制御面の操作が求める認証の保証を満たさないことを表す。
type ControlPlaneAssuranceError struct{ Level ControlPlaneAssurance }

func (e *ControlPlaneAssuranceError) Error() string {
	return "control plane operation requires " + string(e.Level)
}

// Authentication は、リクエストを認証した結果である。具体的な値は認証した経路が決め、
// ここで読むのは主体、認証時刻、ログインセッション、認証の保留だけである。
type Authentication interface {
	Subject() string
	AuthenticatedAt() int64
	Session() string
	Pending() bool
}

// SessionAuthenticator は、ログインセッションの Cookie からリクエストを認証する。
type SessionAuthenticator interface {
	// ResolveSession は、有効なセッションがなければ nil を返す。
	ResolveSession(ctx context.Context, header http.Header) (Authentication, error)
	// EndSession は、主体が無効になったセッションを終わらせる。
	EndSession(ctx context.Context, sessionID string) error
}

// AccessToken は、イントロスペクションで有効と判定し、失効していないアクセストークンである。
type AccessToken struct {
	Subject  string
	ClientID string
	Scope    string
	Audience []string
	IssuedAt int64
	// AuthTime、AMR、ACR は、トークンの付与を得た利用者の認証である。AuthTime が 0 の
	// トークンは認証の時刻を示さない。発行時刻はリフレッシュでも新しくなるので、
	// 認証の時刻には AuthTime を使う (RFC 9068 §2.2.1)。
	AuthTime int64
	AMR      []string
	ACR      string
	// Managed は、管理コンソールが発行した API アクセストークンであることを表す。
	Managed bool
	// DPoPBound は、トークンが DPoP の鍵に束縛されていることを表す。DPoPJKT はその鍵の拇印。
	DPoPBound bool
	DPoPJKT   string
}

// DPoPProof は、保護されたリソースへのリクエストが提示した DPoP の証明である
// (RFC 9449 §7)。AccessToken は ath と照合する、クライアントが提示したトークンの文字列。
type DPoPProof struct {
	Header      string
	Method      string
	HTU         string
	AccessToken string
}

// AccessTokenVerifier は、Bearer と DPoP のアクセストークンを検証する。
type AccessTokenVerifier interface {
	// IntrospectAccessToken は、トークンが無効または失効していれば nil を返す。
	IntrospectAccessToken(ctx context.Context, token string) (*AccessToken, error)
	// VerifyDPoPProof は、証明を検証して鍵の拇印を返す。証明がなければエラーを返す。
	VerifyDPoPProof(ctx context.Context, proof DPoPProof) (jkt string, err error)
}

// ApiTokenPrincipal は、管理発行の API アクセストークンの有効な記録である。
type ApiTokenPrincipal struct {
	TokenID  string
	UserID   string
	ClientID string
	Scopes   []string
}

// ApiTokenAuthenticator は、管理発行の API アクセストークンを有効な記録と照合する。
type ApiTokenAuthenticator interface {
	AuthenticateApiToken(ctx context.Context, token string) (ApiTokenPrincipal, error)
}

// Principal は、認可の判定が読む呼び出し主体である。
type Principal struct {
	ID       string
	TenantID string
	Roles    []string
	Active   bool
}

// PrincipalDirectory は、主体を引き、所属から導かれるロールを合成する。
type PrincipalDirectory interface {
	// FindPrincipal は、主体がいなければ nil を返す。Roles は直接のロールである。
	FindPrincipal(ctx context.Context, subject string) (*Principal, error)
	// EffectiveRoles は、直接のロールに Group 由来のロールを合成して返す。
	EffectiveRoles(ctx context.Context, principal Principal) []string
}

// accessTokenAuthentication は、アクセストークンで認証した結果である。セッションを持たない。
type accessTokenAuthentication struct {
	subject  string
	authTime int64
	amr      []string
	acr      string
	// apiTokenID は管理発行の API アクセストークンの記録の ID である。ほかのトークンでは空である。
	apiTokenID     string
	apiTokenScopes []string
}

func (a accessTokenAuthentication) Subject() string        { return a.subject }
func (a accessTokenAuthentication) AuthenticatedAt() int64 { return a.authTime }

// AuthenticationMethods は、トークンが示す認証の方式と保証の水準を返す。
func (a accessTokenAuthentication) AuthenticationMethods() ([]string, string) {
	return slices.Clone(a.amr), a.acr
}
func (accessTokenAuthentication) Session() string { return "" }
func (accessTokenAuthentication) Pending() bool   { return false }

// SetBearerChallenge writes one RFC 6750 challenge and advertises the RFC 9728
// metadata endpoint derived from the tenant's canonical issuer and TypeSpec contract.
// An empty errorCode is for a request without credentials (RFC 6750 §3.1).
func SetBearerChallenge(c *echo.Context, errorCode, requiredScope string) {
	params := []string{}
	if errorCode != "" {
		params = append(params, "error="+strconv.Quote(errorCode))
	}
	if requiredScope != "" {
		params = append(params, "scope="+strconv.Quote(requiredScope))
	}
	if metadataURL := protectedResourceMetadataURL(c); metadataURL != "" {
		params = append(params, "resource_metadata="+strconv.Quote(metadataURL))
	}
	c.Response().Header().Set("WWW-Authenticate", strings.TrimSpace("Bearer "+strings.Join(params, ", ")))
}

// StepUpMaxAgeSeconds は、ステップアップ認証を求める操作が許す、直近の認証からの経過秒数である
// (REQ-AUTHENTICATION-039)。
const StepUpMaxAgeSeconds = 300

// WriteStepUpRequired は、ステップアップ認証を満たさない要求を、届いた資格情報に合わせて拒否する
// (REQ-AUTHENTICATION-039)。Authorization の資格情報を持つ要求には、RFC 9470 の 401 と
// `insufficient_user_authentication` を返し、クライアントに `max_age` を付けた再認可を求める。
// ログインセッションの Cookie の要求には、ステップアップ認証の API で再認証させる 403 を返す。
func WriteStepUpRequired(c *echo.Context) error {
	return WriteStepUpChallenge(c, StepUpChallenge{MaxAgeSeconds: StepUpMaxAgeSeconds})
}

// controlPlaneACR は、制御面の操作が再認可で求める認証の水準である。
const controlPlaneACR = "urn:idmagic:acr:mfa"

// StepUpChallenge は、再認証を求める応答が示す条件である。MaxAgeSeconds が 0 のときは新しさを求めず、
// ACRValues が空のときは水準を求めない。
type StepUpChallenge struct {
	ACRValues     string
	MaxAgeSeconds int
}

// WriteStepUpChallenge は、再認証を求めて要求を拒否する。Authorization の資格情報を持つ要求には、
// RFC 9470 の 401 と `insufficient_user_authentication` を、条件の `acr_values` と `max_age` とともに返す。
// ログインセッションの Cookie の要求には 403 の `step_up_required` を返す。
func WriteStepUpChallenge(c *echo.Context, required StepUpChallenge) error {
	if SetStepUpChallenge(c, required) {
		return WriteProblem(c, http.StatusUnauthorized, "insufficient_user_authentication", "A more recent authentication is required.")
	}
	return WriteProblem(c, http.StatusForbidden, "step_up_required", "This operation requires reauthentication.")
}

// SetStepUpChallenge は、Authorization の資格情報を持つ要求に RFC 9470 の `WWW-Authenticate` を付け、
// true を返す。ログインセッションの Cookie の要求には何も付けず、false を返す。
// 状態コードを選ぶ呼び出し側は、true なら 401、false なら 403 を書く。
func SetStepUpChallenge(c *echo.Context, required StepUpChallenge) bool {
	if token, _ := authorizationToken(c); token == "" {
		return false
	}
	challenge := `Bearer error="insufficient_user_authentication"`
	if required.ACRValues != "" {
		challenge += ", acr_values=" + strconv.Quote(required.ACRValues)
	}
	if required.MaxAgeSeconds > 0 {
		challenge += `, max_age="` + strconv.Itoa(required.MaxAgeSeconds) + `"`
	}
	if metadataURL := protectedResourceMetadataURL(c); metadataURL != "" {
		challenge += ", resource_metadata=" + strconv.Quote(metadataURL)
	}
	c.Response().Header().Set("WWW-Authenticate", challenge)
	return true
}

func protectedResourceMetadataURL(c *echo.Context) string {
	issuer := strings.TrimRight(RequestIssuer(c, ""), "/")
	operation, ok := spec.CurrentRuntimeContract().Operation("GetProtectedResourceMetadata")
	if issuer == "" || !ok {
		return ""
	}
	return issuer + operation.Path
}

// WriteAccessTokenError maps RFC 6750 bearer-token failures to their resource
// server response. It returns handled=false for non-token errors.
//
//status:follow
func WriteAccessTokenError(c *echo.Context, err error) (handled bool, result error) {
	if _, ok := errors.AsType[*InvalidTokenError](err); ok {
		SetBearerChallenge(c, "invalid_token", "")
		return true, WriteProblem(c, http.StatusUnauthorized, "invalid_token", "The access token is invalid.")
	}
	if scopeErr, ok := errors.AsType[*InsufficientScopeError](err); ok {
		SetBearerChallenge(c, "insufficient_scope", scopeErr.Required)
		return true, WriteProblem(c, http.StatusForbidden, "insufficient_scope", "The required scope is missing.")
	}
	return false, nil
}

// Authenticate はリクエストを認証し、有効な主体がリクエスト先テナントに属する場合だけ
// 結果を返す。失効/無効/テナント不一致の主体は未認証 (nil) として扱う (defense-in-depth)。
func (a *Authenticator) Authenticate(c *echo.Context) (Authentication, error) {
	authn, err := a.resolveAuthentication(c)
	if err != nil || authn == nil || a.Principals == nil {
		return authn, err
	}
	ctx := c.Request().Context()
	principal, err := a.Principals.FindPrincipal(ctx, authn.Subject())
	if err != nil {
		return nil, err
	}
	if principal == nil || !principal.Active {
		if a.Sessions != nil && authn.Session() != "" {
			_ = a.Sessions.EndSession(ctx, authn.Session())
		}
		return nil, nil
	}
	// cookie path 分離が破られた場合に備え、リクエスト先のテナントと主体の所属テナントが
	// 一致しない認証は未認証扱い (defense-in-depth)。
	if principal.TenantID != RequestTenantID(c) {
		return nil, nil
	}
	return authn, nil
}

// resolveAuthentication は認証の結果を解決する。OIDC RP 化した portal が提示する Bearer
// access token を優先し、無ければ first-party セッション cookie で解決する (dual-mode)。
// Bearer は緊急セッションログイン経路と併存する。
func (a *Authenticator) resolveAuthentication(c *echo.Context) (Authentication, error) {
	if token, scheme := authorizationToken(c); token != "" {
		return a.authenticateAccessToken(c, token, scheme)
	}
	if a.Sessions == nil {
		return nil, nil
	}
	return a.Sessions.ResolveSession(c.Request().Context(), c.Request().Header)
}

func (a *Authenticator) authenticateAccessToken(c *echo.Context, raw, scheme string) (Authentication, error) {
	if a.AccessTokens == nil {
		return nil, nil
	}
	ctx := c.Request().Context()
	// イントロスペクションと失効の判定 (REQ-OAUTH2-047) は OAuth2 が単独で所有し、
	// この経路と /introspect が同じ規則を共有する。
	token, err := a.AccessTokens.IntrospectAccessToken(ctx, raw)
	if err != nil {
		return nil, err
	}
	if token == nil || token.Subject == "" {
		return nil, &InvalidTokenError{}
	}
	// account スコープの資源はレルムの IdMagic API である (RFC9068-DEFAULT-AUDIENCE)。
	// 別の資源へ宛てたトークンを、同じスコープ名を持つだけで受けない。不一致はスコープ
	// 不足ではなくトークン自体の無効なので、RFC 6750 §3.1 の invalid_token で返す。
	if !accountScopedTokenNamesRealmAPI(c, token) {
		return nil, &InvalidTokenError{}
	}
	var apiToken *ApiTokenPrincipal
	if token.Managed {
		if a.ApiTokens == nil {
			return nil, &InvalidTokenError{}
		}
		principal, err := a.ApiTokens.AuthenticateApiToken(ctx, raw)
		if err != nil {
			return nil, &InvalidTokenError{}
		}
		if principal.UserID != token.Subject || principal.ClientID != token.ClientID {
			return nil, &InvalidTokenError{}
		}
		apiToken = &principal
	}
	// DPoP の検証は証明をリプレイ記録へ書き込むので、ここまでの判定で拒否するトークンの
	// 証明は記録しない。
	if err := a.verifySenderConstraint(c, token, raw, scheme); err != nil {
		return nil, err
	}
	// resource server のスコープ境界 : admin / account API は対応する
	// portal scope を要求する。account portal の token で admin API を叩く等の
	// cross-portal 利用を fail-closed で拒否する。緊急セッション経路は scope を
	// 持たないが、その経路はこの分岐を通らない (role 境界で守る)。
	//
	// API アクセストークンは portal scope を持たず、リソースと操作の粒度スコープだけを
	// 持つ。そこで管理 API では、契約が operation ごとに宣言した粒度スコープが portal
	// scope の代わりになる (REQ-APITOKENS-004)。account API が既に同じ形を採っている。
	fields := strings.Fields(token.Scope)
	if want := requiredPortalScope(c.Request().URL.Path); want != "" {
		switch {
		case want == "idmagic.account":
			required, allowed := requiredAccountScope(c.Request().Method, c.Request().URL.Path)
			if !allowed {
				return nil, &InsufficientScopeError{Required: spec.InteractiveSessionScope}
			}
			if !hasRequiredAccountScope(fields, required, c.Request().URL.Path) {
				return nil, &InsufficientScopeError{Required: required}
			}
		case apiToken != nil:
			if err := requireAdminApiTokenScope(c, spec.CurrentRuntimeContract(), apiToken.Scopes); err != nil {
				return nil, err
			}
		case !slices.Contains(fields, want):
			return nil, &InsufficientScopeError{Required: want}
		}
	}
	// access token 経由は session を持たないので Session は空。管理発行 token の
	// sensitive account scope は token possession 自体を継続的な step-up credential と
	// みなす (REQ-AUTHENTICATION-004)。通常の OAuth token はトークンが示す利用者の認証の
	// 時刻を使い、発行時刻を使わない。発行時刻はリフレッシュでも新しくなるからである
	// (REQ-AUTHENTICATION-039)。
	authTime := token.AuthTime
	if token.Managed {
		authTime = clock.Now().Unix()
	}
	result := accessTokenAuthentication{
		subject: token.Subject, authTime: authTime, amr: slices.Clone(token.AMR), acr: token.ACR,
	}
	if apiToken != nil {
		result.apiTokenID = apiToken.TokenID
		result.apiTokenScopes = apiToken.Scopes
	}
	return result, nil
}

// verifySenderConstraint は、DPoP に束縛されたトークンが、束縛された鍵の証明とともに届いたかを検証する。
func (a *Authenticator) verifySenderConstraint(c *echo.Context, token *AccessToken, raw, scheme string) error {
	if !token.DPoPBound {
		return nil
	}
	if scheme != "dpop" {
		return &InvalidTokenError{}
	}
	// ath is checked against the access token string the client presented,
	// not against any post-introspection representation of it.
	jkt, err := a.AccessTokens.VerifyDPoPProof(c.Request().Context(), DPoPProof{
		Header: c.Request().Header.Get("DPoP"), Method: c.Request().Method,
		HTU: RequestHTU(c, ""), AccessToken: raw,
	})
	if err != nil || jkt != token.DPoPJKT {
		return &InvalidTokenError{}
	}
	return nil
}

// AuthenticateClient は、クライアント自身を主体とするアクセストークンを検証し、accepted のどれかの
// スコープを求める。利用者か Agent を主体とするトークンと、管理コンソールが発行したトークンは受けない。
// 資格情報がなければ ErrClientTokenRequired を返す。Cookie は読まない。
func (a *Authenticator) AuthenticateClient(c *echo.Context, accepted ...string) (*AccessToken, error) {
	raw, scheme := authorizationToken(c)
	if raw == "" {
		return nil, ErrClientTokenRequired
	}
	if a == nil || a.AccessTokens == nil {
		return nil, &InvalidTokenError{}
	}
	token, err := a.AccessTokens.IntrospectAccessToken(c.Request().Context(), raw)
	if err != nil {
		return nil, err
	}
	issuer := RequestIssuer(c, "")
	if token == nil || token.Managed || token.ClientID == "" || token.Subject != token.ClientID ||
		issuer == "" || !slices.Contains(token.Audience, issuer) {
		return nil, &InvalidTokenError{}
	}
	if err := a.verifySenderConstraint(c, token, raw, scheme); err != nil {
		return nil, err
	}
	granted := strings.Fields(token.Scope)
	if !slices.ContainsFunc(accepted, func(scope string) bool { return slices.Contains(granted, scope) }) {
		return nil, &InsufficientScopeError{Required: accepted[0]}
	}
	return token, nil
}

// accountScopedTokenNamesRealmAPI は、account スコープを持つトークンの audience がリクエスト先
// レルムの IdMagic API (レルムの発行者識別子) を含むかを返す。account スコープを持たない
// トークンには課さない。リクエスト先レルムを解決できなければ、照合先が無いので満たさない。
func accountScopedTokenNamesRealmAPI(c *echo.Context, token *AccessToken) bool {
	if !slices.ContainsFunc(strings.Fields(token.Scope), spec.IsAccountScope) {
		return true
	}
	realmAPI := RequestIssuer(c, "")
	return realmAPI != "" && slices.Contains(token.Audience, realmAPI)
}

// requiredPortalScope は resource path が Bearer に要求する portal scope を返す。
// /api/auth/account は両 portal の共通 bootstrap だが account read 契約として分類し、
// authenticateAccessToken で idmagic.admin も明示的に許可する。
func requiredPortalScope(path string) string {
	switch {
	case strings.Contains(path, "/api/admin/v1/"):
		return "idmagic.admin"
	case strings.Contains(path, "/api/account/v1/") || strings.HasSuffix(path, "/api/auth/account") || strings.HasSuffix(path, "/api/auth/change-password"):
		return "idmagic.account"
	default:
		return ""
	}
}

func requiredAccountScope(method, path string) (string, bool) {
	if strings.HasSuffix(path, "/api/account/v1/api-tokens") || strings.Contains(path, "/api/account/v1/api-tokens/") {
		return spec.InteractiveSessionScope, true
	}
	switch {
	case strings.Contains(path, "/api/account/v1/step-up/"),
		strings.HasSuffix(path, "/api/account/v1/email/verify"),
		strings.HasSuffix(path, "/api/account/v1/email/verify-context"):
		return "", false
	case strings.Contains(path, "/api/account/v1/mfa/"):
		return "account:mfa:write", true
	case strings.Contains(path, "/api/account/v1/sessions/") && method != http.MethodGet:
		return "account:sessions:write", true
	case strings.Contains(path, "/api/account/v1/consents/") && method != http.MethodGet,
		strings.Contains(path, "/api/account/v1/agent-delegations/") && method != http.MethodGet:
		return "account:consents:write", true
	case strings.HasSuffix(path, "/api/auth/change-password"):
		return "account:password:write", true
	case method == http.MethodPatch || method == http.MethodPut || method == http.MethodPost || method == http.MethodDelete:
		return "account:write", true
	default:
		return "account:read", true
	}
}

func hasRequiredAccountScope(granted []string, required, path string) bool {
	if required == spec.InteractiveSessionScope {
		return slices.Contains(granted, "idmagic.account")
	}
	accepted := []string{"idmagic.account", required}
	// AccountContext は両 portal が共有する bootstrap endpoint なので、管理 portal の
	// scope もこの route に限って同等の read scope として扱う。
	if strings.HasSuffix(path, "/api/auth/account") {
		accepted = append(accepted, "idmagic.admin")
	}
	return slices.ContainsFunc(accepted, func(scope string) bool {
		return slices.Contains(granted, scope)
	})
}

// bearerToken は Authorization: Bearer <token> を抽出する。無ければ空文字を返す。
func authorizationToken(c *echo.Context) (string, string) {
	h := c.Request().Header.Get("Authorization")
	for _, scheme := range []string{"bearer", "dpop"} {
		prefix := scheme + " "
		if len(h) > len(prefix) && strings.EqualFold(h[:len(prefix)], prefix) {
			return strings.TrimSpace(h[len(prefix):]), scheme
		}
	}
	return "", ""
}

// RequireAdmin は認証済み + 有効ロールに admin を含む主体を要求する。
// グループ由来ロールを含めた有効ロールで判定し、主体は直接のロールのまま返す。
func (a *Authenticator) RequireAdmin(c *echo.Context) (*Principal, error) {
	principal, _, err := a.RequireAdminWithScopeCheck(c)
	return principal, err
}

// RequireAdminWithScopeCheck は RequireAdmin と同じ認可を行い、管理発行の API アクセストークンが追加のスコープを
// 持つかを確かめる関数も返す。求めるスコープが本文で決まる操作は、本文を読んだ後にその関数を呼ぶ。認証は DPoP の
// 証明を記録し、一つの要求で一度しか行えないためである。API アクセストークンでない要求では、関数は常に nil を返す。
func (a *Authenticator) RequireAdminWithScopeCheck(c *echo.Context) (*Principal, func(scope string) error, error) {
	authn, err := a.Authenticate(c)
	if err != nil {
		return nil, nil, err
	}
	principal, err := a.requireAdminPrincipal(c, authn)
	if err != nil {
		return nil, nil, err
	}
	token, ok := authn.(accessTokenAuthentication)
	return principal, func(scope string) error {
		if ok && token.apiTokenID != "" && !slices.Contains(token.apiTokenScopes, scope) {
			return &InsufficientScopeError{Required: scope}
		}
		return nil
	}, nil
}

// RequireAdminApiToken は、管理者の管理発行の API アクセストークンによる要求だけを受け付け、主体と
// トークンの ID を返す。認証は DPoP の証明を記録するので、一つの要求で一度だけ行う。
func (a *Authenticator) RequireAdminApiToken(c *echo.Context) (*Principal, string, error) {
	authn, err := a.Authenticate(c)
	if err != nil {
		return nil, "", err
	}
	principal, err := a.requireAdminPrincipal(c, authn)
	if err != nil {
		return nil, "", err
	}
	token, ok := authn.(accessTokenAuthentication)
	if !ok || token.apiTokenID == "" {
		return nil, "", ErrAdminAccessDenied
	}
	return principal, token.apiTokenID, nil
}

func (a *Authenticator) requireAdminPrincipal(c *echo.Context, authn Authentication) (*Principal, error) {
	if authn == nil || authn.Pending() {
		return nil, ErrAdminAuthenticationRequired
	}
	principal, err := a.Principals.FindPrincipal(c.Request().Context(), authn.Subject())
	if err != nil {
		return nil, err
	}
	if principal == nil || principal.TenantID != RequestTenantID(c) || !principal.Active ||
		!slices.Contains(a.EffectiveRoles(c.Request().Context(), *principal), "admin") {
		return nil, ErrAdminAccessDenied
	}
	return principal, nil
}

// IsControlPlaneActor は、解決済みの主体が制御面のテナント横断操作を行えるかを返す。
// 呼び出し元は Group 由来を合成した有効ロールを actor.Roles に入れてから渡す。
func IsControlPlaneActor(actor *Principal, requestTenantID string) bool {
	return actor != nil && actor.Active &&
		actor.TenantID == kernel.DefaultTenantID &&
		requestTenantID == kernel.DefaultTenantID &&
		slices.Contains(actor.Roles, "system_admin")
}

// RequireControlPlaneUser は、認証を完了した制御面主体を有効ロール付きで返す。
// 所属先と要求先の両方を制御面テナントに限定し、別テナントに保存された
// system_admin がロール名だけでテナント境界を越えないようにする。
func (a *Authenticator) RequireControlPlaneUser(c *echo.Context) (*Principal, error) {
	return a.requireControlPlane(c, ControlPlaneRead)
}

// RequireControlPlaneChange は、RequireControlPlaneUser の条件に加えて、制御面の変更の操作が
// 求める直近の MFA の認証を要求する (REQ-SYSTEM-033)。
func (a *Authenticator) RequireControlPlaneChange(c *echo.Context) (*Principal, error) {
	return a.requireControlPlane(c, ControlPlaneChange)
}

func (a *Authenticator) requireControlPlane(c *echo.Context, level ControlPlaneAssurance) (*Principal, error) {
	authn, err := a.Authenticate(c)
	if err != nil {
		return nil, err
	}
	if authn == nil || authn.Pending() {
		return nil, ErrAdminAuthenticationRequired
	}
	principal, err := a.Principals.FindPrincipal(c.Request().Context(), authn.Subject())
	if err != nil {
		return nil, err
	}
	if principal == nil {
		return nil, ErrAdminAccessDenied
	}
	actor := a.withEffectiveRoles(c.Request().Context(), principal)
	if !IsControlPlaneActor(actor, RequestTenantID(c)) {
		return nil, ErrAdminAccessDenied
	}
	// 管理発行の API アクセストークンは、到達の可否を操作のスコープの宣言が決める。
	if token, ok := authn.(accessTokenAuthentication); ok && token.apiTokenID != "" {
		return actor, nil
	}
	if a.Privileged == nil || !a.Privileged.SatisfiesControlPlane(authn, level, clock.Now()) {
		return nil, &ControlPlaneAssuranceError{Level: level}
	}
	return actor, nil
}

// WriteAdminAccessError は管理 API の認証・認可の失敗を応答へ写し、応答を書き終えた
// 合図として ErrAdminAccessRefused を返す。応答を書いた結果 (成功時は nil) を返しては
// ならない。この関数を包んで拒否を判定するヘルパーがあり、そこへ nil を返すと
// `if err != nil { return err }` が素通りし、403 を書いた後も操作が実行される。
// 写像できないエラーはそのまま返し、呼び出し元とエラーハンドラーに委ねる。
//
//status:follow
func (a *Authenticator) WriteAdminAccessError(c *echo.Context, err error) error {
	if handled, result := WriteAccessTokenError(c, err); handled {
		return refused(result)
	}
	if errors.Is(err, ErrAdminAuthenticationRequired) {
		return refused(WriteProblem(c, http.StatusUnauthorized, "authentication_required", "An authenticated session is required."))
	}
	if errors.Is(err, ErrAdminAccessDenied) {
		return refused(WriteProblem(c, http.StatusForbidden, "access_denied", "Administrator privileges are required."))
	}
	return err
}

// WriteControlPlaneAccessError は WriteAdminAccessError に加えて、制御面の操作が求める
// 認証の保証の不足をステップアップの要求へ写す (REQ-SYSTEM-033)。RequireControlPlaneUser と
// RequireControlPlaneChange の失敗だけをこの関数で書く。共有の WriteAdminAccessError に
// 含めると、制御面でない操作も step_up_required を書けることになり、契約と食い違う。
//
//status:follow
func (a *Authenticator) WriteControlPlaneAccessError(c *echo.Context, err error) error {
	if assurance, ok := errors.AsType[*ControlPlaneAssuranceError](err); ok {
		challenge := StepUpChallenge{ACRValues: controlPlaneACR}
		if assurance.Level == ControlPlaneChange {
			challenge.MaxAgeSeconds = StepUpMaxAgeSeconds
		}
		return refused(WriteStepUpChallenge(c, challenge))
	}
	return a.WriteAdminAccessError(c, err)
}

// refused は応答の書き込み結果を、呼び出し元が止まれる形へ変える。書き込み自体が
// 失敗していればその失敗を優先する。
func refused(writeErr error) error {
	if writeErr != nil {
		return writeErr
	}
	return ErrAdminAccessRefused
}

// ResolveAdminActor は認証済みかつ有効な主体を、グループ由来ロールを合成した
// 形で返す。ロール別の細かな認可判定 (key reader / settings admin など) を呼び出し側に
// 委ねる管理系ハンドラが、actor の解決だけを共有するために使う。
func (a *Authenticator) ResolveAdminActor(c *echo.Context) (*Principal, error) {
	authn, err := a.Authenticate(c)
	if err != nil {
		return nil, err
	}
	if authn == nil || authn.Pending() {
		return nil, ErrAdminAuthenticationRequired
	}
	principal, err := a.Principals.FindPrincipal(c.Request().Context(), authn.Subject())
	if err != nil {
		return nil, err
	}
	if principal == nil || !principal.Active {
		return nil, ErrAdminAccessDenied
	}
	return a.withEffectiveRoles(c.Request().Context(), principal), nil
}

// RequireAdministrator は admin または system_admin ロールを持つ認証済み主体を要求する。
// admin だけを要求する RequireAdmin と違い、テナントの管理者と system_admin の双方に開く
// 操作が使う。ロールはグループ由来を合成した有効ロールで判定し、合成済みの主体を返す。
func (a *Authenticator) RequireAdministrator(c *echo.Context) (*Principal, error) {
	authn, err := a.Authenticate(c)
	if err != nil {
		return nil, err
	}
	if authn == nil || authn.Pending() {
		return nil, ErrAdminAuthenticationRequired
	}
	principal, err := a.Principals.FindPrincipal(c.Request().Context(), authn.Subject())
	if err != nil {
		return nil, err
	}
	if principal == nil || !principal.Active {
		return nil, ErrAdminAccessDenied
	}
	actor := a.withEffectiveRoles(c.Request().Context(), principal)
	if !slices.Contains(actor.Roles, "admin") && !slices.Contains(actor.Roles, "system_admin") {
		return nil, ErrAdminAccessDenied
	}
	return actor, nil
}

// EffectiveRoles は主体の直接ロールにグループ由来ロールを合成して返す。
func (a *Authenticator) EffectiveRoles(ctx context.Context, principal Principal) []string {
	if a.Principals == nil {
		return principal.Roles
	}
	return a.Principals.EffectiveRoles(ctx, principal)
}

// withEffectiveRoles は Roles を有効ロールへ差し替えた主体の複製を返す。
func (a *Authenticator) withEffectiveRoles(ctx context.Context, principal *Principal) *Principal {
	clone := *principal
	clone.Roles = a.EffectiveRoles(ctx, *principal)
	return &clone
}
