package server_http_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"testing"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	rlports "github.com/ambi/idmagic/idmagic/shared/ratelimit/ports"
	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
	ratelimitpostgres "github.com/ambi/idmagic/idmagic/shared/ratelimit/db_postgres"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

const (
	assignedAgent       = "00000000-0000-4000-8000-000000000315"
	assignedRedirectURI = "https://scoped-agent.example/cb"
	assignedVerifier    = "assigned-scope-verifier-0123456789-0123456789-0123456789"
)

// assignedScopePath は、Agent に束縛したクライアントが利用者の代理で接続先のトークンを得る組み立てである。
// 利用者が主体で、要求したクライアントの Agent が行為者になる。
type assignedScopePath struct {
	*resourceAccessFixture
	clientID string
	serverID string
}

func newAssignedScopePath(t *testing.T) *assignedScopePath {
	t.Helper()
	access := &resourceAccessFixture{agentRevocationFixture: newAgentRevocationFixtureWith(t, []stack.Option{
		stack.WithBrowserFlow(), stack.WithAccessControl(), stack.WithRateLimiterOn(func(db postgres.DB) rlports.RateLimiter {
			return routeLimitsOpen{&ratelimitpostgres.RateLimiter{Pool: db}}
		}),
	})}
	access.cookie = access.s.AdminSessionCookie(t, "default")
	f := &assignedScopePath{resourceAccessFixture: access, clientID: agentClientID(assignedAgent)}
	f.seedAgent(t, assignedAgent)
	client, err := f.s.Clients.FindByID(context.Background(), tenancydomain.DefaultTenantID, f.clientID)
	if err != nil || client == nil {
		t.Fatalf("agent client: %v %v", client, err)
	}
	client.GrantTypes = []spec.GrantType{spec.GrantAuthorizationCode, spec.GrantRefreshToken}
	client.ResponseTypes = []spec.ResponseType{spec.ResponseTypeCode}
	client.RedirectURIs = []string{assignedRedirectURI}
	client.Scope = "openid offline_access"
	if err := testing_oauth2.PutClient(context.Background(), f.s.Clients, client); err != nil {
		t.Fatal(err)
	}
	f.bind(t, assignedAgent, f.clientID)
	server, err := f.s.McpResourceServers.FindByResource(context.Background(), tenancydomain.DefaultTenantID, agentRevocationResource)
	if err != nil || server == nil {
		t.Fatalf("resource server: %v %v", server, err)
	}
	f.serverID = server.ID
	return f
}

// authorize は利用者のサインインと同意を通し、認可の応答の redirect のクエリを返す。
func (f *assignedScopePath) authorize(t *testing.T, scope string) url.Values {
	t.Helper()
	challenge := sha256.Sum256([]byte(assignedVerifier))
	query := url.Values{
		"client_id": {f.clientID}, "redirect_uri": {assignedRedirectURI}, "response_type": {"code"},
		"scope": {scope}, "state": {"opaque-state"}, "resource": {agentRevocationResource},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "code_challenge_method": {"S256"},
	}
	browser := f.s.Browser(t, "default")
	_ = browser.Authorize(t, query).Body.Close()
	redirect, ok := browser.SignIn(t, "user", stack.UserPassword)["redirect_to"].(string)
	if !ok {
		redirect = browser.Consent(t, "allow")
	}
	parsed, err := url.Parse(redirect)
	if err != nil {
		t.Fatal(err)
	}
	return parsed.Query()
}

func (f *assignedScopePath) token(t *testing.T, values url.Values) (int, map[string]any) {
	t.Helper()
	return f.post(t, "token", f.clientID, values)
}

// issue は認可コードの交換までを通し、トークンの応答を返す。
func (f *assignedScopePath) issue(t *testing.T, scope string) (int, map[string]any) {
	t.Helper()
	got := f.authorize(t, scope)
	code := got.Get("code")
	if code == "" {
		t.Fatalf("authorization=%v", got)
	}
	return f.token(t, url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {assignedRedirectURI},
		"code_verifier": {assignedVerifier}, "resource": {agentRevocationResource},
	})
}

func (f *assignedScopePath) changeServer(t *testing.T, change func(*oauthdomain.McpResourceServer)) {
	t.Helper()
	server, err := f.s.McpResourceServers.FindByID(t.Context(), tenancydomain.DefaultTenantID, f.serverID)
	if err != nil || server == nil {
		t.Fatalf("server=%v err=%v", server, err)
	}
	change(server)
	if err := testing_oauth2.PutMcpResourceServer(t.Context(), f.s.McpResourceServers, server); err != nil {
		t.Fatal(err)
	}
}

