// Package ports は SharedSignals モジュールの repository/adapter インターフェースを所有する。
package ports

import (
	"context"
	"time"

	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
)

// AgentRevocationEpochRepository は Agent ごとの revocation epoch を永続化する。
// Agent が未失効の場合 FindByAgent は (nil, nil) を返す。
type AgentRevocationEpochRepository interface {
	FindByAgent(ctx context.Context, tenantID, agentID string) (*ssdomain.AgentRevocationEpoch, error)
	// Advance は epoch を fail-closed に前進させる。既存 epoch が存在し、それより後の
	// 時刻でなければ ErrEpochNotAdvancing を返し既存値を保持する (単調増加保証)。
	Advance(ctx context.Context, epoch ssdomain.AgentRevocationEpoch) error
}

// UserRevocationEpochRepository は User ごとの revocation epoch を永続化する。
// User が未失効の場合 FindByUser は (nil, nil) を返す。
type UserRevocationEpochRepository interface {
	FindByUser(ctx context.Context, tenantID, userID string) (*ssdomain.UserRevocationEpoch, error)
	// Advance は AgentRevocationEpochRepository.Advance と同じ単調増加を保証する。
	Advance(ctx context.Context, epoch ssdomain.UserRevocationEpoch) error
}

// SsfStreamRepository は SsfStream を永続化する。
type SsfStreamRepository interface {
	ListAll(ctx context.Context, tenantID string) ([]*ssdomain.SsfStream, error)
	FindByID(ctx context.Context, tenantID, id string) (*ssdomain.SsfStream, error)
	// Create は登録と設定の変更を書く。既存のストリームでは、状態とその記録、連続の失敗、検証の時刻を変えない。
	// 同じクライアントのストリームがすでにあれば ErrClientStreamExists を返す。
	Create(ctx context.Context, stream *ssdomain.SsfStream) error
	// CreateTransmitter と CreateReceiver は、Create と同じ規則で書くストリームと、その設定を一緒に保存する。
	// どちらかを保存できなければ、両方とも残さない。
	CreateTransmitter(ctx context.Context, stream *ssdomain.SsfStream, config *ssdomain.SsfTransmitterConfig) error
	CreateReceiver(ctx context.Context, stream *ssdomain.SsfStream, config *ssdomain.SsfReceiverConfig) error
	// Update は行を固定して読み直したストリームに change を当て、購読する種類、監査の種類、要求された種類、
	// 説明、更新の時刻だけを書く。ストリームがなければ change を呼ばず nil を返す。
	Update(ctx context.Context, tenantID, id string, change func(*ssdomain.SsfStream) error) (*ssdomain.SsfStream, error)
	// Delete は設定と配送も連鎖して消し、この呼び出しがストリームを削除したかを返す。
	Delete(ctx context.Context, tenantID, id string) (bool, error)
	// DeleteUnlessHeld は、管理者が止めたストリームを残して削除し、削除したかを返す。
	DeleteUnlessHeld(ctx context.Context, tenantID, id string) (bool, error)
	// ChangeStatus は状態と、それに伴う配送の行を不可分に変える。disabled への変更は未送信の配送を
	// Stream Updated Event を除いて捨て、enabled への変更は連続の失敗を消して保持した配送の待ち時間をなくす。
	// 管理者が止めたストリームは、管理者だけが変えられる。ストリームがなければ nil を返す。
	ChangeStatus(ctx context.Context, tenantID, id string, change ssdomain.StatusChange) (*ssdomain.StatusChangeResult, error)
	// ReserveVerification は、前の検証から interval が過ぎていれば now を記録して true を返す。
	ReserveVerification(ctx context.Context, tenantID, id string, now time.Time, interval time.Duration) (bool, error)
	// RecordDeliveryFailure は連続の失敗を数え、閾値で enabled から paused にしたときに true を返す。
	RecordDeliveryFailure(ctx context.Context, tenantID, id string, now time.Time) (bool, error)
	// RecordDeliverySuccess は連続の失敗の記録を消す。
	RecordDeliverySuccess(ctx context.Context, tenantID, id string) error
}

