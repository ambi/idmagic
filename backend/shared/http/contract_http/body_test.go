package contract_http

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	support "github.com/ambi/idmagic/backend/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

func newContext(authorization string) (*echo.Context, *httptest.ResponseRecorder) {
	req := httptest.NewRequest(http.MethodPost, "/api/account/v1/example", http.NoBody)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	recorder := httptest.NewRecorder()
	return echo.New().NewContext(req, recorder), recorder
}

func TestZeroBodyWritesNothing(t *testing.T) {
	c, recorder := newContext("")
	if err := (Body{}).writeWith(c, http.StatusOK); !errors.Is(err, ErrBodyMissing) {
		t.Fatalf("err=%v, want ErrBodyMissing", err)
	}
	if recorder.Body.Len() != 0 {
		t.Fatalf("body=%q, want nothing written", recorder.Body.String())
	}
}

func TestBodiesWriteTheStatusTheOperationChose(t *testing.T) {
	for _, tc := range []struct {
		name       string
		body       Body
		wantStatus int
		wantType   string
	}{
		{name: "problem", body: Problem("mfa_already_enrolled", "An authenticator app is already enrolled."), wantStatus: http.StatusConflict, wantType: support.ProblemContentType},
		{name: "json", body: JSON(map[string]string{"id": "x"}), wantStatus: http.StatusOK, wantType: echo.MIMEApplicationJSON},
		{name: "no content", body: NoContent(), wantStatus: http.StatusNoContent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, recorder := newContext("")
			if err := tc.body.writeWith(c, tc.wantStatus); err != nil {
				t.Fatal(err)
			}
			if recorder.Code != tc.wantStatus {
				t.Fatalf("status=%d, want %d", recorder.Code, tc.wantStatus)
			}
			if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control=%q, want no-store", got)
			}
			if !strings.HasPrefix(recorder.Header().Get("Content-Type"), tc.wantType) {
				t.Fatalf("Content-Type=%q, want %q", recorder.Header().Get("Content-Type"), tc.wantType)
			}
		})
	}
}

// refusals は、401 と 403 を宣言した操作の型の代わりに、書いた状態コードを記録する。
type refusals struct{ written []int }

func (r *refusals) Status401(c *echo.Context, body Body) error {
	r.written = append(r.written, http.StatusUnauthorized)
	return body.writeWith(c, http.StatusUnauthorized)
}

func (r *refusals) Status403(c *echo.Context, body Body) error {
	r.written = append(r.written, http.StatusForbidden)
	return body.writeWith(c, http.StatusForbidden)
}

//spec:covers REQ-AUTHENTICATION-039: 型付きの応答でも、ステップアップの拒否は Bearer の要求に RFC 9470 の 401 と max_age を、Cookie の要求に 403 step_up_required を返すことを固定する。
func TestRefuseStepUpFollowsTheCredential(t *testing.T) {
	for _, tc := range []struct {
		name, authorization string
		wantStatus          int
		wantChallenge       string
		wantType            string
	}{
		{name: "Bearer", authorization: "Bearer jwt", wantStatus: http.StatusUnauthorized, wantChallenge: `Bearer error="insufficient_user_authentication", max_age="300"`, wantType: "urn:idmagic:error:insufficient_user_authentication"},
		{name: "Cookie", wantStatus: http.StatusForbidden, wantType: "urn:idmagic:error:step_up_required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, recorder := newContext(tc.authorization)
			r := &refusals{}
			if err := RefuseStepUp(c, r); err != nil {
				t.Fatal(err)
			}
			if len(r.written) != 1 || r.written[0] != tc.wantStatus || recorder.Code != tc.wantStatus {
				t.Fatalf("written=%v status=%d, want %d", r.written, recorder.Code, tc.wantStatus)
			}
			if got := recorder.Header().Get("WWW-Authenticate"); !strings.HasPrefix(got, tc.wantChallenge) || (tc.wantChallenge == "" && got != "") {
				t.Fatalf("WWW-Authenticate=%q, want prefix %q", got, tc.wantChallenge)
			}
			if !strings.Contains(recorder.Body.String(), tc.wantType) {
				t.Fatalf("body=%s, want %s", recorder.Body.String(), tc.wantType)
			}
		})
	}
}

