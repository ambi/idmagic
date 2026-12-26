package server_http_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	stack "github.com/ambi/idmagic/backend/shared/http/testing_stack"
	ratelimitmemory "github.com/ambi/idmagic/backend/shared/ratelimit/db_memory"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

const (
	tierAgent       = "TIER1"
	tierRedirectURI = "https://tier-agent.example/cb"
	tierVerifier    = "tier-scope-verifier-0123456789-0123456789-0123456789"
)

// tierScopePath は、Agent に束縛したクライアントが利用者の代理で接続先のトークンを得る組み立てである。
// 利用者が主体で、要求したクライアントの Agent が行為者になる。
type tierScopePath struct {
	*resourceAccessFixture
	clientID string
	serverID string
	// stages は主体ごとに書いた段階で、置き換えのときに消す。
	stages map[string]string
}

func newTierScopePath(t *testing.T) *tierScopePath {
	t.Helper()
	access := &resourceAccessFixture{agentRevocationFixture: newAgentRevocationFixtureWith(t, []stack.Option{
		stack.WithBrowserFlow(), stack.WithAccessControl(), stack.WithRateLimiter(routeLimitsOpen{ratelimitmemory.NewRateLimiter(nil)}),
	})}
	access.cookie = access.s.AdminSessionCookie(t, "default")
	f := &tierScopePath{resourceAccessFixture: access, clientID: agentClientID(tierAgent), stages: map[string]string{}}
	f.seedAgent(t, tierAgent)
	client, err := f.s.Clients.FindByID(context.Background(), tenancydomain.DefaultTenantID, f.clientID)
	if err != nil || client == nil {
		t.Fatalf("agent client: %v %v", client, err)
	}
	client.GrantTypes = []spec.GrantType{spec.GrantAuthorizationCode, spec.GrantRefreshToken}
	client.ResponseTypes = []spec.ResponseType{spec.ResponseTypeCode}
	client.RedirectURIs = []string{tierRedirectURI}
	client.Scope = "openid offline_access"
	if err := f.s.Clients.Save(context.Background(), client); err != nil {
		t.Fatal(err)
	}
	f.bind(t, tierAgent, f.clientID)
	server, err := f.s.McpResourceServers.FindByResource(context.Background(), tenancydomain.DefaultTenantID, agentRevocationResource)
	if err != nil || server == nil {
		t.Fatalf("resource server: %v %v", server, err)
	}
	f.serverID = server.ID
	return f
}

// stage は主体の接続先の段階を relation に置き換える。空なら割当を外す。
func (f *tierScopePath) stage(t *testing.T, subjectType, subjectID, relation string) {
	t.Helper()
	tuple := func(relation string) map[string]any {
		return map[string]any{
			"resource_type": spec.ResourceTypeMcpOperation, "resource_id": f.serverID, "relation": relation,
			"subject_type": subjectType, "subject_id": subjectID,
		}
	}
	key := subjectType + ":" + subjectID
	if current := f.stages[key]; current != "" {
		f.writeAssignments(t, map[string]any{"deletes": []map[string]any{tuple(current)}})
	}
	if relation != "" {
		f.writeAssignments(t, map[string]any{"writes": []map[string]any{tuple(relation)}})
	}
	f.stages[key] = relation
}

// authorize は利用者のサインインと同意を通し、認可の応答の redirect のクエリを返す。
func (f *tierScopePath) authorize(t *testing.T, scope string) url.Values {
	t.Helper()
	challenge := sha256.Sum256([]byte(tierVerifier))
	query := url.Values{
		"client_id": {f.clientID}, "redirect_uri": {tierRedirectURI}, "response_type": {"code"},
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

func (f *tierScopePath) token(t *testing.T, values url.Values) (int, map[string]any) {
	t.Helper()
	return f.post(t, "token", f.clientID, values)
}

func tierScopesOf(body map[string]any) []string {
	scope, _ := body["scope"].(string)
	return slices.DeleteFunc(strings.Fields(scope), func(value string) bool { return !spec.IsMcpTierScope(value) })
}

//spec:covers REQ-OAUTH2-134: 認可コードの交換と resource の省略された更新は発行時の接続先の期限を使う。
func TestResourceTokenLifetimeFollowsCurrentRegistration(t *testing.T) {
	t.Parallel()
	f := newTierScopePath(t)
	f.stage(t, "user", stack.UserID, spec.RelationMcpUseAll)
	f.stage(t, "agent", tierAgent, spec.RelationMcpUseAll)
	setLifetime := func(seconds int32) {
		t.Helper()
		ctx := t.Context()
		server, err := f.s.McpResourceServers.FindByID(ctx, tenancydomain.DefaultTenantID, f.serverID)
		if err != nil || server == nil {
			t.Fatalf("server=%v err=%v", server, err)
		}
		server.AccessTokenTTLSeconds = seconds
		if err := f.s.McpResourceServers.Save(ctx, server); err != nil {
			t.Fatal(err)
		}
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
	code := f.authorize(t, "mcp.read offline_access").Get("code")
	status, issued := f.token(t, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {tierRedirectURI}, "code_verifier": {tierVerifier}})
	check(status, issued, 60)
	setLifetime(120)
	status, refreshed := f.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {issued["refresh_token"].(string)}})
	check(status, refreshed, 120)
}

