// /api/account/v1/signin-activity — エンドユーザー自身のサインイン履歴 (self-service, wi-20)。
// 既存の監査イベントストアに蓄積済みの UserAuthenticated を発生時刻の降順で返す。
// admin 向けの /api/admin/v1/users/{sub}/signin-activity も同じ射影を返す。
package handlers_http

import (
	"net/http"
	"strconv"
	"time"

	httpdeps "github.com/ambi/idmagic/backend/authentication/internal/deps_http"
	authusecases "github.com/ambi/idmagic/backend/authentication/internal/usecases"
	contract "github.com/ambi/idmagic/backend/shared/http/contract_http"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type signInActivityResponse struct {
	OccurredAt time.Time `json:"occurred_at"`
	AMR        []string  `json:"amr"`
}

func toSignInActivityResponses(items []authusecases.SignInActivity) []signInActivityResponse {
	out := make([]signInActivityResponse, len(items))
	for i, item := range items {
		amr := item.AMR
		if amr == nil {
			amr = []string{}
		}
		out[i] = signInActivityResponse{OccurredAt: item.OccurredAt, AMR: amr}
	}
	return out
}

// parseLimitParam は ?limit= を読み、不正値や未指定なら fallback を返す。
// 範囲のクランプは use case 側 (ListSignInActivity) が行う。
func parseLimitParam(c *echo.Context, fallback int) int {
	if raw := c.QueryParam("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			return parsed
		}
	}
	return fallback
}

func handleListSignInActivity(d Deps, c *echo.Context) error {
	sub, err := httpdeps.RequireAuthenticatedSub(d, c)
	if err != nil {
		return contract.RefuseAccount(c, err, contract.ListMySignInActivity{})
	}
	limit := parseLimitParam(c, authusecases.SignInActivityDefaultLimit)
	items, err := authusecases.ListSignInActivity(
		c.Request().Context(), d.AuditEventRepo, support.RequestTenantID(c), sub, limit,
	)
	if err != nil {
		return err
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"activities": toSignInActivityResponses(items)})
}

func handleGetUserSignInActivity(d Deps, c *echo.Context) error {
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	limit := parseLimitParam(c, authusecases.SignInActivityDefaultLimit)
	items, err := authusecases.ListSignInActivity(
		c.Request().Context(), d.AuditEventRepo, actor.TenantID, c.Param("sub"), limit,
	)
	if err != nil {
		return err
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"activities": toSignInActivityResponses(items)})
}
