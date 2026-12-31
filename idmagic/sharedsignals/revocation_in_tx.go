package sharedsignals

import (
	"context"
	"fmt"
	"time"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	"github.com/ambi/idmagic/idmagic/sharedsignals/internal/db_postgres"

	"github.com/jackc/pgx/v5"
)

// RecordStopInTx は、IdManagement が User か Agent を止める変更と同じトランザクションで、その主体の失効エポックを
// 進める。外部への伝播は、確定の後に同じ時刻のイベントを受けた反応器が行う。
func RecordStopInTx(ctx context.Context, tx pgx.Tx, event spec.DomainEvent) error {
	switch e := event.(type) {
	case *idmdomain.UserDisabled:
		return recordUserRevocationInTx(ctx, tx, ssdomain.UserRevocation{TenantID: e.TenantID, UserID: e.TargetUserID, Reason: ssdomain.RevocationReasonUserDisabled, At: e.At})
	case *idmdomain.UserSoftDeleted:
		return recordUserRevocationInTx(ctx, tx, ssdomain.UserRevocation{TenantID: e.TenantID, UserID: e.TargetUserID, Reason: ssdomain.RevocationReasonUserSoftDeleted, At: e.At})
	case *idmdomain.AgentDisabled:
		return recordAgentRevocationInTx(ctx, tx, ssdomain.AgentRevocationEpoch{TenantID: e.TenantID, AgentID: e.AgentID, Reason: ssdomain.RevocationReasonAgentDisabled, Epoch: e.At, AdvancedAt: e.At})
	case *idmdomain.AgentKilled:
		return recordAgentRevocationInTx(ctx, tx, ssdomain.AgentRevocationEpoch{TenantID: e.TenantID, AgentID: e.AgentID, Reason: ssdomain.RevocationReasonAgentKilled, Epoch: e.At, AdvancedAt: e.At})
	case *idmdomain.AgentCredentialUnbound:
		return recordAgentRevocationInTx(ctx, tx, ssdomain.AgentRevocationEpoch{TenantID: e.TenantID, AgentID: e.AgentID, Reason: ssdomain.RevocationReasonAgentCredentialUnbound, Epoch: e.At, AdvancedAt: e.At})
	}
	return fmt.Errorf("sharedsignals: %T does not stop a user or an agent", event)
}

// RecordPasswordChangeInTx は、パスワードを変えた User の失効エポックを、変更と同じトランザクションで進める。
func RecordPasswordChangeInTx(ctx context.Context, tx pgx.Tx, tenantID, userID string, at time.Time) error {
	return recordUserRevocationInTx(ctx, tx, ssdomain.UserRevocation{TenantID: tenantID, UserID: userID, Reason: ssdomain.RevocationReasonPasswordChanged, At: at})
}

func recordUserRevocationInTx(ctx context.Context, tx pgx.Tx, revocation ssdomain.UserRevocation) error {
	return (&db_postgres.UserRevocationEpochRepository{Pool: sharedpg.BindTransaction(tx)}).Record(ctx, ssdomain.UserRevocationEpoch{
		UserID: revocation.UserID, TenantID: revocation.TenantID, Epoch: revocation.At, Reason: revocation.Reason,
		AdvancedAt: revocation.At, SourceEventID: revocation.SourceEventID,
	})
}

func recordAgentRevocationInTx(ctx context.Context, tx pgx.Tx, epoch ssdomain.AgentRevocationEpoch) error {
	return (&db_postgres.AgentRevocationEpochRepository{Pool: sharedpg.BindTransaction(tx)}).Record(ctx, epoch)
}
