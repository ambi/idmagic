package handlers_http_test

// Agent への代行の付与を、本番と同じ組み立ての HTTP の入口から確かめる。交換の判定
// (REQ-OAUTH2-060) とイントロスペクションの判定 (REQ-OAUTH2-061) を別々に直接呼ぶと、
// 入口へ付与の保管先を渡し忘れる故障を見逃す。

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/authentication"
	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/oauth2/internal/client/testing_client"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/oauth2/testing_clientauth"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/labstack/echo/v5"
)

const (
	delegationIssuer   = "http://idp.test"
	delegationClientID = "agent-app"
	delegationResource = "https://api.example/orders"
	delegationBase     = "/realms/default"
)

var delegationAgentID = pgstore.ID("agent-1")

type delegationFixture struct {
	e          *echo.Echo
	consents   oauthports.ConsentRepository
	quotas     tenantports.QuotaRepository
	signer     *oauth2.JWTSigner
	credential *testing_clientauth.PrivateKeyJWT
	events     *[]spec.DomainEvent
}

func delegationRoles(id string) []string {
	if id == pgstore.ID("admin") {
		return []string{"admin"}
	}
	return nil
}

func newDelegationFixture(t *testing.T) *delegationFixture {
	t.Helper()
	ctx := testing_tenant.Default(context.Background())
	now := clock.Now()
	deps := newServerDeps(t, delegationIssuer)
	events := deps.captureEvents()
	deps.Tenancy = tenancy.Module{QuotaRepo: tenancy.NewQuotaRepository(pgstore.DB(t))}
	// 代行のトークンの使用は MCP サーバーの割当も確かめる (REQ-OAUTH2-116)。ここでは割当を持つ状態にする。
	deps.RelationChecker = permittedRelations{}
	deps.AuthnResolver = authentication.DemoHeaderResolver{}
	for _, id := range []string{pgstore.ID("owner-1"), pgstore.ID("alice"), pgstore.ID("bob"), pgstore.ID("admin")} {
		seedUsers(t, deps.UserRepo, activeUser(id, id, func(u *userdomain.User) { u.Roles = delegationRoles(id) }))
	}
	agents := deps.IdManagement.AgentRepo
	for _, agent := range []*agentdomain.Agent{
		{ID: delegationAgentID, Name: "Order bot", Status: idmdomain.AgentStatusActive},
		{ID: pgstore.ID("agent-stopped"), Name: "Stopped bot", Status: idmdomain.AgentStatusDisabled},
	} {
		agent.TenantID = tenancydomain.DefaultTenantID
		agent.Kind = idmdomain.AgentKindAutonomous
		agent.OwnerUserID = pgstore.ID("owner-1")
		agent.CreatedAt, agent.UpdatedAt = now, now
		if err := testing_put.Agent(ctx, agents, agent); err != nil {
			t.Fatal(err)
		}
	}
	credential := testing_clientauth.NewPrivateKeyJWT(t, delegationClientID)
	seedClients(t, deps.OAuth2.ClientRepo, testing_client.PrivateKeyJWT(
		delegationClientID, credential.JWKS(), testing_client.Grants(spec.GrantTokenExchange), testing_client.Scope("read write"),
	))
	if _, err := agents.AddBinding(ctx, &agentdomain.AgentCredentialBinding{
		AgentID: delegationAgentID, ClientID: delegationClientID, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	seedMcpServers(t, deps.OAuth2.McpResourceServerRepo, activeMcpServer("rs-orders", delegationResource, "read", "write"))
	return &delegationFixture{
		e: newOAuth2Echo(deps), consents: deps.OAuth2.ConsentRepo, quotas: deps.Tenancy.QuotaRepo,
		signer: deps.signer(t), credential: credential, events: events,
	}
}

// subjectToken は sub が利用者の、Agent の関わらないトークンを発行する。
func (f *delegationFixture) subjectToken(t *testing.T, sub, scope string) string {
	t.Helper()
	ctx := tenantports.WithTenant(context.Background(),
		&tenancydomain.Tenant{ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm},
		delegationIssuer+delegationBase, delegationBase)
	token, _, err := f.signer.SignAccessToken(ctx, oauthports.AccessTokenInput{
		Client: &oauthdomain.OAuth2Client{ClientID: "portal"}, Sub: sub,
		Scopes: strings.Fields(scope), AuthTime: clock.Now().Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func (f *delegationFixture) postClientForm(t *testing.T, path string, form url.Values) (int, map[string]any) {
	t.Helper()
	form = f.credential.AuthenticateForm(t, form, delegationIssuer+delegationBase+"/token")
	request := httptest.NewRequest(http.MethodPost, delegationBase+path, strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()
	f.e.ServeHTTP(response, request)
	var body map[string]any
	_ = json.Unmarshal(response.Body.Bytes(), &body)
	return response.Code, body
}

func (f *delegationFixture) exchange(t *testing.T, subjectToken, scope string) (int, map[string]any) {
	t.Helper()
	return f.postClientForm(t, "/token", url.Values{
		"grant_type":    {string(spec.GrantTokenExchange)},
		"subject_token": {subjectToken},
		"resource":      {delegationResource},
		"scope":         {scope},
	})
}

func (f *delegationFixture) introspectActive(t *testing.T, token string) bool {
	t.Helper()
	code, body := f.postClientForm(t, "/introspect", url.Values{"token": {token}, "token_type_hint": {"access_token"}})
	if code != http.StatusOK {
		t.Fatalf("introspect status=%d body=%v", code, body)
	}
	active, _ := body["active"].(bool)
	return active
}

// session は sub のブラウザーセッションとして要求する。
func (f *delegationFixture) session(t *testing.T, method, path, sub, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, delegationBase+path, strings.NewReader(body))
	request.Header.Set("X-Demo-Sub", sub)
	request.Header.Set("Origin", delegationIssuer)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Csrf-Token", "csrf-value")
	request.AddCookie(&http.Cookie{Name: "idmagic_csrf", Value: "csrf-value"})
	response := httptest.NewRecorder()
	f.e.ServeHTTP(response, request)
	return response
}

func (f *delegationFixture) grant(t *testing.T, sub, scopes string) {
	t.Helper()
	response := f.session(t, http.MethodPost, "/api/account/v1/agent-delegations", sub,
		`{"agent_id":"`+delegationAgentID+`","scopes":["`+strings.Join(strings.Fields(scopes), `","`)+`"]}`)
	if response.Code != http.StatusCreated {
		t.Fatalf("grant status=%d body=%s", response.Code, response.Body.String())
	}
}

func (f *delegationFixture) consentUsage(t *testing.T) int {
	t.Helper()
	usage, err := f.quotas.GetUsage(context.Background(), tenancydomain.DefaultTenantID)
	if err != nil {
		t.Fatal(err)
	}
	return usage.Consents
}

//spec:covers REQ-OAUTH2-060: 付与のない Agent の交換と付与を超えるスコープの交換は invalid_grant で拒否し、付与の範囲の交換だけが発行されて last_used_at を残す
func TestExchangeRequiresTheUsersDelegationGrant(t *testing.T) {
	f := newDelegationFixture(t)
	subject := f.subjectToken(t, pgstore.ID("alice"), "read write")

	if code, body := f.exchange(t, subject, "read"); code != http.StatusBadRequest || body["error"] != "invalid_grant" {
		t.Fatalf("exchange without a grant status=%d body=%v", code, body)
	}

	f.grant(t, pgstore.ID("alice"), "read")
	if code, body := f.exchange(t, subject, "read write"); code != http.StatusBadRequest || body["error"] != "invalid_grant" {
		t.Fatalf("exchange beyond the grant status=%d body=%v", code, body)
	}
	code, body := f.exchange(t, subject, "read")
	if code != http.StatusOK || body["access_token"] == "" {
		t.Fatalf("exchange within the grant status=%d body=%v", code, body)
	}
	stored, err := f.consents.FindAgentDelegation(context.Background(), tenancydomain.DefaultTenantID, pgstore.ID("alice"), delegationAgentID)
	if err != nil || stored == nil || stored.LastUsedAt == nil {
		t.Fatalf("grant after use=%+v err=%v", stored, err)
	}
}

//spec:covers REQ-OAUTH2-060: 期限切れの付与では交換を拒否する
func TestExchangeRejectsAnExpiredDelegationGrant(t *testing.T) {
	f := newDelegationFixture(t)
	now := clock.Now()
	if err := testing_oauth2.PutAgentDelegation(context.Background(), f.consents, tenancydomain.DefaultTenantID, &oauthdomain.Consent{
		UserID: pgstore.ID("alice"), AgentID: delegationAgentID, Scopes: []string{"read"},
		State: oauthdomain.ConsentGranted, GrantedAt: now.Add(-2 * time.Hour), ExpiresAt: now.Add(-time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	if code, body := f.exchange(t, f.subjectToken(t, pgstore.ID("alice"), "read"), "read"); code != http.StatusBadRequest || body["error"] != "invalid_grant" {
		t.Fatalf("exchange with an expired grant status=%d body=%v", code, body)
	}
}

//spec:covers REQ-OAUTH2-061: 撤回した本人の代行トークンだけが即座に active=false になり、同じ Agent の他の利用者のトークンは active=true のままで、エポックを進める RevocationEpochAdvanced も出ない
func TestRevocationStopsOnlyThatUsersDelegation(t *testing.T) {
	f := newDelegationFixture(t)
	f.grant(t, pgstore.ID("alice"), "read")
	f.grant(t, pgstore.ID("bob"), "read")
	tokens := map[string]string{}
	for _, sub := range []string{pgstore.ID("alice"), pgstore.ID("bob")} {
		code, body := f.exchange(t, f.subjectToken(t, sub, "read"), "read")
		if code != http.StatusOK {
			t.Fatalf("%s exchange status=%d body=%v", sub, code, body)
		}
		tokens[sub], _ = body["access_token"].(string)
		if !f.introspectActive(t, tokens[sub]) {
			t.Fatalf("%s token is inactive before the revocation", sub)
		}
	}

	revoked := f.session(t, http.MethodPost, "/api/account/v1/agent-delegations/"+delegationAgentID+"/revoke", pgstore.ID("alice"), "")
	if revoked.Code != http.StatusNoContent {
		t.Fatalf("revoke status=%d body=%s", revoked.Code, revoked.Body.String())
	}

	if f.introspectActive(t, tokens[pgstore.ID("alice")]) {
		t.Fatal("the revoked user's token stayed active")
	}
	if !f.introspectActive(t, tokens[pgstore.ID("bob")]) {
		t.Fatal("another user's token stopped with the revocation")
	}
	for _, event := range *f.events {
		if event.EventType() == "RevocationEpochAdvanced" {
			t.Fatal("the revocation advanced the agent-wide epoch")
		}
	}
}

//spec:covers REQ-OAUTH2-061: 再付与は granted_at より前に発行したトークンを復活させない
func TestRegrantDoesNotReviveEarlierTokens(t *testing.T) {
	f := newDelegationFixture(t)
	f.grant(t, pgstore.ID("alice"), "read")
	code, body := f.exchange(t, f.subjectToken(t, pgstore.ID("alice"), "read"), "read")
	if code != http.StatusOK {
		t.Fatalf("exchange status=%d body=%v", code, body)
	}
	token, _ := body["access_token"].(string)

	// 撤回と再付与を、発行より後の秒に起きたことにする。
	now := clock.Now()
	if err := testing_oauth2.PutAgentDelegation(context.Background(), f.consents, tenancydomain.DefaultTenantID, &oauthdomain.Consent{
		UserID: pgstore.ID("alice"), AgentID: delegationAgentID, Scopes: []string{"read"},
		State: oauthdomain.ConsentGranted, GrantedAt: now.Add(2 * time.Second), ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	if f.introspectActive(t, token) {
		t.Fatal("a token issued before the re-grant was revived")
	}
}

//spec:covers REQ-OAUTH2-057: Bearer のトークンでの付与は 403 で拒否し、付与の行を作らない
func TestGrantRejectsBearerTokens(t *testing.T) {
	f := newDelegationFixture(t)
	request := httptest.NewRequest(http.MethodPost, delegationBase+"/api/account/v1/agent-delegations",
		strings.NewReader(`{"agent_id":"`+delegationAgentID+`","scopes":["read"]}`))
	request.Header.Set("Authorization", "Bearer "+f.subjectToken(t, pgstore.ID("alice"), "account:write"))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	f.e.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "access_denied") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	stored, err := f.consents.FindAgentDelegation(context.Background(), tenancydomain.DefaultTenantID, pgstore.ID("alice"), delegationAgentID)
	if err != nil || stored != nil {
		t.Fatalf("grant=%+v err=%v", stored, err)
	}
}

//spec:covers REQ-OAUTH2-057: 付与できる Agent は Active だけで、不正な入力と存在しないか止まった Agent への付与は拒否して使用量を変えない
//verify:operation ListDelegableAgents: Active な Agent だけの一覧
//verify:operation GrantMyAgentDelegation: 201 の付与と 400、404 の拒否
func TestGrantValidatesTheAgentAndTheInput(t *testing.T) {
	f := newDelegationFixture(t)
	listed := f.session(t, http.MethodGet, "/api/account/v1/delegable-agents", pgstore.ID("alice"), "")
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), `"Order bot"`) ||
		!strings.Contains(listed.Body.String(), `"`+pgstore.ID("owner-1")+`"`) || strings.Contains(listed.Body.String(), "Stopped bot") {
		t.Fatalf("delegable status=%d body=%s", listed.Code, listed.Body.String())
	}
	tooFar := clock.Now().Add(366 * 24 * time.Hour).Format(time.RFC3339)
	past := clock.Now().Add(-time.Hour).Format(time.RFC3339)
	for name, want := range map[string]struct {
		body   string
		status int
		code   string
	}{
		"no scopes":   {`{"agent_id":"` + delegationAgentID + `","scopes":[" "]}`, http.StatusBadRequest, "invalid_request"},
		"past expiry": {`{"agent_id":"` + delegationAgentID + `","scopes":["read"],"expires_at":"` + past + `"}`, http.StatusBadRequest, "invalid_request"},
		"too far":     {`{"agent_id":"` + delegationAgentID + `","scopes":["read"],"expires_at":"` + tooFar + `"}`, http.StatusBadRequest, "invalid_request"},
		"unknown":     {`{"agent_id":"ghost","scopes":["read"]}`, http.StatusNotFound, "agent_not_found"},
		"stopped":     {`{"agent_id":"` + pgstore.ID("agent-stopped") + `","scopes":["read"]}`, http.StatusNotFound, "agent_not_found"},
	} {
		response := f.session(t, http.MethodPost, "/api/account/v1/agent-delegations", pgstore.ID("alice"), want.body)
		if response.Code != want.status || !strings.Contains(response.Body.String(), want.code) {
			t.Errorf("%s: status=%d body=%s", name, response.Code, response.Body.String())
		}
	}
	if got := f.consentUsage(t); got != 0 {
		t.Fatalf("usage after the refusals=%d", got)
	}
}

//spec:covers REQ-OAUTH2-057,REQ-OAUTH2-058: 付与は consents の枠を消費し、置き換えでは足さず、撤回で 1 減り、再度の撤回では変わらず、再付与で足す
//verify:operation ListMyAgentDelegations: Granted の付与の一覧
//verify:operation RevokeMyAgentDelegation: 204 の撤回と 404 の拒否
func TestDelegationSharesTheConsentQuotaAndLifecycle(t *testing.T) {
	f := newDelegationFixture(t)
	revokePath := "/api/account/v1/agent-delegations/" + delegationAgentID + "/revoke"
	if response := f.session(t, http.MethodPost, revokePath, pgstore.ID("alice"), ""); response.Code != http.StatusNotFound ||
		!strings.Contains(response.Body.String(), "consent_not_found") {
		t.Fatalf("revoke without a grant status=%d body=%s", response.Code, response.Body.String())
	}

	f.grant(t, pgstore.ID("alice"), "read")
	f.grant(t, pgstore.ID("alice"), "read write")
	if got := f.consentUsage(t); got != 1 {
		t.Fatalf("usage after grant and replacement=%d, want 1", got)
	}
	listed := f.session(t, http.MethodGet, "/api/account/v1/agent-delegations", pgstore.ID("alice"), "")
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), `"agent_name":"Order bot"`) ||
		!strings.Contains(listed.Body.String(), `"write"`) {
		t.Fatalf("list status=%d body=%s", listed.Code, listed.Body.String())
	}
	if other := f.session(t, http.MethodGet, "/api/account/v1/agent-delegations", pgstore.ID("bob"), ""); strings.Contains(other.Body.String(), "Order bot") {
		t.Fatalf("another user's list=%s", other.Body.String())
	}

	for range 2 {
		if response := f.session(t, http.MethodPost, revokePath, pgstore.ID("alice"), ""); response.Code != http.StatusNoContent {
			t.Fatalf("revoke status=%d body=%s", response.Code, response.Body.String())
		}
		if got := f.consentUsage(t); got != 0 {
			t.Fatalf("usage after revoke=%d, want 0", got)
		}
	}
	if listed := f.session(t, http.MethodGet, "/api/account/v1/agent-delegations", pgstore.ID("alice"), ""); strings.Contains(listed.Body.String(), "Order bot") {
		t.Fatalf("revoked grant is still listed: %s", listed.Body.String())
	}
	f.grant(t, pgstore.ID("alice"), "read")
	if got := f.consentUsage(t); got != 1 {
		t.Fatalf("usage after re-grant=%d, want 1", got)
	}
}

//spec:covers REQ-OAUTH2-058: 代行の付与は接続済みアプリの一覧に混ざらない
func TestDelegationStaysOutOfConnectedApps(t *testing.T) {
	f := newDelegationFixture(t)
	f.grant(t, pgstore.ID("alice"), "read")
	listed := f.session(t, http.MethodGet, "/api/account/v1/consents", pgstore.ID("alice"), "")
	if listed.Code != http.StatusOK || strings.Contains(listed.Body.String(), delegationAgentID) {
		t.Fatalf("connected apps status=%d body=%s", listed.Code, listed.Body.String())
	}
}

//spec:covers REQ-OAUTH2-059: 管理者は撤回済みも含めて所属テナントの付与だけを参照でき、一般の利用者は参照できず、付与と撤回の入口は存在しない
//verify:operation ListAdminAgentDelegations: テナント内の付与の一覧と権限の拒否
func TestAdminReadsTenantDelegationsOnly(t *testing.T) {
	f := newDelegationFixture(t)
	ctx := testing_tenant.Default(context.Background())
	now := clock.Now()
	f.grant(t, pgstore.ID("alice"), "read")
	f.grant(t, pgstore.ID("bob"), "read")
	if response := f.session(t, http.MethodPost, "/api/account/v1/agent-delegations/"+delegationAgentID+"/revoke", pgstore.ID("bob"), ""); response.Code != http.StatusNoContent {
		t.Fatalf("revoke status=%d", response.Code)
	}
	pgstore.SeedUsers(t, pgstore.ID("acme"), pgstore.ID("carol"))
	pgstore.SeedAgents(t, pgstore.ID("acme"), pgstore.ID("carol"), pgstore.ID("agent-acme"))
	if err := testing_oauth2.PutAgentDelegation(ctx, f.consents, pgstore.ID("acme"), &oauthdomain.Consent{
		UserID: pgstore.ID("carol"), AgentID: pgstore.ID("agent-acme"), Scopes: []string{"read"},
		State: oauthdomain.ConsentGranted, GrantedAt: now, ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	path := "/api/admin/v1/agent-delegations"
	if denied := f.session(t, http.MethodGet, path, pgstore.ID("alice"), ""); denied.Code != http.StatusForbidden {
		t.Fatalf("non-admin status=%d body=%s", denied.Code, denied.Body.String())
	}
	listed := f.session(t, http.MethodGet, path, pgstore.ID("admin"), "")
	if listed.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", listed.Code, listed.Body.String())
	}
	var body struct {
		Delegations []struct {
			UserID    string                   `json:"user_id"`
			AgentName string                   `json:"agent_name"`
			State     oauthdomain.ConsentState `json:"state"`
		} `json:"delegations"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Delegations) != 2 || body.Delegations[0].UserID != pgstore.ID("alice") || body.Delegations[0].State != oauthdomain.ConsentGranted ||
		body.Delegations[1].UserID != pgstore.ID("bob") || body.Delegations[1].State != oauthdomain.ConsentRevoked ||
		body.Delegations[0].AgentName != "Order bot" {
		t.Fatalf("delegations=%+v", body.Delegations)
	}
	for _, method := range []string{http.MethodPost, http.MethodDelete} {
		if response := f.session(t, method, path, pgstore.ID("admin"), `{}`); response.Code == http.StatusOK || response.Code == http.StatusCreated || response.Code == http.StatusNoContent {
			t.Fatalf("%s on the admin list status=%d", method, response.Code)
		}
	}
}