// 利用者と Agent の割当の段階が違うとき、トークンの段階のスコープは両方が持つ段階に絞られる。
// 割当を縮めて更新すると段階のスコープが縮み、広げて更新すると元の付与の範囲まで戻り、
// どの段階も残らない更新は invalid_grant で拒否される。
//
//spec:covers REQ-OAUTH2-124, REQ-OAUTH2-125: 段階のスコープは利用者と Agent の割当の共通部分に絞られ、更新でその時点の割当に絞り直される
func TestTierScopesFollowTheAssignmentsOfUserAndAgent(t *testing.T) {
	t.Parallel()
	f := newTierScopePath(t)
	f.stage(t, "user", stack.UserID, spec.RelationMcpUseAll)
	f.stage(t, "agent", tierAgent, spec.RelationMcpUseReversible)

	got := f.authorize(t, "mcp.read mcp.write mcp.destructive offline_access")
	code := got.Get("code")
	if code == "" {
		t.Fatalf("authorization=%v", got)
	}
	status, issued := f.token(t, url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {tierRedirectURI},
		"code_verifier": {tierVerifier}, "resource": {agentRevocationResource},
	})
	if status != http.StatusOK {
		t.Fatalf("code exchange status=%d body=%v", status, issued)
	}
	if got := tierScopesOf(issued); !slices.Equal(got, []string{spec.ScopeMcpRead, spec.ScopeMcpWrite}) {
		t.Fatalf("issued tier scopes=%v, want the intersection mcp.read mcp.write", got)
	}
	if introspected := f.s.Introspect(t, "default", issued["access_token"].(string)); !strings.Contains(introspected["scope"].(string), "mcp.write") ||
		strings.Contains(introspected["scope"].(string), "mcp.destructive") {
		t.Fatalf("access token scope=%v", introspected["scope"])
	}
	refresh := issued["refresh_token"].(string)
	refreshOnce := func(t *testing.T) (int, map[string]any) {
		t.Helper()
		status, body := f.token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}})
		if next, _ := body["refresh_token"].(string); next != "" {
			refresh = next
		}
		return status, body
	}

	f.stage(t, "agent", tierAgent, spec.RelationMcpUseRead)
	if status, body := refreshOnce(t); status != http.StatusOK || !slices.Equal(tierScopesOf(body), []string{spec.ScopeMcpRead}) {
		t.Fatalf("refresh after shrinking status=%d body=%v", status, body)
	}

	f.stage(t, "agent", tierAgent, spec.RelationMcpUseAll)
	if status, body := refreshOnce(t); status != http.StatusOK ||
		!slices.Equal(tierScopesOf(body), []string{spec.ScopeMcpRead, spec.ScopeMcpWrite}) {
		t.Fatalf("refresh after widening status=%d body=%v; want the original grant, not mcp.destructive", status, body)
	}

	f.stage(t, "user", stack.UserID, "")
	held := refresh
	if status, body := refreshOnce(t); status != http.StatusBadRequest || body["error"] != "invalid_grant" {
		t.Fatalf("refresh without assignment status=%d body=%v", status, body)
	}
	// 拒否した更新はリフレッシュトークンを消費しない。割当を戻せば同じトークンで更新できる。
	f.stage(t, "user", stack.UserID, spec.RelationMcpUseRead)
	refresh = held
	if status, body := refreshOnce(t); status != http.StatusOK || !slices.Equal(tierScopesOf(body), []string{spec.ScopeMcpRead}) {
		t.Fatalf("refresh after restoring status=%d body=%v", status, body)
	}
}

// 割当の段階を超えるスコープだけの認可の要求は、認可コードを発行せずに invalid_scope を返す。
//
//spec:covers REQ-OAUTH2-124: 何も残らない認可の要求は invalid_scope
func TestTierScopesRejectAuthorizationBeyondAssignment(t *testing.T) {
	t.Parallel()
	f := newTierScopePath(t)
	f.stage(t, "agent", tierAgent, spec.RelationMcpUseAll)
	f.stage(t, "user", stack.UserID, spec.RelationMcpUseRead)
	got := f.authorize(t, "mcp.write mcp.destructive")
	if got.Get("error") != "invalid_scope" || got.Get("code") != "" || got.Get("state") != "opaque-state" {
		t.Fatalf("authorization=%v", got)
	}
}

// 割当を持つ Agent の client_credentials は、要求を省いても段階のスコープを Agent の段階まで得る。
//
//spec:covers REQ-OAUTH2-124: scope を省いた接続先宛ての要求は三つの段階を要求したものとして絞る
func TestTierScopesDefaultForAgentClientCredentials(t *testing.T) {
	t.Parallel()
	f := newResourceAccessFixture(t, "A1")
	server, err := f.s.McpResourceServers.FindByResource(context.Background(), tenancydomain.DefaultTenantID, agentRevocationResource)
	if err != nil || server == nil {
		t.Fatalf("resource server: %v %v", server, err)
	}
	f.writeAssignments(t, map[string]any{"writes": []map[string]any{{
		"resource_type": spec.ResourceTypeMcpOperation, "resource_id": server.ID, "relation": spec.RelationMcpUseReversible,
		"subject_type": "agent", "subject_id": "A1",
	}}})
	status, body := f.post(t, "token", agentClientID("A1"), url.Values{"grant_type": {"client_credentials"}, "resource": {agentRevocationResource}})
	if status != http.StatusOK || !slices.Equal(tierScopesOf(body), []string{spec.ScopeMcpRead, spec.ScopeMcpWrite}) {
		t.Fatalf("client_credentials status=%d body=%v", status, body)
	}
	status, body = f.post(t, "token", agentClientID("A1"), url.Values{"grant_type": {"client_credentials"}, "scope": {"mcp.destructive"}, "resource": {agentRevocationResource}})
	if status != http.StatusBadRequest || body["error"] != "invalid_scope" {
		t.Fatalf("beyond the assignment status=%d body=%v", status, body)
	}
}
