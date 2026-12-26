package handlers_http

import (
	"net/http"
	"net/url"
	"slices"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	passwordhttp "github.com/ambi/idmagic/idmagic/authentication/internal/password/handlers_http"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

// changePasswordPath は、必須のパスワードの変更を待つセッションが進む画面である。
const changePasswordPath = "/change_password"

type requiredPasswordChangeRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
	ReturnTo        string `json:"return_to,omitempty"`
}

// passwordChangeRequired は、user がサインインを完了する前にパスワードを変えなければならないかを返す。
// 変えるパスワードを持たない利用者は条件を満たせないので、止めない。
func passwordChangeRequired(user *userdomain.User) bool {
	return user.PasswordHash != "" && slices.Contains(user.Lifecycle.RequiredActions, idmdomain.RequiredActionUpdatePassword)
}

func awaitsPasswordChange(authn *authdomain.AuthenticationContext) bool {
	return authn.AuthenticationPending && authn.PendingPurpose == authdomain.LoginPendingPasswordChange
}

// passwordChangeStep は、変更を待つセッションが進む画面の種類を返す。メールの再設定か管理者の操作で
// 必須操作が外れていれば、待ちを終わらせる操作が残っていないので、ログインからやり直させる。
func (d Deps) passwordChangeStep(c *echo.Context, authn *authdomain.AuthenticationContext) string {
	user, err := d.UserRepo.FindBySub(c.Request().Context(), authn.UserID)
	if err == nil && (user == nil || !passwordChangeRequired(user)) {
		return "login"
	}
	return "password_change"
}

// withReturnTo は、直接のログインが戻る先を次の画面へ引き継ぐ。
func withReturnTo(path, returnTo string) string {
	if returnTo == "" {
		return path
	}
	return path + "?return_to=" + url.QueryEscape(returnTo)
}

// handleRequiredPasswordChangeAPI は、必須のパスワードの変更を終え、中断したサインインを続ける
// (REQ-AUTHENTICATION-051)。変更を待つセッションは直前に認証を終えたばかりなので、ステップアップを
// 求めない。ほかのセッションに使わせると、本人による変更のステップアップの条件を避けられる。
func (d Deps) handleRequiredPasswordChangeAPI(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	authn, err := d.ResolveAuthentication(c)
	if err != nil {
		return err
	}
	if authn == nil || !awaitsPasswordChange(authn) {
		return support.WriteProblem(c, http.StatusUnauthorized, "authentication_required", "No sign-in is waiting for a password change.")
	}
	var input requiredPasswordChangeRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	if input.CurrentPassword == "" || input.NewPassword == "" {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The current and new passwords are required.")
	}
	authorization, directLogin, err := d.authorizationOrDirectLogin(c, input.ReturnTo)
	if err != nil {
		return err
	}
	if err := passwordhttp.ApplyChange(d.Deps, c, authn.UserID, input.CurrentPassword, input.NewPassword); err != nil {
		return passwordhttp.WriteChangeRefused(c, err)
	}
	completed, err := d.SessionManager.CompletePasswordChange(c.Request().Context(), authn.SessionID)
	if err != nil {
		return err
	}
	if completed == nil {
		return support.WriteProblem(c, http.StatusUnauthorized, "authentication_required", "The session has expired.")
	}
	if directLogin {
		return support.NoStoreJSON(c, http.StatusOK, browserFlowResponse{RedirectTo: input.ReturnTo})
	}
	// 待ちの間に別のアプリの認可要求へ変わっていることがあるので、ログインの時点の評価を使い回さない。
	if handled, err := d.satisfySignInRequirement(c, authorization, completed); err != nil || handled {
		return err
	}
	return authorization.ContinueAfterPassword(c, completed)
}
