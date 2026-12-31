package handlers_http_test

// ブラウザー経路の MFA 登録 (POST /api/auth/mfa/enrollment/totp/{start,confirm}) が、
// 「登録が許可されていない」と「既に登録済み」を別の code で返すことを固定する。
// 管理 API と account API は後者を 409 mfa_already_enrolled として返しており、
// ブラウザー経路だけが両者を 403 mfa_enrollment_not_allowed へ畳んでいた。

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/labstack/echo/v5"

	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/authentication/internal/testing_server"
	totpdomain "github.com/ambi/idmagic/idmagic/authentication/totp/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

// fixedSession は、どの要求にも同じログインセッションを返す。
type fixedSession struct {
	authn *authdomain.AuthenticationContext
}

func (s fixedSession) Resolve(context.Context, authdomain.Headers) (*authdomain.AuthenticationContext, error) {
	return s.authn, nil
}

// newEnrolledServer は「登録待ちのセッションを持つが、既に TOTP の認証要素を持つ利用者」を組み立てる。
func newEnrolledServer(t *testing.T) *echo.Echo {
	t.Helper()
	now := time.Now().UTC()
	deadline := now.Add(24 * time.Hour)
	users := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	if err := testing_put.User(t.Context(), users, &userdomain.User{
		ID: pgstore.ID("user_alice"), PreferredUsername: "alice",
		TenantID: tenancydomain.DefaultTenantID, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	postgres := newPostgresAuthentication(t)
	secret := "JBSWY3DPEHPK3PXP"
	if err := postgres.MfaFactorRepo.Create(testing_tenant.Default(t.Context()), &totpdomain.MfaFactor{
		UserID: pgstore.ID("user_alice"), Type: spec.MfaFactorTOTP, Secret: &secret, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	return newModuleServer(&testing_server.Server{
		Module: authentication.Module{
			TrustedDeviceRepo: postgres.TrustedDeviceRepo,
			MfaFactorRepo:     postgres.MfaFactorRepo,
			FactorChanges:     postgres.FactorChanges,
			AuthnResolver: fixedSession{&authdomain.AuthenticationContext{
				UserID: pgstore.ID("user_alice"), SessionID: "sess-enroll", AuthTime: now.Unix(), AMR: []string{"pwd"},
				AuthenticationPending: true,
				PendingPurpose:        authdomain.LoginPendingEnrollment,
				EnrollmentDeadline:    &deadline,
			}},
		},
		Routes: authentication.RouteDeps{UserRepo: users},
	})
}

// postBrowserAuth は、double-submit を揃えて body を送る。cookies は CSRF の Cookie に加えて送る。
func postBrowserAuth(e *echo.Echo, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	csrf, csrfCookie := testing_server.CSRF()
	request := httptest.NewRequest(http.MethodPost, "/realms/default"+path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", testing_server.DefaultIssuer)
	request.Header.Set("X-Csrf-Token", csrf)
	for _, cookie := range append(cookies, csrfCookie) {
		request.AddCookie(cookie)
	}
	response := httptest.NewRecorder()
	e.ServeHTTP(response, request)
	return response
}

func TestBrowserMfaEnrollmentSeparatesAlreadyEnrolledFromNotAllowed(t *testing.T) {
	// 既に登録済みの利用者が登録を開始しようとした場合。利用者から見て
	// 「管理者に問い合わせる」状況ではなく「何もしなくてよい」状況なので、
	// 登録が許可されていない場合とは別の code でなければ画面が案内を分けられない。
	t.Run("既に登録済みなら 409 mfa_already_enrolled", func(t *testing.T) {
		refused := postBrowserAuth(newEnrolledServer(t), "/api/auth/mfa/enrollment/totp/start", `{}`)
		authContractProblem(t, refused, http.StatusConflict, "mfa_already_enrolled")
		// 拒否が何も通していないこと。応答は登録開始の本体を返していない。
		if strings.Contains(refused.Body.String(), `"secret"`) {
			t.Fatalf("refused start returned an enrollment secret: %s", refused.Body.String())
		}
	})

	t.Run("確認の側も同じ code を返す", func(t *testing.T) {
		refused := postBrowserAuth(newEnrolledServer(t), "/api/auth/mfa/enrollment/totp/confirm",
			`{"secret":"JBSWY3DPEHPK3PXP","code":"000000","return_to":"/realms/default/admin"}`)
		authContractProblem(t, refused, http.StatusConflict, "mfa_already_enrolled")
	})

	t.Run("登録が許可されていない場合は 403 のまま", func(t *testing.T) {
		// 登録待ちのセッションがない。ここは fail-closed の側なので変えない。
		users := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
		e := newModuleServer(&testing_server.Server{
			Module: authentication.Module{MfaFactorRepo: newPostgresAuthentication(t).MfaFactorRepo},
			Routes: authentication.RouteDeps{UserRepo: users},
		})
		refused := postBrowserAuth(e, "/api/auth/mfa/enrollment/totp/start", `{}`)
		authContractProblem(t, refused, http.StatusForbidden, "mfa_enrollment_not_allowed")
	})
}
