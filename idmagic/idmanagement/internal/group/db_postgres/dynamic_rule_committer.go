package db_postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/jackc/pgx/v5"
)

// DynamicRuleCommitter は、規則の変更と再評価のジョブを一つのトランザクションで確定する。
type DynamicRuleCommitter struct {
	pool          sharedpg.DB
	quotasInTx    func(pgx.Tx) tenantports.QuotaRepository
	enqueuersInTx func(pgx.Tx, tenantports.QuotaRepository, func(spec.DomainEvent)) jobsports.Enqueuer
	emit          func(spec.DomainEvent)
}

// NewDynamicRuleCommitter は、投入のイベントを確定の後に emit へ渡す DynamicRuleCommitter を返す。
func NewDynamicRuleCommitter(
	pool sharedpg.DB, quotasInTx func(pgx.Tx) tenantports.QuotaRepository,
	enqueuersInTx func(pgx.Tx, tenantports.QuotaRepository, func(spec.DomainEvent)) jobsports.Enqueuer,
	emit func(spec.DomainEvent),
) DynamicRuleCommitter {
	if pool == nil || quotasInTx == nil || enqueuersInTx == nil || emit == nil {
		panic("dynamic rule: requires a database, transactional quota and job factories, and an event sink")
	}
	return DynamicRuleCommitter{pool: pool, quotasInTx: quotasInTx, enqueuersInTx: enqueuersInTx, emit: emit}
}

func (c DynamicRuleCommitter) CommitDynamicRule(ctx context.Context, tenantID, groupID string, now time.Time, change groupports.DynamicRuleChange) (*groupdomain.DynamicGroupRule, error) {
	var held jobsports.HeldEvents
	rule, err := sharedpg.InTransaction(ctx, c.pool, func(tx pgx.Tx) (*groupdomain.DynamicGroupRule, error) {
		rule, err := (&GroupRepository{Pool: sharedpg.BindTransaction(tx)}).UpdateDynamicRule(ctx, tenantID, groupID, change)
		if err != nil || rule == nil || !rule.Enabled {
			return rule, err
		}
		return rule, enqueueReconcile(ctx, c.enqueuersInTx(tx, c.quotasInTx(tx), held.Hold), tenantID, groupID, rule.Version, now)
	})
	held.Release(err, c.emit)
	return rule, err
}

// enqueueReconcile は、規則の version の再評価を enqueuer へ投入する。
// レーン、既定値、重複排除と active_jobs の確認は Jobs の操作が担う。
func enqueueReconcile(ctx context.Context, enqueuer jobsports.Enqueuer, tenantID, groupID string, version int64, now time.Time) error {
	params, err := json.Marshal(map[string]any{"group_id": groupID, "rule_version": version})
	if err != nil {
		return err
	}
	dedupKey := fmt.Sprintf("dynamic-group:%s:v%d", groupID, version)
	_, err = enqueuer.Enqueue(ctx, jobsports.EnqueueInput{
		TenantID: tenantID, Kind: jobsdomain.KindDynamicGroupReconcile, Params: params, DedupKey: &dedupKey,
	}, now)
	return err
}

var _ groupports.DynamicRuleCommitter = DynamicRuleCommitter{}
