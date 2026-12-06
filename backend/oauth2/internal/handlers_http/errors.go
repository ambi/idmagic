package handlers_http

import (
	"errors"
	"fmt"
	"net/http"
	"slices"

	oauthusecases "github.com/ambi/idmagic/backend/oauth2/internal/usecases"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/logging"

	"github.com/labstack/echo/v5"
)

// writeOAuthServerError は、要求に原因のない失敗を記録し、RFC 6749 の server_error（500）を書く。
// ディスカバリーのように、要求の誤りで失敗しないエンドポイントが使う。
//
//status:follow
func writeOAuthServerError(c *echo.Context, err error) error {
	request := c.Request()
	logging.Error(request.Context(), "OAuth request failed",
		"error", err.Error(), "stack", fmt.Sprintf("%+v", err),
		"method", request.Method, "path", request.URL.Path,
	)
	return c.JSON(http.StatusInternalServerError, support.OAuthErrorBody("server_error", "The authorization server encountered an unexpected condition."))
}

// writeOAuthRequestError は、クライアント認証を伴わないエンドポイント（RP 起点のログアウト、
// 動的登録、保護リソースのメタデータ）の OAuth エラーを書く。これらは invalid_client を返さないので、
// 要求の誤りはすべて 400、ほかは server_error である。
//
//status:follow
func writeOAuthRequestError(c *echo.Context, err error) error {
	var oe *oauthusecases.OAuthError
	if !errors.As(err, &oe) || oe.Code == "server_error" {
		return writeOAuthServerError(c, err)
	}
	return c.JSON(http.StatusBadRequest, support.OAuthErrorBody(oe.Code, oe.Description))
}

//status:follow
func writeOAuthError(c *echo.Context, err error) error {
	var oe *oauthusecases.OAuthError
	if !errors.As(err, &oe) || oe.Code == "server_error" {
		return writeOAuthServerError(c, err)
	}
	// RFC 6749 の 5.2 節：クライアント認証の失敗だけが 401、ほかのエラーコードは 400 である。
	// 検査器が状態コードを読めるよう、分岐ごとに定数で書く。
	if oe.Code == "invalid_client" {
		return c.JSON(http.StatusUnauthorized, support.OAuthErrorBody(oe.Code, oe.Description))
	}
	return c.JSON(http.StatusBadRequest, support.OAuthErrorBody(oe.Code, oe.Description))
}

// writeUserInfoError は OAuth 認可サーバー用のエラー写像と、RFC 6750 の
// 保護リソース用エラー写像を分ける。invalid_token と insufficient_scope は
// Bearer challenge を伴う 401/403 であり、token endpoint の 400 規則へ流さない。
//
//status:follow
func writeUserInfoError(c *echo.Context, err error) error {
	var oe *oauthusecases.OAuthError
	if !errors.As(err, &oe) {
		return writeOAuthError(c, err)
	}
	switch oe.Code {
	case "invalid_token":
		support.SetBearerChallenge(c, oe.Code, "")
		return c.JSON(http.StatusUnauthorized, support.OAuthErrorBody(oe.Code, oe.Description))
	case "insufficient_scope":
		support.SetBearerChallenge(c, oe.Code, "openid")
		return c.JSON(http.StatusForbidden, support.OAuthErrorBody(oe.Code, oe.Description))
	default:
		return writeOAuthError(c, err)
	}
}

func containsString(ss []string, s string) bool {
	return slices.Contains(ss, s)
}
