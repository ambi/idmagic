package handlers_http_test

// REQ-OAUTH2-046 を HTTP 経路で確かめる。所有者がオフボードされた
// Agent は client_credentials で新しいトークンを取得できず、所有者が戻れば再開する。
// usecase 層の TestResolveIssuableAgent_OwnerOffboarding が判定そのものを持ち、
// ここは /token がその判定を通していることだけを見る。

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

//spec:covers EX-OAUTH2-046-01, EX-OAUTH2-046-03: /token の client_credentials は所有者の無効化で invalid_client になりトークンを発行せず Agent は Active のまま残り、所有者が再び有効化されれば同じ要求が通る。
func TestTokenClientCredentials_offboardedOwner_rejected(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())

	f := newTokenServer(t)
	// 共有シークレットのクライアントは認証方式で invalid_client になる (REQ-OAUTH2-055)。
	// 所有者による invalid_client と見分けられるよう、鍵の所有を証明するクライアントにする。
	key := seedPrivateKeyJWTAgentClient(t, f)

	bindActiveAgent(t, f.userRepo, f.agentRepo, pgstore.ID("agent-1"), agentClientID)
	saveOwner := func(t *testing.T, status idmdomain.UserStatus) {
		t.Helper()
		ownerID := "owner-" + agentClientID
		seedUsers(t, f.userRepo, activeUser(pgstore.ID(ownerID), ownerID, withStatus(status)))
	}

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

	saveOwner(t, idmdomain.UserStatusActive)
	if code, body := requestToken(t); code != http.StatusOK || body["access_token"] == nil {
		t.Fatalf("active owner: status=%d body=%v", code, body)
	}

	saveOwner(t, idmdomain.UserStatusDisabled)
	code, body := requestToken(t)
	if code == http.StatusOK {
		t.Fatalf("expected an offboarded owner to stop issuance, got %d %v", code, body)
	}
	if body["error"] != "invalid_client" {
		t.Fatalf("error = %v, want invalid_client", body["error"])
	}
	agent, err := f.agentRepo.FindByID(ctx, tenancydomain.DefaultTenantID, pgstore.ID("agent-1"))
	if err != nil {
		t.Fatal(err)
	}
	if agent.Status != idmdomain.AgentStatusActive {
		t.Fatalf("expected the agent to stay Active, got %q", agent.Status)
	}

	// 所有者が戻れば発行も自動的に再開する (Agent を re-enable する必要はない)。
	saveOwner(t, idmdomain.UserStatusActive)
	if code, body := requestToken(t); code != http.StatusOK || body["access_token"] == nil {
		t.Fatalf("reinstated owner: status=%d body=%v", code, body)
	}
}