// SsfTransmitterConfigRepository は SsfTransmitterConfig を永続化する (stream_id に 1 対 1)。
type SsfTransmitterConfigRepository interface {
	FindByStream(ctx context.Context, tenantID, streamID string) (*ssdomain.SsfTransmitterConfig, error)
	// Create は、ストリームに設定がすでにあれば失敗し、その設定を変えない。
	Create(ctx context.Context, tenantID string, config *ssdomain.SsfTransmitterConfig) error
	// Update は行を固定して読み直した設定に change を当てて書く。設定がなければ change を呼ばず nil を返す。
	Update(ctx context.Context, tenantID, streamID string, change func(*ssdomain.SsfTransmitterConfig) error) (*ssdomain.SsfTransmitterConfig, error)
}

// SsfReceiverConfigRepository は SsfReceiverConfig を永続化する (stream_id に 1 対 1)。
type SsfReceiverConfigRepository interface {
	FindByStream(ctx context.Context, tenantID, streamID string) (*ssdomain.SsfReceiverConfig, error)
	// Create は、ストリームに設定がすでにあれば失敗し、その設定を変えない。
	Create(ctx context.Context, tenantID string, config *ssdomain.SsfReceiverConfig) error
}

// SecurityEventDeliveryRepository は outbound SET 配送 (outbox) を永続化する。
type SecurityEventDeliveryRepository interface {
	ListByStream(ctx context.Context, tenantID, streamID string) ([]*ssdomain.SecurityEventDelivery, error)
	// ClaimDue は、停止中のストリームでは Stream Updated Event だけを選ぶ。next_attempt_at <= now の pending/failed 配送を、ストリームごとに perStream 件、
	// 全体で limit 件まで取得し、next_attempt_at を leaseUntil へ進める。並行した呼び出しは同じ行を返さない。
	ClaimDue(ctx context.Context, now, leaseUntil time.Time, perStream, limit int) ([]*ssdomain.SecurityEventDelivery, error)
	// Create は、同じ ID の配送があれば失敗し、その配送を変えない。
	Create(ctx context.Context, delivery *ssdomain.SecurityEventDelivery) error
	// SaveAttempt は、試行の結果を pending か failed の配送に書き、書いたかを返す。送信の間に捨てられた配送は
	// 作り直さず、別の試行が終わらせた配送は変えない。
	SaveAttempt(ctx context.Context, delivery *ssdomain.SecurityEventDelivery) (bool, error)
	// DiscardUndelivered は、ストリームの pending と failed の配送をすべて消す。
	DiscardUndelivered(ctx context.Context, tenantID, streamID string) error
	// PurgeCreatedBefore は before より前に作られた配送を、状態を問わず消す。
	PurgeCreatedBefore(ctx context.Context, before time.Time) (int64, error)
	// RedeliverDeadLettered は stream の dead_letter の配送を不可分に pending へ戻し、
	// 戻した配送を返す。並行した要求でも、各配送を戻すのは一方だけである。
	RedeliverDeadLettered(ctx context.Context, tenantID, streamID string) ([]*ssdomain.SecurityEventDelivery, error)
}

// ReceivedSecurityEventRepository は inbound SET の受理記録を永続化し、jti 重複を検知する。
type ReceivedSecurityEventRepository interface {
	// ExistsByJTI は同一 stream 内に同じ set_jti の受理記録が既にあるかを返す (replay 検知)。
	ExistsByJTI(ctx context.Context, tenantID, streamID, setJTI string) (bool, error)
	// Record は受理記録を書き、この呼び出しが書いたかを返す。同じストリームに同じ set_jti の記録があれば変えない。
	Record(ctx context.Context, event *ssdomain.ReceivedSecurityEvent) (bool, error)
}
