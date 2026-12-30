package handlers_http_test

import (
	"net/http"
	"testing"
	"time"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
)

const personalTokensPath = "/realms/default/api/account/v1/api-tokens"

//spec:covers REQ-APITOKENS-005, EX-APITOKENS-005-01: 未認証、古い認証、別テナントと非対話の要求は記録を増減させない。
//verify:operation IssuePersonalApiToken: 再認証と CSRF の拒否、記録の維持。
//verify:operation ListPersonalApiTokens: 認証の拒否とテナント境界。
//verify:operation RevokePersonalApiToken: 別テナントと CSRF の拒否、記録の維持。
func TestPersonalApiTokenRefusals(t *testing.T) {
	s := newExampleStack(t)
	body := map[string]any{"description": "personal", "scopes": []string{"account:read"}, "expiry_days": 7}
	stale, err := s.Sessions.Create(s.RealmContext(t, realm), exampleUserID, []string{"pwd"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	stored, err := s.Sessions.Store.Find(s.RealmContext(t, realm), stale.SessionID, time.Now().UTC())
	if err != nil || stored == nil {
		t.Fatalf("session=%v error=%v", stored, err)
	}
	// 認証時刻はセッションの寿命の間変わらず、保存し直しても更新されない。古い認証時刻の
	// セッションは、別の ID で作る。
	stored.ID = rows.ID("stale-session")
	stored.AuthTime = time.Now().Add(-time.Hour).Unix()
	if err := s.Sessions.Store.Create(s.RealmContext(t, realm), stored); err != nil {
		t.Fatal(err)
	}
	client := sessionClient{s: s, sessionID: stored.ID, csrfHeader: csrfTokenValue}
	denied := client.do(t, http.MethodPost, personalTokensPath, body)
	if denied.Code != http.StatusForbidden || problemType(t, denied) != "urn:idmagic:error:step_up_required" {
		t.Fatalf("stale auth: %d %s", denied.Code, denied.Body.String())
	}
	if len(storedApiTokens(t, s)) != 0 {
		t.Fatal("stale authentication issued a token")
	}
	if got := bearer(t, s, http.MethodGet, personalTokensPath, portalAccessToken(t, s), nil); got.Code != http.StatusForbidden {
		t.Fatalf("admin portal crossed account boundary: %d", got.Code)
	}
	unauthenticated := sessionClient{s: s, csrfHeader: csrfTokenValue}
	if got := unauthenticated.do(t, http.MethodGet, personalTokensPath, nil); got.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated=%d", got.Code)
	}
	user := signedIn(t, s, exampleUserID)
	issued := user.do(t, http.MethodPost, personalTokensPath, body)
	if issued.Code != http.StatusCreated {
		t.Fatalf("issue=%d %s", issued.Code, issued.Body.String())
	}
	tokens := storedApiTokens(t, s)
	otherPath := "/realms/" + exampleOtherRealm + "/api/account/v1/api-tokens"
	foreign := s.AdminSessionCookie(t, exampleOtherRealm)
	other := sessionClient{s: s, sessionID: foreign.Value, csrfHeader: csrfTokenValue}
	if got := other.do(t, http.MethodDelete, otherPath+"/"+tokens[0].ID, nil); got.Code != http.StatusNoContent {
		t.Fatalf("foreign revoke=%d", got.Code)
	}
	if storedApiTokens(t, s)[0].RevokedAt != nil {
		t.Fatal("foreign tenant revoked personal token")
	}
	if got := user.do(t, http.MethodGet, otherPath, nil); got.Code != http.StatusUnauthorized {
		t.Fatalf("foreign session=%d", got.Code)
	}
	user.csrfHeader = ""
	if got := user.do(t, http.MethodDelete, personalTokensPath+"/"+tokens[0].ID, nil); got.Code != http.StatusForbidden {
		t.Fatalf("missing csrf=%d", got.Code)
	}
	if storedApiTokens(t, s)[0].RevokedAt != nil {
		t.Fatal("CSRF refusal revoked token")
	}
}
