// /api/account/v1/email/* — primary email の変更と新アドレスの再検証 (self-service)。
package handlers_http

import (
	"errors"
	"net/http"
	"strings"

	userusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/user/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type emailChangeRequest struct {
	NewEmail string `json:"new_email"`
}

type emailChangeVerifyRequest struct {
	Token string `json:"token"`
}

// handleEmailVerifyContext は未認証で開かれうる検証ページ用に CSRF トークンを発行する
// (handlePasswordResetContext と同方針)。
func HandleEmailVerifyContext(d Deps, c *echo.Context) error {
	csrf, err := d.EnsureCSRFCookie(c)
	if err != nil {
		return err
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]string{"csrf_token": csrf})
}

func HandleRequestEmailChange(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	// primary email の変更は高 sensitivity 操作。step-up 再認証を要求する。
	r := contract.RequestEmailChange{}
	sub, err := requireStepUpSub(d, c)
	if err != nil {
		return d.AccountIdentity.RefuseStepUpSub(c, err, r)
	}
	var input emailChangeRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	err = userusecases.RequestEmailChange(c.Request().Context(), userusecases.RequestEmailChangeDeps{
		UserRepo: d.UserRepo, TokenStore: d.EmailChangeTokenStore,
		Notifier: d.Notifier, Emit: d.Emit, Issuer: support.RequestIssuer(c, d.Issuer),
	}, userusecases.RequestEmailChangeInput{Sub: sub, NewEmail: input.NewEmail, Now: clock.Now()})
	if body, ok := selfMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := emailTaken(err); ok {
		return r.Status409(c, body)
	}
	if body, ok := invalidEmailChange(err); ok {
		return r.Status422(c, body)
	}
	if errors.Is(err, userusecases.ErrEmailDeliveryUnavailable) {
		return r.Status503(c, contract.Problem("email_delivery_unavailable", "The confirmation email could not be sent. Try again later."))
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

func HandleConfirmEmailChange(d Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.ConfirmEmailChange{}
	var input emailChangeVerifyRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	if strings.TrimSpace(input.Token) == "" {
		return r.Status400(c, contract.Problem("invalid_request", "A token is required."))
	}
	_, err := userusecases.ConfirmEmailChange(c.Request().Context(), userusecases.ConfirmEmailChangeDeps{
		UserRepo: d.UserRepo, TokenStore: d.EmailChangeTokenStore, Emit: d.Emit,
	}, userusecases.ConfirmEmailChangeInput{Token: input.Token, Now: clock.Now()})
	if body, ok := emailTaken(err); ok {
		return r.Status409(c, body)
	}
	if body, ok := emailChangeTokenInvalid(err); ok {
		return r.Status410(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]string{"status": "ok"}))
}

// invalidEmailChange は、新しいアドレスの形式が誤っているか、今のアドレスと同じなら、その本文を返す。
func invalidEmailChange(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, userusecases.ErrInvalidEmail):
		return contract.Problem("invalid_email", "The email address format is invalid."), true
	case errors.Is(err, userusecases.ErrEmailUnchanged):
		return contract.Problem("email_unchanged", "The email address is unchanged."), true
	}
	return contract.Body{}, false
}

// emailTaken は、新しいアドレスをほかの利用者が使っていれば、その本文を返す。
func emailTaken(err error) (contract.Body, bool) {
	if errors.Is(err, userusecases.ErrEmailTaken) {
		return contract.Problem("email_taken", "This email address is already in use."), true
	}
	return contract.Body{}, false
}

// emailChangeTokenInvalid は、確認のリンクが無効か期限切れなら、その本文を返す。
func emailChangeTokenInvalid(err error) (contract.Body, bool) {
	if errors.Is(err, userusecases.ErrInvalidEmailChangeToken) {
		return contract.Problem("invalid_email_change_token", "The confirmation link is invalid or expired."), true
	}
	return contract.Body{}, false
}
