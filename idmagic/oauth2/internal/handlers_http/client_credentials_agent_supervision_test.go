package handlers_http_test

// REQ-OAUTH2-050 を HTTP 経路で確かめる。client_credentials は人間の
// 承認を記録しないため、Supervised な Agent へはトークンを発行しない。判定そのものは
// usecase 層の TestAgentRequiresHumanApproval が持ち、ここは /token がその判定を
// 通していることだけを見る。

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// 区分を読まずに一律で拒否する実装と区別するため、両側を同じ経路で踏む。
//
//spec:covers REQ-OAUTH2-050, EX-OAUTH2-050-01, EX-OAUTH2-050-02, EX-OAUTH2-050-03: /token の client_credentials は Supervised または未知の区分の Agent を拒否し、Autonomous には発行する。
func TestTokenClientCredentials_supervisedAgent_rejected(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())

	var events *[]spec.DomainEvent
	f := newTokenServer(t, func(deps *serverDeps) { events = deps.captureEvents() })
	// 共有シークレットのクライアントは区分より前に認証方式で拒否される (REQ-OAUTH2-055)。
	key := seedPrivateKeyJWTAgentClient(t, f)
	bindActiveAgent(t, f.userRepo, f.agentRepo, pgstore.ID("agent-1"), agentClientID)
	setKind := func(t *testing.T, kind idmdomain.AgentKind) {
		t.Helper()
		agent, err := f.agentRepo.FindByID(ctx, tenancydomain.DefaultTenantID, pgstore.ID("agent-1"))
		if err != nil {
			t.Fatal(err)
		}
		changed := *agent
		changed.Kind = kind
		if err := f.agentRepo.Save(ctx, &changed); err != nil {
			t.Fatal(err)
		}
	}
	setKind(t, idmdomain.AgentKindAutonomous)

	requestToken := func(t *testing.T) (int, map[string]any) {
		t.Helper()
		form := agentClientCredentialsForm(t, key)
		req := httptest.NewRequest(http.MethodPost, "/realms/default/token", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		f.e.ServeHTTP(rec, req)
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body
	}

	if code, body := requestToken(t); code != http.StatusOK || body["access_token"] == nil {
		t.Fatalf("autonomous agent: status=%d body=%v", code, body)
	}

	setKind(t, idmdomain.AgentKindSupervised)
	code, body := requestToken(t)
	if code == http.StatusOK {
		t.Fatalf("expected a supervised agent to need human approval, got %d %v", code, body)
	}
	if body["error"] != "unauthorized_client" {
		t.Fatalf("error = %v, want unauthorized_client", body["error"])
	}

	// PostgreSQL に未知の区分が残っている状態を作る。
	setKind(t, idmdomain.AgentKind("mystery"))
	before := len(*events)
	if code, body := requestToken(t); code != http.StatusBadRequest || body["error"] != "unauthorized_client" || body["access_token"] != nil {
		t.Fatalf("unknown kind: status=%d body=%v, want 400 unauthorized_client without token", code, body)
	}
	var rejected []*oauthdomain.AgentApprovalRequired
	for _, event := range (*events)[before:] {
		switch e := event.(type) {
		case *oauthdomain.AgentApprovalRequired:
			rejected = append(rejected, e)
		case *oauthdomain.AccessTokenIssued:
			t.Fatal("unknown kind emitted AccessTokenIssued")
		}
	}
	if len(rejected) != 1 || rejected[0].Kind != "mystery" || rejected[0].AgentID != pgstore.ID("agent-1") {
		t.Fatalf("unknown kind: approval events=%+v", rejected)
	}
}
