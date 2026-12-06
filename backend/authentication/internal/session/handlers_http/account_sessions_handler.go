// /api/account/v1/sessions — エンドユーザー自身の有効なセッションの一覧と失効 (self-service,
// wi-20 スライス 2)。actor.sub に固定し、本人のセッションのみ参照・失効できる。失効は
// LoginSession に revoked_at / revoke_reason を設定する tombstone であり、物理削除しない
// (wi-253)。
package handlers_http

import (
	"errors"
	"net/http"
	"time"

	httpdeps "github.com/ambi/idmagic/backend/authentication/internal/deps_http"
	sessionusecases "github.com/ambi/idmagic/backend/authentication/internal/session/usecases"
	sessionports "github.com/ambi/idmagic/backend/authentication/session/ports"
	contract "github.com/ambi/idmagic/backend/shared/http/contract_http"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type accountSessionResponse struct {
	ID        string    `json:"id"`
	Current   bool      `json:"current"`
	AMR       []string  `json:"amr"`
	ACR       string    `json:"acr"`
	StartedAt time.Time `json:"started_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

func toAccountSessionResponse(view sessionusecases.SessionView) accountSessionResponse {
	amr := view.AMR
	if amr == nil {
		amr = []string{}
	}
	return accountSessionResponse{
		ID: view.ID, Current: view.Current, AMR: amr, ACR: view.ACR,
		StartedAt: view.StartedAt, ExpiresAt: view.ExpiresAt,
	}
}

func sessionStore(d httpdeps.Deps) sessionports.SessionStore {
	if d.SessionManager == nil {
		return nil
	}
	return d.SessionManager.Store
}

func accountSessionDeps(d httpdeps.Deps) sessionusecases.SessionDeps {
	deps := sessionusecases.SessionDeps{Store: sessionStore(d), Emit: d.Emit, TrustedDevices: d.TrustedDeviceRevoker()}
	if d.SessionManager != nil {
		deps.QuotaRepo = d.SessionManager.QuotaRepo
	}
	return deps
}

// revokeOAuthSessionTokens は sid (LoginSession.id) に紐づく OAuth のトークンを
// family/client を横断して失効させる。
func revokeOAuthSessionTokens(d httpdeps.Deps, c *echo.Context, sid string) error {
	return d.SessionTokens.RevokeTokensBySid(c.Request().Context(), sid)
}

// requireAuthenticatedSession は認証済み (pending でない) セッションの sub と sessionID を
// 返す。sessionID は "現在のセッション" の判定と revoke_others の除外に使う。
func requireAuthenticatedSession(d httpdeps.Deps, c *echo.Context) (sub, sessionID string, err error) {
	authn, err := d.ResolveAuthentication(c)
	if err != nil {
		return "", "", err
	}
	if authn == nil || authn.AuthenticationPending {
		return "", "", support.ErrAdminAuthenticationRequired
	}
	return authn.UserID, authn.SessionID, nil
}

func HandleListAccountSessions(d httpdeps.Deps, c *echo.Context) error {
	sub, sessionID, err := requireAuthenticatedSession(d, c)
	if err != nil {
		return contract.RefuseAccount(c, err, contract.ListMySessions{})
	}
	views, err := sessionusecases.ListSessions(c.Request().Context(), sessionStore(d), sub, sessionID, time.Now().UTC())
	if err != nil {
		return err
	}
	sessions := make([]accountSessionResponse, len(views))
	for i, view := range views {
		sessions[i] = toAccountSessionResponse(view)
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"sessions": sessions})
}

func HandleRevokeAccountSession(d httpdeps.Deps, c *echo.Context) error {
	r := contract.RevokeMySession{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	sub, _, err := requireAuthenticatedSession(d, c)
	if err != nil {
		return contract.RefuseAccount(c, err, r)
	}
	targetSessionID := c.Param("id")
	err = sessionusecases.RevokeOwnSession(
		c.Request().Context(), accountSessionDeps(d), sub, targetSessionID, time.Now().UTC(),
	)
	switch {
	case errors.Is(err, sessionusecases.ErrSessionNotFound):
		return r.Status404(c, httpdeps.ProblemSessionNotFound)
	case err != nil:
		return err
	}
	if err := revokeOAuthSessionTokens(d, c, targetSessionID); err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

type adminSessionResponse struct {
	ID         string    `json:"id"`
	UserID     string    `json:"user_id"`
	AMR        []string  `json:"amr"`
	ACR        string    `json:"acr"`
	StartedAt  time.Time `json:"started_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	ExpiresAt  time.Time `json:"expires_at"`
}

func toAdminSessionResponse(view sessionusecases.AdminSessionView) adminSessionResponse {
	amr := view.AMR
	if amr == nil {
		amr = []string{}
	}
	return adminSessionResponse{
		ID: view.ID, UserID: view.UserID, AMR: amr, ACR: view.ACR,
		StartedAt: view.StartedAt, LastSeenAt: view.LastSeenAt, ExpiresAt: view.ExpiresAt,
	}
}

// HandleAdminListSessions は admin が対象ユーザーの有効なセッションを一覧する
// (wi-28 T007, 決定9)。
func HandleAdminListSessions(d httpdeps.Deps, c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	views, err := sessionusecases.AdminListSessions(c.Request().Context(), sessionStore(d), c.Param("sub"), time.Now().UTC())
	if err != nil {
		return err
	}
	sessions := make([]adminSessionResponse, len(views))
	for i, view := range views {
		sessions[i] = toAdminSessionResponse(view)
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"sessions": sessions})
}