func TestRefuseAccessTokenSeparatesTokenAndScope(t *testing.T) {
	for _, tc := range []struct {
		name        string
		err         error
		wantHandled bool
		wantStatus  int
		wantError   string
	}{
		{name: "invalid token", err: &support.InvalidTokenError{}, wantHandled: true, wantStatus: http.StatusUnauthorized, wantError: `error="invalid_token"`},
		{name: "insufficient scope", err: &support.InsufficientScopeError{Required: "users:read"}, wantHandled: true, wantStatus: http.StatusForbidden, wantError: `error="insufficient_scope", scope="users:read"`},
		{name: "other", err: errors.New("other")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, recorder := newContext("")
			r := &refusals{}
			handled, err := RefuseAccessToken(c, tc.err, r)
			if err != nil || handled != tc.wantHandled {
				t.Fatalf("handled=%v err=%v, want %v", handled, err, tc.wantHandled)
			}
			if !tc.wantHandled {
				if len(r.written) != 0 {
					t.Fatalf("written=%v, want nothing", r.written)
				}
				return
			}
			if recorder.Code != tc.wantStatus {
				t.Fatalf("status=%d, want %d", recorder.Code, tc.wantStatus)
			}
			if got := recorder.Header().Get("WWW-Authenticate"); !strings.Contains(got, tc.wantError) {
				t.Fatalf("WWW-Authenticate=%q, want %q", got, tc.wantError)
			}
		})
	}
}

// Blob と Stream は、呼び出し元が決めたキャッシュの扱い（画像の private、ファイルの no-store）を変えない。
func TestBinaryBodiesKeepTheCallersHeaders(t *testing.T) {
	for _, tc := range []struct {
		name string
		body Body
	}{
		{name: "blob", body: Blob("text/csv; charset=utf-8", []byte("a,b\n"))},
		{name: "stream", body: Stream("text/csv; charset=utf-8", strings.NewReader("a,b\n"))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, recorder := newContext("")
			c.Response().Header().Set("Cache-Control", "private, max-age=60")
			if err := tc.body.writeWith(c, http.StatusOK); err != nil {
				t.Fatal(err)
			}
			if recorder.Code != http.StatusOK || recorder.Body.String() != "a,b\n" {
				t.Fatalf("status=%d body=%q", recorder.Code, recorder.Body.String())
			}
			if got := recorder.Header().Get("Content-Type"); got != "text/csv; charset=utf-8" {
				t.Fatalf("Content-Type=%q", got)
			}
			if got := recorder.Header().Get("Cache-Control"); got != "private, max-age=60" {
				t.Fatalf("Cache-Control=%q, want the caller's value", got)
			}
		})
	}
}

// RefuseAccount は、本人を解決できない要求を 401 にし、スコープの不足を含むほかのエラーを
// 呼び出し元へ返す。スコープの不足は共通のエラーハンドラーが 403 にする。
func TestRefuseAccountSeparatesAuthenticationFromOtherErrors(t *testing.T) {
	other := errors.New("other")
	insufficient := &support.InsufficientScopeError{Required: "account:read"}
	for _, tc := range []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
		wantErr    error
	}{
		{name: "authentication required", err: support.ErrAdminAuthenticationRequired, wantStatus: http.StatusUnauthorized, wantCode: "authentication_required"},
		{name: "invalid token", err: &support.InvalidTokenError{}, wantStatus: http.StatusUnauthorized, wantCode: "invalid_token"},
		{name: "insufficient scope", err: insufficient, wantErr: insufficient},
		{name: "other", err: other, wantErr: other},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, recorder := newContext("")
			r := &refusals{}
			err := RefuseAccount(c, tc.err, r)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err=%v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil {
				if len(r.written) != 0 {
					t.Fatalf("written=%v, want nothing", r.written)
				}
				return
			}
			if recorder.Code != tc.wantStatus || !strings.Contains(recorder.Body.String(), tc.wantCode) {
				t.Fatalf("status=%d body=%s, want %d %s", recorder.Code, recorder.Body.String(), tc.wantStatus, tc.wantCode)
			}
		})
	}
}

// ProblemWith は、基本の欄に操作が選んだ状態コードを入れ、拡張の欄を加えて書く。
func TestProblemWithKeepsTheBaseFieldsAndAddsExtensions(t *testing.T) {
	type extended struct {
		support.Problem
		Violations []string `json:"violations"`
	}
	c, recorder := newContext("")
	body := ProblemWith("password_policy", "rejected", func(p support.Problem) any {
		return extended{Problem: p, Violations: []string{"too_short"}}
	})
	if err := body.writeWith(c, http.StatusUnprocessableEntity); err != nil {
		t.Fatal(err)
	}
	got := recorder.Body.String()
	if recorder.Code != http.StatusUnprocessableEntity || recorder.Header().Get("Content-Type") != support.ProblemContentType ||
		!strings.Contains(got, `"status":422`) || !strings.Contains(got, "password_policy") || !strings.Contains(got, `"violations":["too_short"]`) {
		t.Fatalf("status=%d content-type=%q body=%s", recorder.Code, recorder.Header().Get("Content-Type"), got)
	}
}
