package server_http_test

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
	"github.com/labstack/echo/v5"
)

// 経路の識別子に UUID でない値が届いても、保存先の型の誤りで 500 にならないことを、登録済みの
// 全経路について確かめる。認可で止まる要求は保存先へ届かないので、control plane の管理者の
// セッションと、SCIM のトークンで送る。本文とクエリの識別子はこのテストの対象外である。
func TestMalformedPathIDsNeverCauseServerErrors(t *testing.T) {
	s := stack.New(t, stack.WithAuthorizationCodeFlow(), stack.WithOAuth2Clients(), stack.WithAccountApi(),
		stack.WithBrowserFlow(), stack.WithDeviceAuthorization(), stack.WithTokenIssuance(), stack.WithCrossAppAccess(),
		stack.WithSCIM(), stack.WithAgentRevocation(), stack.WithAccessControl(), stack.WithAudit(),
		stack.WithApplicationApi(), stack.WithProvisioning(), stack.WithSaml(), stack.WithWsFederation(),
		stack.WithIdempotency(), stack.WithBackedAdminWrites())
	admin, err := s.Users.FindBySub(t.Context(), stack.AdminUserID)
	if err != nil || admin == nil {
		t.Fatalf("admin=%v err=%v", admin, err)
	}
	admin.Roles = []string{"admin", "system_admin"}
	if err := s.Users.Save(t.Context(), admin); err != nil {
		t.Fatal(err)
	}
	scim, _ := s.IssueApiToken(t, "default", apitokendomain.ScopeScimUsersRead, apitokendomain.ScopeScimUsersWrite,
		apitokendomain.ScopeScimGroupsRead, apitokendomain.ScopeScimGroupsWrite)

	param := regexp.MustCompile(`:[A-Za-z_]+|\*`)
	sent := 0
	for _, route := range s.Echo.Router().Routes() {
		rest, realmRoute := strings.CutPrefix(route.Path, "/realms/:tenant_id")
		if route.Method == echo.RouteNotFound || !realmRoute || !param.MatchString(rest) {
			continue
		}
		path := "/realms/default" + param.ReplaceAllString(rest, "not-a-uuid")
		req := httptest.NewRequest(route.Method, path, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", `"sweep"`)
		if strings.HasPrefix(rest, "/scim/") {
			req.Header.Set("Authorization", "Bearer "+scim)
		} else {
			// 経路にはセッションの失効も含むので、要求ごとにログインし直す。
			req.AddCookie(s.AdminSessionCookie(t, "default"))
			req.AddCookie(&http.Cookie{Name: support.CSRFCookie, Value: "csrf"})
			req.Header.Set(support.CSRFHeader, "csrf")
			req.Header.Set("Origin", stack.Issuer)
		}
		rec := httptest.NewRecorder()
		s.Echo.ServeHTTP(rec, req)
		sent++
		t.Logf("%s %s = %d %.90s", route.Method, rest, rec.Code, rec.Body.String())
		// 503 は、この組み立てにない機能（WebAuthn など）の応答である。
		if rec.Code >= http.StatusInternalServerError && rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s %s = %d, want no server error", route.Method, route.Path, rec.Code)
		}
	}
	// 経路の登録方法が変わって一件も送らなくなったことを、成功と取り違えない。
	if sent < 60 {
		t.Fatalf("sent = %d, want the registered routes with path IDs", sent)
	}
}

// どの項目の値でも、NUL 文字と不正な UTF-8 は保存先へ渡る前に 400 になる (REQ-SYSTEM-041)。
func TestUnstorableTextIsRejectedBeforeHandlers(t *testing.T) {
	s := stack.New(t, stack.WithAuthorizationCodeFlow(), stack.WithAccessControl(), stack.WithSCIM(), stack.WithAudit())
	for _, tc := range []struct {
		name, method, path, contentType, body string
	}{
		{"JSON の値", http.MethodPost, "/api/admin/v1/groups", "application/json", `{"name":"a\u0000b"}`},
		{"JSON の入れ子の名前", http.MethodPost, "/api/admin/v1/groups", "application/json", `{"x":[{"a\u0000":1}]}`},
		{"JSON の不正な UTF-8", http.MethodPost, "/api/admin/v1/groups", "application/json", "{\"name\":\"\xff\"}"},
		{"SCIM の JSON", http.MethodPost, "/scim/v2/Users", "application/scim+json", `{"userName":"a\u0000b"}`},
		{"クエリ", http.MethodGet, "/api/admin/v1/audit-events?type=%00", "", ""},
		{"経路", http.MethodGet, "/api/admin/v1/clients/%ff", "", ""},
		{"フォーム", http.MethodPost, "/token", "application/x-www-form-urlencoded", "client_id=%00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "/realms/default"+tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", tc.contentType)
			rec := httptest.NewRecorder()
			s.Echo.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "NUL character") {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
		})
	}
}