// HandleAdminRevokeSession は admin が対象ユーザーのセッション 1 件を失効する
// (wi-28 T007)。session revoke に続けて、同じ sid を共有する RefreshTokenRecord も
// family/client を横断して失効させる (T004 の RevokeTokensBySid を再利用)。
func HandleAdminRevokeSession(d httpdeps.Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	targetUserID := c.Param("sub")
	targetSessionID := c.Param("id")
	err = sessionusecases.AdminRevokeSession(
		c.Request().Context(), accountSessionDeps(d), actor.ID, targetUserID, targetSessionID, time.Now().UTC(),
	)
	switch {
	case errors.Is(err, sessionusecases.ErrSessionNotFound):
		return contract.RevokeSession{}.Status404(c, httpdeps.ProblemSessionNotFound)
	case err != nil:
		return err
	}
	if err := revokeOAuthSessionTokens(d, c, targetSessionID); err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.NoContent(http.StatusNoContent)
}

// HandleAdminRevokeAllSessions は admin が対象ユーザーの全セッションを失効する
// (wi-28 T007、"全セッションを終了" 操作)。RevokeOtherSessions と異なり操作者自身の
// セッションではないため除外対象は無い。
func HandleAdminRevokeAllSessions(d httpdeps.Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	targetUserID := c.Param("sub")
	revokedIDs, err := sessionusecases.AdminRevokeUserSessions(
		c.Request().Context(), accountSessionDeps(d), actor.ID, targetUserID, time.Now().UTC(),
	)
	if err != nil {
		return err
	}
	for _, revokedID := range revokedIDs {
		if err := revokeOAuthSessionTokens(d, c, revokedID); err != nil {
			return err
		}
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.NoContent(http.StatusNoContent)
}

func HandleRevokeOtherAccountSessions(d httpdeps.Deps, c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	// 他の全セッションの失効は高 sensitivity 操作。step-up 再認証を要求する。
	sub, sessionID, err := httpdeps.RequireStepUpSession(d, c)
	if err != nil {
		return httpdeps.RefuseWithoutStepUp(c, err, contract.RevokeMyOtherSessions{})
	}
	revokedIDs, err := sessionusecases.RevokeOtherSessions(
		c.Request().Context(), accountSessionDeps(d), sub, sessionID, time.Now().UTC(),
	)
	if err != nil {
		return err
	}
	for _, revokedID := range revokedIDs {
		if err := revokeOAuthSessionTokens(d, c, revokedID); err != nil {
			return err
		}
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.NoContent(http.StatusNoContent)
}