//spec:covers REQ-OAUTH2-134: 認可コードの交換と resource の省略された更新は発行時の接続先の期限を使う。
func TestResourceTokenLifetimeFollowsCurrentRegistration(t *testing.T) {
	t.Parallel()
	f := newAssignedScopePath(t)
	f.assignEverything(t, f.serverID, "user", stack.UserID)
	f.assignEverything(t, f.serverID, "agent", assignedAgent)
	setLifetime := func(seconds int32) {
		t.Helper()
		f.changeServer(t, func(server *oauthdomain.McpResourceServer) { server.AccessTokenTTLSeconds = seconds })
	}
	check := func(status int, body map[string]any, want float64) {
		t.Helper()
		if status != http.StatusOK {
			t.Fatalf("status=%d body=%v", status, body)
		}
		_, claims := jwtParts(t, body["access_token"].(string))
		if claims["exp"].(float64)-claims["iat"].(float64) != want || body["expires_in"] != want {
			t.Fatalf("exp-iat=%v expires_in=%v want=%v", claims["exp"].(float64)-claims["iat"].(float64), body["expires_in"], want)
		}
	}
	setLifetime(60)
	status, issued := f.issue(t, "tools:read offline_access")
	check(status, issued, 60)
	setLifetime(120)
	status, refreshed := f.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {issued["refresh_token"].(string)}})
	check(status, refreshed, 120)
}

// 管理者がユーザーに許可した範囲と Agent に許可した範囲のどちらが狭くても、代理のトークンには両方に含まれる
// スコープだけが載る。割当を狭めた後の更新では外したスコープが消え、広げた後は元の付与の範囲まで戻る。
//
//spec:covers REQ-OAUTH2-124, REQ-OAUTH2-125: スコープは利用者と Agent の割当の共通部分に絞られ、更新でその時点の割当に絞り直される
func TestIssuedScopesFollowTheAssignmentsOfUserAndAgent(t *testing.T) {
	t.Parallel()
	const both = "tools:read tools:write offline_access"
	for _, tc := range []struct{ narrow, narrowID, wide, wideID string }{
		{"user", stack.UserID, "agent", assignedAgent},
		{"agent", assignedAgent, "user", stack.UserID},
	} {
		t.Run(tc.narrow+" の割当が狭い", func(t *testing.T) {
			t.Parallel()
			f := newAssignedScopePath(t)
			f.assignScopes(t, f.serverID, tc.narrow, tc.narrowID, "tools:read")
			f.assignEverything(t, f.serverID, tc.wide, tc.wideID)
			status, issued := f.issue(t, both)
			if status != http.StatusOK || issued["scope"] != "tools:read offline_access" {
				t.Fatalf("status=%d issued=%v, want only tools:read", status, issued)
			}
			if introspected := f.s.Introspect(t, "default", issued["access_token"].(string)); introspected["scope"] != "tools:read offline_access" {
				t.Fatalf("access token scope=%v", introspected["scope"])
			}
		})
	}

	t.Run("更新は現在の割当に従う", func(t *testing.T) {
		t.Parallel()
		f := newAssignedScopePath(t)
		f.assignEverything(t, f.serverID, "user", stack.UserID)
		f.assignEverything(t, f.serverID, "agent", assignedAgent)
		status, issued := f.issue(t, both)
		if status != http.StatusOK || issued["scope"] != both {
			t.Fatalf("status=%d issued=%v", status, issued)
		}
		refresh := issued["refresh_token"].(string)
		refreshed := func(want string) {
			t.Helper()
			status, body := f.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}})
			if status != http.StatusOK || body["scope"] != want {
				t.Fatalf("status=%d body=%v, want scope %q", status, body, want)
			}
			refresh = body["refresh_token"].(string)
		}
		f.assignScopes(t, f.serverID, "agent", assignedAgent, "tools:read")
		refreshed("tools:read offline_access")
		f.assignEverything(t, f.serverID, "agent", assignedAgent)
		refreshed(both)

		// 登録から消えたスコープは発行しない。残るスコープがなければ「すべて」とみなさず拒否する。
		f.assignScopes(t, f.serverID, "user", stack.UserID, "tools:write")
		f.changeServer(t, func(server *oauthdomain.McpResourceServer) { server.Scopes = []string{"tools:read"} })
		refused := func() {
			t.Helper()
			if status, body := f.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}}); status != http.StatusBadRequest || body["error"] != "invalid_grant" {
				t.Fatalf("status=%d body=%v, want invalid_grant", status, body)
			}
		}
		refused()
		f.unassign(t, f.serverID, "user", stack.UserID)
		refused()
		// 拒否した更新はリフレッシュトークンを消費しない。割当を戻せば同じトークンで更新できる。
		f.assignScopes(t, f.serverID, "user", stack.UserID, "tools:read")
		refreshed("tools:read offline_access")
	})
}

