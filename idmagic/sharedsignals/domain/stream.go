package domain

import (
	"slices"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// SsfStream は tenant が登録する SSF stream の共通メタデータ。direction ごとに
// SsfTransmitterConfig または SsfReceiverConfig が 1 対 1 で付随する。
type SsfStream struct {
	ID         string
	TenantID   string
	Direction  SsfStreamDirection
	EventTypes []CaepEventType
	Status     SsfStreamStatus
	CreatedAt  time.Time
	UpdatedAt  *time.Time
	// AuditEventTypes は送信側のストリームが配送する監査イベントの種類である。空は購読しない。
	AuditEventTypes []string
	// StatusChangedBy と StatusReason は状態の最後の変更の記録である。保存先の ChangeStatus だけが Status とともに更新する。
	StatusChangedBy SsfStreamStatusActor
	StatusReason    string
	// ClientID は受信側が作ったストリームの所有者である。管理者が登録したストリームでは空になる。
	ClientID string
	// EventsRequested は受信側が要求した種類の URI をそのまま持つ。
	EventsRequested []string
	Description     string
	// LastVerificationAt は検証の要求の間隔の判定に使う。ReserveVerification だけが更新する。
	LastVerificationAt *time.Time
	// ConsecutiveFailures と FirstFailureAt は自動停止の判定に使う。配送の結果だけが更新する。
	ConsecutiveFailures int
	FirstFailureAt      *time.Time
}

// Validate は構造的妥当性 (docs/modules/sharedsignals/ SsfStream) を検証する:
// event_types と audit_event_types の少なくとも一方は非空で、event_types の各要素は
// CaepEventType として有効でなければならない。
func (s SsfStream) Validate() error {
	if err := spec.All(
		spec.Required("ID", s.ID),
		spec.Required("TenantID", s.TenantID),
		spec.Required("Direction", s.Direction, spec.Must(SsfStreamDirection.Valid, "ssf stream direction is not in enum")),
		spec.Required("Status", s.Status, spec.Must(SsfStreamStatus.Valid, "ssf stream status is not in enum")),
		spec.Required("CreatedAt", s.CreatedAt),
	); err != nil {
		return err
	}
	if len(s.EventTypes) == 0 && len(s.AuditEventTypes) == 0 {
		return errEmptyEventTypes
	}
	for _, t := range s.EventTypes {
		if !t.Valid() || (s.Direction == SsfStreamDirectionReceive && t.IsRISC()) {
			return errInvalidEventType
		}
	}
	return nil
}

// IsEnabled は SsfStream が配送/受理に使える状態かを返す (SsfStreamLifecycle)。
func (s SsfStream) IsEnabled() bool {
	return s.Status == SsfStreamStatusEnabled
}

// KeepsDeliveries は、このストリーム宛ての新しい配送を作るかを返す。一時停止の間は作って保持する。
func (s SsfStream) KeepsDeliveries() bool {
	return s.Direction == SsfStreamDirectionTransmit && s.Status != SsfStreamStatusDisabled
}

// HeldByAdministrator は、受信側が動かせない停止かを返す (REQ-SHAREDSIGNALS-024)。
func (s SsfStream) HeldByAdministrator() bool {
	return s.Status == SsfStreamStatusDisabled && s.StatusChangedBy == SsfStreamStatusActorAdmin
}

// 受信側がストリームを扱うスコープ。ScopeManage は ScopeRead を含む。
const (
	ScopeRead   = "ssf.read"
	ScopeManage = "ssf.manage"
)

// StatusChange はストリームの状態の変更の要求である。
type StatusChange struct {
	Status SsfStreamStatus
	Actor  SsfStreamStatusActor
	Reason string
	At     time.Time
}

// StatusChangeResult は状態の変更の結果である。Applied が偽なら、管理者の停止がストリームを守った。
type StatusChangeResult struct {
	Previous SsfStreamStatus
	Applied  bool
}

// Subscribes は指定した CAEP イベント種別を本 stream が対象としているかを返す。
func (s SsfStream) Subscribes(t CaepEventType) bool {
	return slices.Contains(s.EventTypes, t)
}

// InboundReflection は受信した SET を受信側のストリームへどう反映するかである（REQ-SHAREDSIGNALS-019）。
type InboundReflection int

const (
	// InboundReflectionIgnore は jti、主体、記録を扱わずに受理する。
	InboundReflectionIgnore InboundReflection = iota
	// InboundReflectionRecord は主体を解決して受理を記録し、失効させない。
	InboundReflectionRecord
	// InboundReflectionRevoke は主体を解決して受理を記録し、失効させる。
	InboundReflectionRevoke
)

func (r InboundReflection) String() string {
	switch r {
	case InboundReflectionRecord:
		return "record"
	case InboundReflectionRevoke:
		return "revoke"
	default:
		return "ignore"
	}
}

// InboundReflectionFor は受信側のストリームが t の SET をどう反映するかを返す。
// 失効を意味するのは session-revoked だけである。credential-change は資格情報の作成も取り消しも
// 送信側の日常の操作として届くので、change_type によらず記録にとどめる。
func (s SsfStream) InboundReflectionFor(t CaepEventType) InboundReflection {
	switch {
	case !t.Valid() || !s.Subscribes(t):
		return InboundReflectionIgnore
	case t == CaepEventTypeSessionRevoked:
		return InboundReflectionRevoke
	default:
		return InboundReflectionRecord
	}
}

// NewSsfStreamID は不変の SsfStream 識別子 (UUID v4) を生成する。
func NewSsfStreamID() (string, error) {
	return spec.NewUUIDv4()
}
