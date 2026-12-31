package usecases

import (
	"context"
	"time"

	trusteddeviceusecases "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/usecases"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// AdminEndUserAccess は、侵害された User の認証結果をすべて捨てる (REQ-AUTHENTICATION-050)。
// suspectSessionID のセッションは、第二要素を待っていて有効なセッションの一覧に出なくても終わらせる。
func AdminEndUserAccess(
	ctx context.Context, deps SessionDeps, actorUserID, targetUserID, suspectSessionID string, now time.Time,
) error {
	if err := trusteddeviceusecases.RequireRevoker(deps.TrustedDevices); err != nil {
		return err
	}
	if err := revokeUserAccess(ctx, deps, actorUserID, targetUserID, now); err != nil {
		return err
	}
	suspect, err := deps.Store.FindOwned(ctx, suspectSessionID, targetUserID)
	if err != nil {
		return err
	}
	if suspect == nil {
		// 保持期間の掃除で消えたセッションでも、発行したトークンは残り得るので失効させる。
		if _, err := deps.Store.Revoke(ctx, suspectSessionID, spec.SessionEndAdminRevoke, now); err != nil {
			return err
		}
	} else if err := endSession(ctx, deps, suspect, actorUserID, spec.SessionEndAdminRevoke, false, now); err != nil {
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
			if err := endSession(ctx, deps, session, actorUserID, spec.SessionEndAdminRevoke, true, now); err != nil {
				return err
			}
		}
	}
}
