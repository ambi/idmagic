package domain

import (
	"errors"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/spec"
)

var errDeliveryContent = errors.New("sharedsignals: a delivery carries exactly one kind of content")

// SecurityEventDelivery は外部の受信側への SET の配送である (SecurityEventDeliveryLifecycle)。
// 署名前の内容だけを持ち、SET は試行のたびに署名する。SetJTI と CreatedAt を jti と iat に使うので、
// 何度送っても同じ SET になる。
type SecurityEventDelivery struct {
	ID            string
	TenantID      string
	StreamID      string
	SetJTI        string
	Status        SecurityEventDeliveryStatus
	AttemptCount  int
	NextAttemptAt *time.Time
	LastError     *string
	CreatedAt     time.Time
	DeliveredAt   *time.Time
	// 次の四つのうち、ちょうど一つが配送の内容である。
	Event        *CaepEvent
	AuditEvent   *AuditSetEvent
	Verification *VerificationEvent
	StreamUpdate *StreamUpdatedEvent
}

// NewSecurityEventDelivery は、内容を持たない pending の配送を作る。呼び出し側が内容を一つ設定する。
func NewSecurityEventDelivery(tenantID, streamID string, now time.Time) (*SecurityEventDelivery, error) {
	id, err := NewSecurityEventDeliveryID()
	if err != nil {
		return nil, err
	}
	jti, err := spec.NewUUIDv4()
	if err != nil {
		return nil, err
	}
	return &SecurityEventDelivery{
		ID: id, TenantID: tenantID, StreamID: streamID, SetJTI: jti,
		Status: SecurityEventDeliveryStatusPending, CreatedAt: now,
	}, nil
}

func (d SecurityEventDelivery) Validate() error {
	if err := spec.All(
		spec.Required("ID", d.ID),
		spec.Required("TenantID", d.TenantID),
		spec.Required("StreamID", d.StreamID),
		spec.Required("SetJTI", d.SetJTI),
		spec.Required("Status", d.Status,
			spec.Must(SecurityEventDeliveryStatus.Valid, "security event delivery status is not in enum")),
		spec.Optional("AttemptCount", d.AttemptCount, spec.AtLeast(0)),
		spec.Required("CreatedAt", d.CreatedAt),
	); err != nil {
		return err
	}
	contents := 0
	for _, present := range []bool{d.Event != nil, d.AuditEvent != nil, d.Verification != nil, d.StreamUpdate != nil} {
		if present {
			contents++
		}
	}
	if contents != 1 {
		return errDeliveryContent
	}
	if d.Event != nil {
		return d.Event.Validate()
	}
	if d.StreamUpdate != nil {
		return d.StreamUpdate.Validate()
	}
	return nil
}

// SentWhileStopped は、停止中のストリームにも送る配送かを返す (REQ-SHAREDSIGNALS-027)。
func (d SecurityEventDelivery) SentWhileStopped() bool { return d.StreamUpdate != nil }

// IsSettled は worker の試行の対象でない状態 (delivered / dead_letter) かを返す。
// dead_letter は管理者のやり直しで pending へ戻るので、終端状態ではない。
func (d SecurityEventDelivery) IsSettled() bool {
	return d.Status == SecurityEventDeliveryStatusDelivered || d.Status == SecurityEventDeliveryStatusDeadLetter
}

// NewSecurityEventDeliveryID は不変の SecurityEventDelivery 識別子 (UUID v4) を生成する。
func NewSecurityEventDeliveryID() (string, error) {
	return spec.NewUUIDv4()
}
