package ports

import (
	"context"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// UserAccessEnd は、管理者が User のアクセスを止めた操作である。
type UserAccessEnd struct {
	TenantID, UserID, ActorUserID string
	// Reason は、全セッションを終えるときの理由である。
	Reason spec.SessionEndReason
	At     time.Time
}

// RevokeUserAccess は、User の At より前に発行したトークンをすべて失効させる。要求のテナントに User が
// いなければ何もしない。失効の所有者は SharedSignals なので、組み立て地点が結ぶ。
//
// 管理者がアクセスを止める操作は、セッションや認証器を変える前にこれを呼ぶ。先に変えると、後の失効に
// 失敗したとき、やり直しが止める対象を見つけられない。同じ時刻のイベントが後から届いても、失効は一度だけ伝わる。
type RevokeUserAccess func(ctx context.Context, end UserAccessEnd) error

// Revoke は、失効を配線しないテストの nil を、何もしない失効として扱う。
func (r RevokeUserAccess) Revoke(ctx context.Context, end UserAccessEnd) error {
	if r == nil {
		return nil
	}
	return r(ctx, end)
}
