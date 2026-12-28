package handlers_http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

// 404 を書けるのは、操作の型 RevokeMySession が 404 を宣言しているときだけである。
// このテストは、型付きの応答へ移した変換が 404 の分岐を落とさないことを固定する。
//
//spec:covers REQ-AUTHENTICATION-013: 本人のものでないセッションの失効を求めると、404 と session_not_found で拒否し、そのセッションを失効させない。
func TestRevokeMySessionRefusesUnknownSession_REQ_AUTHENTICATION_013(t *testing.T) {
	f := newAdminSessionsFixture(t)
	base := time.Now().UTC().Truncate(time.Second)
	f.seedSession(t, "alice-session", "alice", base)
	f.seedSession(t, "bob-session", "bob", base)

	req := adminMutationRequest(t, f.e, "/api/account/v1/sessions/"+pgstore.ID("bob-session")+"/revoke")
	req.Header.Set("X-Demo-Sub", pgstore.ID("alice"))
	rec := httptest.NewRecorder()
	f.e.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s, want 404", rec.Code, rec.Body.String())
	}
	var problem struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil || strings.TrimPrefix(problem.Type, "urn:idmagic:error:") != "session_not_found" {
		t.Fatalf("body=%s, want session_not_found", rec.Body.String())
	}
	if sess, err := f.sessionStore.Find(testing_tenant.Default(context.Background()), pgstore.ID("bob-session"), time.Now().UTC()); err != nil || sess == nil {
		t.Fatal("bob's session must not be revoked by alice")
	}
}
