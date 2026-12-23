package testing_http

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	support "github.com/ambi/idmagic/backend/shared/http/support_http"
)

// ApiTokenClientID は、Identities が発行する API アクセストークンのクライアント ID である。
const ApiTokenClientID = "testing-http-api-token"

// AccessTokenClientID は、Identities が発行するポータルのアクセストークンのクライアント ID である。
const AccessTokenClientID = "testing-http-portal"

var errUnknownApiToken = errors.New("testing_http: unknown api token")

// Identities は、`support_http.Authenticator` が引く主体、ログインセッション、提示されたアクセス
// トークンと管理発行の API アクセストークンをメモリに持つテストダブルである。
//
// 主体とトークンの記録は IdManagement、OAuth2、ApiTokens が持つ。モジュールのテストは
// それらを組み立てずに、スコープ、ロール、テナントの判定を `support_http.Authenticator` の
// 本物の実装に通す。トークンの発行、署名、失効、テナントへの束縛はここでは再現しないので、
// それらに依る振る舞いは組み立て地点で確かめる。
type Identities struct {
	mu            sync.Mutex
	principals    map[string]support.Principal
	apiTokens     map[string]support.ApiTokenPrincipal
	accessTokens  map[string]support.AccessToken
	session       support.Authentication
	endedSessions []string
	audience      []string
}

// NewIdentities は、主体もトークンも持たない Identities を返す。
func NewIdentities() *Identities {
	return &Identities{
		principals:   map[string]support.Principal{},
		apiTokens:    map[string]support.ApiTokenPrincipal{},
		accessTokens: map[string]support.AccessToken{},
	}
}

// AddPrincipal は、有効な主体を置く。
func (i *Identities) AddPrincipal(id, tenantID string, roles ...string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.principals[id] = support.Principal{ID: id, TenantID: tenantID, Roles: slices.Clone(roles), Active: true}
}

// IssueApiToken は、subject の管理発行の API アクセストークンを置き、提示する文字列を返す。
func (i *Identities) IssueApiToken(subject string, scopes ...string) string {
	i.mu.Lock()
	defer i.mu.Unlock()
	tokenID := "api-token-" + strconv.Itoa(len(i.apiTokens)+1)
	i.apiTokens[tokenID] = support.ApiTokenPrincipal{
		TokenID: tokenID, UserID: subject, ClientID: ApiTokenClientID, Scopes: slices.Clone(scopes),
	}
	return tokenID
}

// IssueAccessToken は、subject に認可サーバーが発行したアクセストークン（管理発行ではないもの）を置き、
// 提示する文字列を返す。管理ポータルとアカウントポータルが提示する idmagic.admin や idmagic.account の
// トークンを表す。認証の時刻は置いた時刻とする。
func (i *Identities) IssueAccessToken(subject string, scopes ...string) string {
	i.mu.Lock()
	defer i.mu.Unlock()
	token := "access-token-" + strconv.Itoa(len(i.accessTokens)+1)
	i.accessTokens[token] = support.AccessToken{
		Subject: subject, ClientID: AccessTokenClientID, Scope: strings.Join(scopes, " "),
		AuthTime: time.Now().UTC().Unix(),
	}
	return token
}

// UseAudience は、置いたトークンが宛てる資源を audience にする。アカウント API は、account
// スコープを持つトークンの宛先に要求先レルムの発行者識別子を求めるので、アカウント API に提示する
// テストはそれを渡す。
func (i *Identities) UseAudience(audience ...string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.audience = slices.Clone(audience)
}

// UseSession は、Authorization ヘッダーのない要求を、どれもログインセッション authn で
// 認証されたものとして解決させる。nil なら、そうした要求は未認証になる。
func (i *Identities) UseSession(authn support.Authentication) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.session = authn
}

// EndedSessions は、Authenticator が終わらせたログインセッションの ID を返す。
func (i *Identities) EndedSessions() []string {
	i.mu.Lock()
	defer i.mu.Unlock()
	return slices.Clone(i.endedSessions)
}

// Authenticator は、この Identities を主体、ログインセッション、API アクセストークンの出所にした
// Authenticator を返す。制御面の認証の保証は持たないので、制御面の要求はすべて拒否される。
func (i *Identities) Authenticator() *support.Authenticator {
	return &support.Authenticator{Sessions: i, AccessTokens: i, ApiTokens: i, Principals: i}
}

// ResolveSession は support_http.SessionAuthenticator を満たす。
func (i *Identities) ResolveSession(context.Context, http.Header) (support.Authentication, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.session, nil
}

// EndSession は support_http.SessionAuthenticator を満たす。
func (i *Identities) EndSession(_ context.Context, sessionID string) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.endedSessions = append(i.endedSessions, sessionID)
	return nil
}

// FindPrincipal は support_http.PrincipalDirectory を満たす。
func (i *Identities) FindPrincipal(_ context.Context, subject string) (*support.Principal, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	principal, ok := i.principals[subject]
	if !ok {
		return nil, nil //nolint:nilnil // PrincipalDirectory は主体がいないことを nil で表す。
	}
	return &principal, nil
}

// EffectiveRoles は support_http.PrincipalDirectory を満たす。Group 由来のロールは持たない。
func (*Identities) EffectiveRoles(_ context.Context, principal support.Principal) []string {
	return slices.Clone(principal.Roles)
}

// IntrospectAccessToken は support_http.AccessTokenVerifier を満たす。置いたアクセストークンと
// API アクセストークンだけを有効とし、ほかは無効 (nil) とする。スコープは置いたとおりに、宛先は
// UseAudience の値を返す。
func (i *Identities) IntrospectAccessToken(_ context.Context, token string) (*support.AccessToken, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if access, ok := i.accessTokens[token]; ok {
		access.Audience = slices.Clone(i.audience)
		return &access, nil
	}
	record, ok := i.apiTokens[token]
	if !ok {
		return nil, nil //nolint:nilnil // AccessTokenVerifier は無効なトークンを nil で表す。
	}
	return &support.AccessToken{
		Subject: record.UserID, ClientID: record.ClientID, Managed: true,
		Scope: strings.Join(record.Scopes, " "), Audience: slices.Clone(i.audience),
	}, nil
}

// VerifyDPoPProof は support_http.AccessTokenVerifier を満たす。DPoP に束縛したトークンは
// 発行しないので、呼ばれたら拒否する。
func (*Identities) VerifyDPoPProof(context.Context, support.DPoPProof) (string, error) {
	return "", errors.New("testing_http: DPoP-bound tokens are not issued")
}

// AuthenticateApiToken は support_http.ApiTokenAuthenticator を満たす。
func (i *Identities) AuthenticateApiToken(_ context.Context, token string) (support.ApiTokenPrincipal, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	record, ok := i.apiTokens[token]
	if !ok {
		return support.ApiTokenPrincipal{}, errUnknownApiToken
	}
	record.Scopes = slices.Clone(record.Scopes)
	return record, nil
}
