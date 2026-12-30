package db_postgres

import (
	"context"
	"encoding/json"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
)

// SecurityEventDeliveryRepository は SecurityEventDelivery (outbound SET outbox)
// を PostgreSQL に永続化する。set_payload には署名前の内容を JSON で埋め込み、監査の内容だけは
// audit_event の列に置く。
type SecurityEventDeliveryRepository struct{ Pool sharedpg.DB }

// deliveryPayload は set_payload の形である。stream_update の有無は、停止中に送るかを SQL が判定するのに使う。
type deliveryPayload struct {
	Event        *ssdomain.CaepEvent          `json:"event,omitempty"`
	Verification *ssdomain.VerificationEvent  `json:"verification,omitempty"`
	StreamUpdate *ssdomain.StreamUpdatedEvent `json:"stream_update,omitempty"`
}

func deliveryFromRow(row *SecurityEventDelivery) (*ssdomain.SecurityEventDelivery, error) {
	var payload deliveryPayload
	if err := json.Unmarshal(row.SetPayload, &payload); err != nil {
		return nil, err
	}
	var auditEvent *ssdomain.AuditSetEvent
	if len(row.AuditEvent) > 0 {
		auditEvent = &ssdomain.AuditSetEvent{}
		if err := json.Unmarshal(row.AuditEvent, auditEvent); err != nil {
			return nil, err
		}
	}
	delivery := &ssdomain.SecurityEventDelivery{
		ID: row.ID, TenantID: row.TenantID, StreamID: row.StreamID, SetJTI: row.SetJti,
		Event: payload.Event, Verification: payload.Verification, StreamUpdate: payload.StreamUpdate,
		Status:       ssdomain.SecurityEventDeliveryStatus(row.Status),
		AttemptCount: int(row.AttemptCount), NextAttemptAt: timestamptzPtrOrNil(row.NextAttemptAt),
		LastError: textPtrOrNil(row.LastError), CreatedAt: row.CreatedAt,
		DeliveredAt: timestamptzPtrOrNil(row.DeliveredAt), AuditEvent: auditEvent,
	}
	return delivery, delivery.Validate()
}

func (r *SecurityEventDeliveryRepository) ListByStream(ctx context.Context, tenantID, streamID string) ([]*ssdomain.SecurityEventDelivery, error) {
	if !sharedpg.IsUUIDText(streamID) {
		return nil, nil
	}
	rows, err := New(r.Pool).ListSecurityEventDeliveriesByStream(ctx, ListSecurityEventDeliveriesByStreamParams{TenantID: tenantID, StreamID: streamID})
	if err != nil {
		return nil, err
	}
	out := make([]*ssdomain.SecurityEventDelivery, 0, len(rows))
	for _, row := range rows {
		d, err := deliveryFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

func (r *SecurityEventDeliveryRepository) RedeliverDeadLettered(ctx context.Context, tenantID, streamID string) ([]*ssdomain.SecurityEventDelivery, error) {
	if !sharedpg.IsUUIDText(streamID) {
		return nil, nil
	}
	rows, err := New(r.Pool).RedeliverDeadLetteredSecurityEventDeliveries(ctx, RedeliverDeadLetteredSecurityEventDeliveriesParams{TenantID: tenantID, StreamID: streamID})
	if err != nil {
		return nil, err
	}
	out := make([]*ssdomain.SecurityEventDelivery, 0, len(rows))
	for _, row := range rows {
		d, err := deliveryFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

func (r *SecurityEventDeliveryRepository) Create(ctx context.Context, d *ssdomain.SecurityEventDelivery) error {
	if err := d.Validate(); err != nil {
		return err
	}
	payload, err := json.Marshal(deliveryPayload{Event: d.Event, Verification: d.Verification, StreamUpdate: d.StreamUpdate})
	if err != nil {
		return err
	}
	return New(r.Pool).CreateSecurityEventDelivery(ctx, CreateSecurityEventDeliveryParams{
		ID: d.ID, TenantID: d.TenantID, StreamID: d.StreamID, SetJti: d.SetJTI, SetPayload: payload,
		Status: string(d.Status), AttemptCount: int32(d.AttemptCount), //nolint:gosec // G115: bounded by max_delivery_attempts
		NextAttemptAt: timestamptzOrNilPtr(d.NextAttemptAt), LastError: textOrNilPtr(d.LastError),
		CreatedAt: d.CreatedAt, DeliveredAt: timestamptzOrNilPtr(d.DeliveredAt),
	})
}

func (r *SecurityEventDeliveryRepository) SaveAttempt(ctx context.Context, d *ssdomain.SecurityEventDelivery) (bool, error) {
	if err := d.Validate(); err != nil {
		return false, err
	}
	saved, err := New(r.Pool).SaveSecurityEventDeliveryAttempt(ctx, SaveSecurityEventDeliveryAttemptParams{
		ID: d.ID, TenantID: d.TenantID, Status: string(d.Status), AttemptCount: int32(d.AttemptCount), //nolint:gosec // G115: bounded by max_delivery_attempts
		NextAttemptAt: timestamptzOrNilPtr(d.NextAttemptAt), LastError: textOrNilPtr(d.LastError), DeliveredAt: timestamptzOrNilPtr(d.DeliveredAt),
	})
	return saved > 0, err
}