//spec:covers REQ-OAUTH2-124: スコープを登録していない接続先でも、割当のある利用者はトークンを得られ、割当のない利用者は得られない
func TestServerWithoutScopesIsUsableOnlyByAssignedUsers(t *testing.T) {
	t.Parallel()
	f := newAssignedScopePath(t)
	f.changeServer(t, func(server *oauthdomain.McpResourceServer) { server.Scopes = nil })
	f.assignEverything(t, f.serverID, "agent", assignedAgent)
	if got := f.authorize(t, "offline_access"); got.Get("error") != "access_denied" || got.Get("code") != "" {
		t.Fatalf("割当のない利用者の認可=%v", got)
	}
	f.assignEverything(t, f.serverID, "user", stack.UserID)
	status, issued := f.issue(t, "offline_access")
	if status != http.StatusOK || issued["access_token"] == nil || issued["scope"] != "offline_access" {
		t.Fatalf("割当のある利用者: status=%d body=%v", status, issued)
	}
	f.unassign(t, f.serverID, "user", stack.UserID)
	status, refused := f.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {issued["refresh_token"].(string)}})
	if status != http.StatusBadRequest || refused["error"] != "invalid_grant" {
		t.Fatalf("割当を外した後の更新: status=%d body=%v", status, refused)
	}
}

// 割当を超えるスコープだけの認可の要求は、認可コードを発行せずに invalid_scope を返す。
//
//spec:covers REQ-OAUTH2-124: 何も残らない認可の要求は invalid_scope
func TestAuthorizationBeyondTheAssignmentIsRejected(t *testing.T) {
	t.Parallel()
	f := newAssignedScopePath(t)
	f.assignEverything(t, f.serverID, "agent", assignedAgent)
	f.assignScopes(t, f.serverID, "user", stack.UserID, "tools:read")
	got := f.authorize(t, "tools:write")
	if got.Get("error") != "invalid_scope" || got.Get("code") != "" || got.Get("state") != "opaque-state" {
		t.Fatalf("authorization=%v", got)
	}
}

// 割当を持つ Agent の client_credentials は、要求を省くと割り当てられたスコープを得る。
//
//spec:covers REQ-OAUTH2-124: scope を省いた接続先宛ての要求は、登録したすべてのスコープを要求したものとして絞る
func TestOmittedScopeDefaultsToTheAssignedScopesOfTheAgent(t *testing.T) {
	t.Parallel()
	f := newResourceAccessFixture(t, fixtureAgentA1)
	server, err := f.s.McpResourceServers.FindByResource(t.Context(), tenancydomain.DefaultTenantID, agentRevocationResource)
	if err != nil || server == nil {
		t.Fatalf("resource server: %v %v", server, err)
	}
	f.assignScopes(t, server.ID, "agent", fixtureAgentA1, "tools:write")
	status, body := f.post(t, "token", agentClientID(fixtureAgentA1), url.Values{"grant_type": {"client_credentials"}, "resource": {agentRevocationResource}})
	if status != http.StatusOK || body["scope"] != "tools:write" {
		t.Fatalf("client_credentials status=%d body=%v", status, body)
	}
	status, body = f.post(t, "token", agentClientID(fixtureAgentA1), url.Values{"grant_type": {"client_credentials"}, "scope": {"tools:read"}, "resource": {agentRevocationResource}})
	if status != http.StatusBadRequest || body["error"] != "invalid_scope" {
		t.Fatalf("beyond the assignment status=%d body=%v", status, body)
	}
}

// スコープを登録していない接続先に scope を省いて認可を求めると、要求したスコープは一つもない。範囲を絞る
// スコープがなくても、割当と同意があればトークンを得られる。
//
//spec:covers REQ-OAUTH2-124: スコープを登録していない接続先へ scope を省いた認可の要求は、同意を経てトークンを発行する
func TestOmittedScopeForAServerWithoutScopesReachesTheToken(t *testing.T) {
	t.Parallel()
	f := newAssignedScopePath(t)
	client, err := f.s.Clients.FindByID(t.Context(), tenancydomain.DefaultTenantID, f.clientID)
	if err != nil || client == nil {
		t.Fatalf("client=%v err=%v", client, err)
	}
	client.GrantTypes, client.Scope = []spec.GrantType{spec.GrantAuthorizationCode}, "openid"
	if err := testing_oauth2.PutClient(t.Context(), f.s.Clients, client); err != nil {
		t.Fatal(err)
	}
	f.changeServer(t, func(server *oauthdomain.McpResourceServer) { server.Scopes = nil })
	f.assignEverything(t, f.serverID, "agent", assignedAgent)
	f.assignEverything(t, f.serverID, "user", stack.UserID)
	if status, issued := f.issue(t, ""); status != http.StatusOK || issued["access_token"] == nil {
		t.Fatalf("status=%d body=%v", status, issued)
	}
}
