package db_postgres

import (
	"context"
	"encoding/json"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"

	"github.com/jackc/pgx/v5"
)

// ReceivedSecurityEventRepository は inbound SET の受理記録 を PostgreSQL に
// 永続化する。replay 検知は UNIQUE (stream_id, set_jti) と ON CONFLICT DO NOTHING で
// 二重挿入を fail-closed に防ぐ (ExistsByJTI と合わせた事前・事後の二重チェック)。
type ReceivedSecurityEventRepository struct{ Pool sharedpg.DB }

func (r *ReceivedSecurityEventRepository) ExistsByJTI(ctx context.Context, tenantID, streamID, setJTI string) (bool, error) {
	return New(r.Pool).ExistsReceivedSecurityEventByJTI(ctx, ExistsReceivedSecurityEventByJTIParams{
		TenantID: tenantID, StreamID: streamID, SetJti: setJTI,
	})
}

// Record は、失効へ反映する記録なら、主体の失効エポックも同じトランザクションで進める。記録だけが残ると、
// 送信側の再送を重複として拒み、失効を反映できなくなる。
func (r *ReceivedSecurityEventRepository) Record(ctx context.Context, e *ssdomain.ReceivedSecurityEvent) (bool, error) {
	if err := e.Validate(); err != nil {
		return false, err
	}
	subjectJSON, err := json.Marshal(e.Subject)
	if err != nil {
		return false, err
	}
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (bool, error) {
		recorded, err := New(tx).RecordReceivedSecurityEvent(ctx, RecordReceivedSecurityEventParams{
			ID: e.ID, TenantID: e.TenantID, StreamID: e.StreamID, SetJti: e.SetJTI,
			EventType: string(e.EventType), Subject: subjectJSON,
			VerificationResult: string(e.VerificationResult), ReceivedAt: e.ReceivedAt,
			ReflectedAt: timestamptzOrNilPtr(e.ReflectedAt),
		})
		if err != nil || recorded == 0 {
			return false, err
		}
		if e.ReflectedAt == nil {
			return true, nil
		}
		return true, reflectInTx(ctx, tx, e)
	})
}

func reflectInTx(ctx context.Context, tx pgx.Tx, e *ssdomain.ReceivedSecurityEvent) error {
	db := sharedpg.BindTransaction(tx)
	if e.Subject.SubjectType == ssdomain.SsfSubjectTypeUser {
		return (&UserRevocationEpochRepository{Pool: db}).Record(ctx, ssdomain.UserRevocationEpoch{
			UserID: e.Subject.PrincipalID, TenantID: e.TenantID, Epoch: *e.ReflectedAt,
			Reason: ssdomain.RevocationReasonInboundSecurityEvent, AdvancedAt: *e.ReflectedAt, SourceEventID: &e.ID,
		})
	}
	return (&AgentRevocationEpochRepository{Pool: db}).Record(ctx, ssdomain.AgentRevocationEpoch{
		AgentID: e.Subject.PrincipalID, TenantID: e.TenantID, Epoch: *e.ReflectedAt,
		Reason: ssdomain.RevocationReasonInboundSecurityEvent, AdvancedAt: *e.ReflectedAt, SourceEventID: &e.ID,
	})
}
