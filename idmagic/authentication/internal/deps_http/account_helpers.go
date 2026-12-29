package deps_http

import (
	mfadomain "github.com/ambi/idmagic/idmagic/authentication/mfa/domain"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	mfausecases "github.com/ambi/idmagic/idmagic/authentication/internal/mfa/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

// RequireAuthenticatedSub は認証済み (pending でない) セッションの sub を返す。
// self-service では actor == target なので sub をそのまま操作対象に使う。
func RequireAuthenticatedSub(d Deps, c *echo.Context) (string, error) {
	authn, err := d.ResolveAuthentication(c)
	if err != nil {
		return "", err
	}
	if authn == nil || authn.AuthenticationPending {
		return "", support.ErrAdminAuthenticationRequired
	}
	return authn.UserID, nil
}

// RequireStepUpSub は認証済みセッションを解決し、step-up gate を通過した sub を返す
// (高 sensitivity 操作用)。recency 窓を外れていれば ErrStepUpRequired。
func RequireStepUpSub(d Deps, c *echo.Context) (string, error) {
	sub, _, err := RequireStepUpSession(d, c)
	return sub, err
}

// RequireStepUpSession は RequireStepUpSub と同じゲートに加え、現在の sessionID を返す
// (revoke_others のように除外対象の session を要するハンドラ用)。
func RequireStepUpSession(d Deps, c *echo.Context) (sub, sessionID string, err error) {
	authn, err := d.ResolveAuthentication(c)
	if err != nil {
		return "", "", err
	}
	if authn == nil || authn.AuthenticationPending {
		return "", "", support.ErrAdminAuthenticationRequired
	}
	if !mfadomain.StepUpSatisfied(authn, clock.Now()) {
		return "", "", mfausecases.ErrStepUpRequired
	}
	return authn.UserID, authn.SessionID, nil
}

// RequireAuthenticatedAuthn は認証済み (pending でない) セッションの AuthenticationContext を
// 返す。step-up start / complete は step-up gate 自体を掛けない (再認証の入口のため)。
func RequireAuthenticatedAuthn(d Deps, c *echo.Context) (*authdomain.AuthenticationContext, error) {
	authn, err := d.ResolveAuthentication(c)
	if err != nil {
		return nil, err
	}
	if authn == nil || authn.AuthenticationPending {
		return nil, support.ErrAdminAuthenticationRequired
	}
	return authn, nil
}

// AccountIdentity は、本人の属性を管理する側へ、認証情報の型を渡さずに再認証と拒否の表示を提供する。
type AccountIdentity struct {
	Authenticator *support.Authenticator
}

func (a AccountIdentity) RequireStepUpSub(c *echo.Context) (string, error) {
	authn, err := a.Authenticator.Authenticate(c)
	if err != nil {
		return "", err
	}
	// 別の実装の認証結果も、文脈へ射影する前の pending を見て拒否する。
	if authn == nil || authn.Pending() {
		return "", support.ErrAdminAuthenticationRequired
	}
	if !mfadomain.StepUpSatisfied(authn, clock.Now()) {
		return "", mfausecases.ErrStepUpRequired
	}
	return authn.Subject(), nil
}

// RefuseStepUpSub は、RequireStepUpSub が返したエラーを、操作が宣言した拒否で書く。
// ほかのエラーはそのまま返す。
func (a AccountIdentity) RefuseStepUpSub(c *echo.Context, err error, r contract.Refusals) error {
	return RefuseWithoutStepUp(c, err, r)
}
