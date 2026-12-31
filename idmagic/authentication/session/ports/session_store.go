package ports

import (
	"context"
	"time"

	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// SessionStore persists domain.LoginSession. PostgreSQL is the single source
// of truth: Find and ListBySub only return active
// sessions so authentication resolution stays fail-closed, and Revoke
// tombstones a session instead of deleting it.
type SessionStore interface {
	// Create は新しいセッションを保存する。同じ ID の行があれば失敗し、その行を変えない。
	Create(ctx context.Context, s *sessiondomain.LoginSession) error

	// Update は、now で有効なセッションの行を固定して読み直し、change をその最新の値に当てて
	// 保存し、change を当てたセッションを返す。change が false を返すと保存しない。
	// 失効か期限切れか不在なら change を呼ばずに nil を返す。
	// サインインのリスクと失効は書かない。
	Update(ctx context.Context, sessionID string, now time.Time, change SessionChange) (*sessiondomain.LoginSession, error)

	// Find resolves a session that is unrevoked and unexpired at now for
	// authentication. A nil result must be treated as unauthenticated.
	Find(ctx context.Context, sessionID string, now time.Time) (*sessiondomain.LoginSession, error)

	// FindOwned resolves a session regardless of revoked/expired state,
	// scoped to its owner (userID). Returns nil if no such session exists
	// for that owner. Used by self-service revoke to distinguish "no such
	// session" from "already revoked" without leaking other users' sessions.
	FindOwned(ctx context.Context, sessionID, userID string) (*sessiondomain.LoginSession, error)

	// Revoke は、理由が SessionEndReason.WithdrawsTokens なら、セッションで発行したトークンも一緒に失効させ、
	// 片方だけの失効を確定しない。セッションが失効済みか掃除済みでも、トークンは失効させる。
	//
	// Revoke idempotently tombstones a session: the first call records
	// revoked_at / revoke_reason, later calls (with any reason) are a no-op.
	// revoked は、この呼び出しが未失効のセッションを失効させたときだけ true になる。
	// 並行の失効のうち一つだけが true を受け取るので、終了の作用を一度に限れる。
	Revoke(ctx context.Context, sessionID string, reason spec.SessionEndReason, now time.Time) (revoked bool, err error)

	// CountActive は tenantID の有効な (未失効かつ now で期限内の) セッションの件数を返す。
	// 第二要素や登録を待つセッションも含む。active_sessions の使用量の再集計に使う。
	CountActive(ctx context.Context, tenantID string, now time.Time) (int64, error)

	// Touch coarsely records that a session was used for an authentication
	// decision, at domain.LoginSessionTouchInterval granularity.
	Touch(ctx context.Context, sessionID string, now time.Time) error

	// ListBySub は対象 sub の、now で有効な (未失効・未期限切れ) LoginSession を新しい順ですべて返す。
	// self / admin のセッション一覧に使う。
	ListBySub(ctx context.Context, sub string, now time.Time) ([]*sessiondomain.LoginSession, error)

	// NextToRevoke は、一括の失効が次に終わらせる sub の有効なセッションを、保存先が決める件数まで返す。
	// keepSessionID のセッションは含めない。空なら何も除かない。返したものを失効させて呼び直し、
	// 空が返れば、終わらせるセッションは残っていない。
	NextToRevoke(ctx context.Context, sub, keepSessionID string, now time.Time) ([]*sessiondomain.LoginSession, error)

	// DeleteAllForSub は anonymize cascade から呼ばれる。
	// 対象 sub の LoginSession をすべて物理削除する (tombstone ではなく erasure)。
	DeleteAllForSub(ctx context.Context, sub string) error

	// DeleteExpiredBatch は expires_at が cutoff より前の行を最大 limit 件まで物理削除し、
	// 削除件数を返す。housekeeping cleanup に使う。
	DeleteExpiredBatch(ctx context.Context, cutoff time.Time, limit int) (int, error)
}

// SessionChange は、Update が最新のセッションに当てる変更である。false を返すと保存しない。
// 行を固定している間に呼ばれるので、外部の作用を起こさない。
type SessionChange func(session *sessiondomain.LoginSession) (bool, error)
