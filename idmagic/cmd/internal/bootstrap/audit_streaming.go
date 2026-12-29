package bootstrap

import (
	"context"

	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/sharedsignals"
	"github.com/jackc/pgx/v5"
)

func auditCapture(rec *auditports.AuditEventRecord) sharedsignals.AuditCapture {
	return sharedsignals.AuditCapture{EventID: rec.ID, EventType: rec.Type, TenantID: rec.TenantID, OccurredAt: rec.OccurredAt, Payload: rec.Payload}
}

// captureAuditRecordInTx は監査の記録と同じ Tx で SSF の配送を作る。Audit と SharedSignals は
// 互いを import せず、ここで結ぶ。
func captureAuditRecordInTx(ctx context.Context, tx pgx.Tx, rec *auditports.AuditEventRecord) error {
	return sharedsignals.CaptureAuditEventInTx(ctx, tx, auditCapture(rec), clock.Now())
}
