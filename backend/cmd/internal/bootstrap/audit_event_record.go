package bootstrap

import (
	"context"
	"fmt"
	"time"

	auditusecases "github.com/ambi/idmagic/backend/audit"
	auditports "github.com/ambi/idmagic/backend/audit/ports"
	"github.com/ambi/idmagic/backend/shared/logging"
	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/sharedsignals"
	ssdomain "github.com/ambi/idmagic/backend/sharedsignals/domain"
	"github.com/ambi/idmagic/backend/tenancy"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
	upstreamoauthmanaged "github.com/ambi/idmagic/backend/upstreamoauth/managed"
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
		d.observeUpstreamOAuthLifecycle(eventCtx, logger, event)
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

func (d *Dependencies) observeUpstreamOAuthLifecycle(ctx context.Context, logger logging.Logger, event spec.DomainEvent) {
	change, ok := upstreamoauthmanaged.IdentityChange(event)
	if !ok {
		return
	}
	if err := upstreamoauthmanaged.ApplyUserChange(ctx, d.UpstreamOAuth, change); err != nil {
		logger.Error(ctx, "upstream OAuth lifecycle failed", "error", err)
	}
	if d.SharedSignals.StreamRepo == nil {
		return
	}
	kind := ssdomain.RiscEventTypeAccountDisabled
	switch change.Status {
	case "active":
		kind = ssdomain.RiscEventTypeAccountEnabled
	case "purged":
		kind = ssdomain.RiscEventTypeAccountPurged
	}
	if err := d.SharedSignals.ProjectAccountLifecycle(ctx, change.TenantID, change.UserID, kind, change.At); err != nil {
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
