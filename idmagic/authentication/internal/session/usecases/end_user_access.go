package usecases

import (
	"context"
	"time"

	trusteddeviceusecases "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/usecases"
	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// AdminEndUserAccess は、侵害された User の認証結果をすべて捨てる (REQ-AUTHENTICATION-050)。
// suspectSessionID のセッションは、第二要素を待っていて有効なセッションの一覧に出なくても終わらせる。
//
// revokeTokens はセッションに結び付いたトークンを失効させる。各セッションの失効の前後で二度呼ぶ。
// 失効したセッションは一覧から消えるので、後だけに呼ぶと、その呼び出しに失敗したときのやり直しが
// 対象を見つけられない。前だけに呼ぶと、失効までの間に発行されたトークンが残る。
func AdminEndUserAccess(
	ctx context.Context, deps SessionDeps, revokeTokens func(ctx context.Context, sessionID string) error,
	actorUserID, targetUserID, suspectSessionID string, now time.Time,
) error {
	if err := trusteddeviceusecases.RequireRevoker(deps.TrustedDevices); err != nil {
		return err
	}
	end := func(sessionID string, session *sessiondomain.LoginSession, all bool) error {
		if err := revokeTokens(ctx, sessionID); err != nil {
			return err
		}
		if session == nil {
			return nil
		}
		if err := endSession(ctx, deps, session, actorUserID, spec.SessionEndAdminRevoke, all, now); err != nil {
			return err
		}
		return revokeTokens(ctx, sessionID)
	}

	// 保持期間の掃除で消えたセッションは nil になり、トークンだけを失効させる。
	suspect, err := deps.Store.FindOwned(ctx, suspectSessionID, targetUserID)
	if err != nil {
		return err
	}
	if err := end(suspectSessionID, suspect, false); err != nil {
		return err
	}
	// 一覧は一度に返す件数に上限があるので、有効なセッションがなくなるまで繰り返す。
	for {
		sessions, err := deps.Store.ListBySub(ctx, targetUserID, now)
		if err != nil {
			return err
		}
		if len(sessions) == 0 {
			return revokeDevicesOnSessionRevoke(ctx, deps, targetUserID, now)
		}
		for _, session := range sessions {
			if err := end(session.ID, session, true); err != nil {
				return err
			}
		}
	}
}
