package bootstrap

import (
	"context"
	"fmt"
	"time"

	auditusecases "github.com/ambi/idmagic/backend/audit"
	auditports "github.com/ambi/idmagic/backend/audit/ports"
	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	"github.com/ambi/idmagic/backend/shared/logging"
	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/sharedsignals"
	ssdomain "github.com/ambi/idmagic/backend/sharedsignals/domain"
	"github.com/ambi/idmagic/backend/tenancy"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// AuditFailureMetrics は本文や識別子を指標へ渡さず、失敗した段階だけを記録する。
type AuditFailureMetrics interface {
	RecordAuditFailure(stage string)
}

// NewAuditEventRecord は Audit が持つ変換をそのまま使う。
func NewAuditEventRecord(e spec.DomainEvent) (*auditports.AuditEventRecord, error) {
	return auditusecases.NewEventRecord(e)
}

// NewEmitFunc builds the shared "write DomainEvent to EventSink, then mirror it
// into AuditEventRepo" closure (audit.DomainEventsAreAuditedRegardlessOfProcess
// invariant). Every process that executes admin/user-facing use cases
// (idmagic, idmagic-worker, ...) must wire its use case Emit dependency through
// this helper, so audit coverage doesn't depend on which process happens to run
// the use case.
func (d *Dependencies) NewEmitFunc(logger logging.Logger) func(spec.DomainEvent) {
	var emit func(spec.DomainEvent)
	emit = func(event spec.DomainEvent) {
		eventCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := d.OAuth2.EventSink.Emit(eventCtx, event); err != nil {
			logger.Error(eventCtx, "event sink emit failed", "error", err)
		}
		d.projectAccountLifecycle(eventCtx, logger, event)
		// アカウントのセキュリティ通知は同じ配信点から購読する。監査への
		// 書き込みと同じワイヤ表現を見るので、通知の対象は emit 済みの事実に一致する。
		// 送信自体は切り離して走るため、この呼び出しは SMTP を待たない。
		d.dispatchSecurityNotification(logger, emit, event)
		if err := d.Audit.ObserveExportJob(eventCtx, d.Jobs.Repo, event, emit); err != nil {
			logger.Error(eventCtx, "audit export lifecycle observation failed", "error", err)
		}
		if d.Audit.AuditEventRepo == nil {
			return
		}
		rec, err := NewAuditEventRecord(event)
		if err != nil {
			if d.AuditFailures != nil {
				d.AuditFailures.RecordAuditFailure("conversion")
			}
			logger.Error(eventCtx, "audit event conversion failed; record may be missing",
				"error", err, "audit_stage", "conversion", "event_type", event.EventType(), "occurred_at", event.OccurredAt())
			return
		}
		appendCtx := eventCtx
		if rec.TenantID != "" {
			appendCtx = tenantports.WithTenantID(eventCtx, rec.TenantID)
		}
		if err := d.Audit.AuditEventRepo.Append(appendCtx, rec); err != nil {
			if d.AuditFailures != nil {
				d.AuditFailures.RecordAuditFailure("append")
			}
			logger.Error(appendCtx, "audit event append failed; record may be missing",
				"error", err, "audit_stage", "append", "event_type", rec.Type, "occurred_at", rec.OccurredAt,
				"tenant_id", rec.TenantID, "audit_event_id", rec.ID)
		}
	}
	return emit
}

// projectAccountLifecycle は、利用者の無効化、有効化、削除を RISC のイベントとして購読者へ送る。MCP Gateway は
// このイベントで外部サービスの接続を止める。
func (d *Dependencies) projectAccountLifecycle(ctx context.Context, logger logging.Logger, event spec.DomainEvent) {
	if d.SharedSignals.StreamRepo == nil {
		return
	}
	var tenantID, userID string
	var kind ssdomain.CaepEventType
	switch e := event.(type) {
	case *idmdomain.UserDisabled:
		tenantID, userID, kind = e.TenantID, e.TargetUserID, ssdomain.RiscEventTypeAccountDisabled
	case *idmdomain.UserSoftDeleted:
		tenantID, userID, kind = e.TenantID, e.TargetUserID, ssdomain.RiscEventTypeAccountDisabled
	case *idmdomain.UserEnabled:
		tenantID, userID, kind = e.TenantID, e.TargetUserID, ssdomain.RiscEventTypeAccountEnabled
	case *idmdomain.UserRestored:
		tenantID, userID, kind = e.TenantID, e.TargetUserID, ssdomain.RiscEventTypeAccountEnabled
	case *idmdomain.UserDeleted:
		tenantID, userID, kind = e.TenantID, e.TargetUserID, ssdomain.RiscEventTypeAccountPurged
	default:
		return
	}
	if err := d.SharedSignals.ProjectAccountLifecycle(ctx, tenantID, userID, kind, event.OccurredAt()); err != nil {
		logger.Error(ctx, "RISC event projection failed", "error", err)
	}
}

// SecurityEventDeliverySources は、SET の配送が試行のたびに引く、署名鍵、テナントの発行者、クライアントの許可を結ぶ。
func (d *Dependencies) SecurityEventDeliverySources() sharedsignals.DeliverySources {
	return sharedsignals.DeliverySources{Keys: d.SigningKeys.KeyStore, Issuer: d.tenantIssuer, ClientScopes: d.OAuth2.RegisteredClientScopes}
}

// tenantIssuer はテナントの正規の発行者を返す。
func (d *Dependencies) tenantIssuer(ctx context.Context, tenantID string) (string, error) {
	tenant, err := d.Tenancy.TenantRepo.FindByID(ctx, tenantID)
	if err != nil {
		return "", err
	}
	if tenant == nil {
		return "", fmt.Errorf("tenant %s does not exist", tenantID)
	}
	issuer, _ := tenancy.CanonicalLocation(tenant, d.Issuer, d.TenantBaseDomain)
	return issuer, nil
}
