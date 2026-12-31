package db_postgres

import (
	"context"

	auditports "github.com/ambi/idmagic/idmagic/audit/ports"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/jackc/pgx/v5"
)

// UserImportRowCommitter persists the complete row write set and its safe
// audit record in one PostgreSQL transaction.
type UserImportRowCommitter struct {
	pool        sharedpg.DB
	quotasInTx  func(pgx.Tx) tenantports.QuotaRepository
	auditInTx   func(pgx.Tx) auditports.AuditEventWriter
	historyInTx func(pgx.Tx) userports.PasswordHistoryWriter
}

// NewUserImportCommitter は、quotasInTx が返す Tenancy の QuotaRepository で、
// 行と同じトランザクションの中でユーザーの使用量を加算する committer を返す。
func NewUserImportCommitter(pool sharedpg.DB, quotasInTx func(pgx.Tx) tenantports.QuotaRepository,
	auditInTx func(pgx.Tx) auditports.AuditEventWriter, historyInTx func(pgx.Tx) userports.PasswordHistoryWriter,
) UserImportRowCommitter {
	if pool == nil || quotasInTx == nil || auditInTx == nil || historyInTx == nil {
		panic("user import: requires a database and transactional quota, audit, and history writers")
	}
	return UserImportRowCommitter{pool: pool, quotasInTx: quotasInTx, auditInTx: auditInTx, historyInTx: historyInTx}
}

func (c UserImportRowCommitter) CommitUserImportRow(ctx context.Context, mutation userports.UserImportRowMutation) (*userdomain.User, error) {
	tx, err := c.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // commit path makes rollback a no-op
	stored := mutation.After
	if mutation.Before == nil {
		err = createUserInTx(ctx, tx, stored)
	} else {
		stored, err = updateUserInTx(ctx, tx, mutation.Before.ID, func(current *userdomain.User) (bool, error) {
			userdomain.ApplyImportedChanges(current, *mutation.Before, *mutation.After)
			return true, nil
		})
		if err == nil && stored == nil {
			err = userports.ErrImportTargetChanged
		}
	}
	if err != nil {
		return nil, err
	}
	// 使用量の行は最後に固定する。動的グループの規則の変更は、Group、使用量の順に固定する。
	if mutation.ConsumesUserQuota {
		if err := c.quotasInTx(tx).CheckAndIncrement(ctx, mutation.After.TenantID, tenancydomain.ResourceUsers, 1); err != nil {
			return nil, err
		}
	}
	if mutation.PasswordHistoryHash != "" {
		if err := c.historyInTx(tx).Add(ctx, mutation.After.ID, mutation.PasswordHistoryHash, mutation.Now); err != nil {
			return nil, err
		}
	}
	auditID, err := spec.NewUUIDv4()
	if err != nil {
		return nil, err
	}
	if err := c.auditInTx(tx).Append(ctx, auditports.AuditEventRecord{
		ID: auditID, TenantID: mutation.After.TenantID, Type: mutation.AuditEventType, OccurredAt: mutation.Now,
		Payload: map[string]any{"actorUserId": mutation.ActorUserID, "targetUserId": mutation.After.ID, "changedFields": mutation.Changed},
	}, mutation.After.ID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return stored, nil
}

var _ userports.UserImportRowCommitter = UserImportRowCommitter{}
