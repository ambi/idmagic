// /api/auth/account: 認証済みセッション向けのアカウントコンテキスト取得。
// authentication コンテキスト所有。パスワード変更は password feature の handlers_http
// へ分割されている。
package handlers_http

import (
	"net/http"

	"github.com/labstack/echo/v5"

	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

type accountContextResponse struct {
	CSRFToken         string   `json:"csrf_token"`
	ID                string   `json:"id"`
	PreferredUsername string   `json:"preferred_username,omitempty"`
	TenantID          string   `json:"tenant_id,omitempty"`
	Realm             string   `json:"realm,omitempty"`
	TenantDisplayName string   `json:"tenant_display_name,omitempty"`
	Roles             []string `json:"roles,omitempty"`
}

func handleAccountContext(d Deps, c *echo.Context) error {
	authn, err := d.ResolveAuthentication(c)
	if err != nil {
		if handled, result := support.WriteAccessTokenError(c, err); handled {
			return result
		}
		return err
	}
	if authn == nil || authn.AuthenticationPending {
		return support.WriteProblem(c, http.StatusUnauthorized, "authentication_required", "An authenticated session is required.")
	}
	csrf, err := d.EnsureCSRFCookie(c)
	if err != nil {
		return err
	}
	resp := accountContextResponse{CSRFToken: csrf, ID: authn.UserID}
	// realm はリクエストが解決した現在テナントの公開 slug。UI の system console
	// gating (realm == "default") と、管理コンソールのヘッダーの表示に使う。
	if t := tenantports.Tenant(c.Request().Context()); t != nil {
		resp.Realm = t.Realm
		resp.TenantDisplayName = t.DisplayName
	}
	if d.UserRepo != nil {
		if user, _ := d.UserRepo.FindBySub(c.Request().Context(), authn.UserID); user != nil {
			resp.PreferredUsername = user.PreferredUsername
			resp.TenantID = user.TenantID
			// グループ由来ロールを含む有効ロールを返す。
			resp.Roles = d.EffectiveRoles(c.Request().Context(), support.Principal{
				ID: user.ID, TenantID: user.TenantID, Roles: user.Roles, Active: user.IsActive(),
			})
		}
	}
	return support.NoStoreJSON(c, http.StatusOK, resp)
}
