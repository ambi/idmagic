package server_http

// Authentication のアカウント API に、ApiTokens が発行した API アクセストークンを提示したときの
// テナントの束縛を確かめる。トークンの署名と `iss` の照合は ApiTokens と OAuth2 が持つので、
// Authentication の経路だけを組み立てたテストでは観測できない。

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// revokeAccountSession は realm のアカウント API で、bearer を提示してセッションの失効を要求する。
func (s *apiTokenStack) revokeAccountSession(realm, sessionID, bearer string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/realms/"+realm+"/api/account/v1/sessions/"+sessionID+"/revoke", http.NoBody)
	request.Header.Set("Origin", apiTokenIssuer)
	request.Header.Set("Authorization", "Bearer "+bearer)
	return s.do(request)
}

// sessionActive は、default テナントのセッションがまだ有効かを返す。
func (s *apiTokenStack) sessionActive(t *testing.T, sessionID string) bool {
	t.Helper()
	session, err := s.sessions.Find(s.realmContext(t, tenancydomain.DefaultRealm), sessionID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	return session != nil
}

// 要求は拒否され、対象のセッションは有効なまま残る。
//
// 別のテナントのレルムで発行したトークンを default のレルムへ提示する。束縛は `iss` の照合なので、
// 拒否の種別が invalid_token であることまで確かめる。「拒否された」だけでは、主体が default に
// 居ないという後段の理由と区別できない。主体の側は Authentication の
// TestAccountApiTokenAcrossUserAndTenantLeavesSessionsActive が確かめる。
//
//spec:covers REQ-AUTHENTICATION-004, EX-AUTHENTICATION-004-03: (テナントの側): トークンのテナントが操作対象と一致しない
func TestAccountSessionTokenFromAnotherTenantLeavesSessionActive(t *testing.T) {
	stack := newApiTokenStack(t)
	now := time.Now().UTC()
	const sessionID = "7a1d6c52-3b0e-4f19-9a51-0d5e2b7c9a33"
	if err := stack.sessions.Create(context.Background(), &sessiondomain.LoginSession{
		ID: sessionID, TenantID: tenancydomain.DefaultTenantID, UserID: apiTokenTargetSub,
		AuthTime: now.Unix(), AMR: []string{"pwd"}, ACR: authdomain.DeriveACR([]string{"pwd"}),
		ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	issue := func(realm string) string {
		t.Helper()
		token, _, err := stack.tokens.Issue(
			stack.realmContext(t, realm), stack.tenantID(t, realm), apiTokenTargetSub, "account sessions",
			apitokendomain.Scopes{apitokendomain.ScopeAccountSessionsWrite}.Strings(), 7, "",
		)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}

	refused := stack.revokeAccountSession(tenancydomain.DefaultRealm, sessionID, issue(apiTokenOtherRealm))
	if !strings.Contains(refused.Body.String(), "urn:idmagic:error:invalid_token") {
		t.Fatalf("テナント束縛ではない理由で拒否された: status=%d body=%s", refused.Code, refused.Body.String())
	}
	if !stack.sessionActive(t, sessionID) {
		t.Fatal("別テナントのトークンでセッションが失効した")
	}

	// 対照: default のレルムで発行した同じ主体のトークンなら、同じ要求でセッションが失効する。
	accepted := stack.revokeAccountSession(tenancydomain.DefaultRealm, sessionID, issue(tenancydomain.DefaultRealm))
	if accepted.Code != http.StatusNoContent {
		t.Fatalf("前提が壊れている: 本人の失効が status=%d body=%s", accepted.Code, accepted.Body.String())
	}
	if stack.sessionActive(t, sessionID) {
		t.Fatal("前提が壊れている: 本人の失効でセッションが失効しなかった")
	}
}
