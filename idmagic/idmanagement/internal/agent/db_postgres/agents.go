package db_postgres

import (
	"context"
	"errors"
	"slices"
	"time"

	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// AgentRepository は Agent 集約と OAuth2Client 束縛を PostgreSQL に永続化
// する。すべての参照はテナント境界に閉じる。agent_credential_bindings は agents への
// ON DELETE CASCADE FK を持つため、DeleteAgent の cascade は DB 側でも保証される。
// クエリは sqlc 生成; Pool は DBTX を構造的に満たす。
type AgentRepository struct {
	Pool sharedpg.DB
	// RecordStopInTx は、Agent を止める変更と同じトランザクションで失効を記録する。失効の所有者を知らずに
	// 済むよう、組み立て地点が結ぶ。nil なら記録しない。
	RecordStopInTx func(ctx context.Context, tx pgx.Tx, event spec.DomainEvent) error
}

func (r *AgentRepository) recordStop(ctx context.Context, tx pgx.Tx, event spec.DomainEvent) error {
	if r.RecordStopInTx == nil {
		return nil
	}
	return r.RecordStopInTx(ctx, tx, event)
}

// recordStatusStop は、agent が無効化か緊急停止へ変わったときの失効を記録する。
func (r *AgentRepository) recordStatusStop(ctx context.Context, tx pgx.Tx, agent *agentdomain.Agent) error {
	at := func(changed *time.Time) time.Time {
		if changed != nil {
			return *changed
		}
		return agent.UpdatedAt
	}
	switch agent.Status {
	case idmdomain.AgentStatusDisabled:
		return r.recordStop(ctx, tx, &idmdomain.AgentDisabled{At: at(agent.DisabledAt), TenantID: agent.TenantID, AgentID: agent.ID})
	case idmdomain.AgentStatusKilled:
		return r.recordStop(ctx, tx, &idmdomain.AgentKilled{At: at(agent.KilledAt), TenantID: agent.TenantID, AgentID: agent.ID})
	case idmdomain.AgentStatusActive:
	}
	return nil
}

func timestamptzOrNil(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func textOrNil(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func uuidString(id pgtype.UUID) string {
	if !id.Valid {
		return ""
	}
	return id.String()
}

func agentFromRow(row *Agent) (*agentdomain.Agent, error) {
	a := &agentdomain.Agent{
		ID:           row.ID,
		TenantID:     row.TenantID,
		Name:         row.Name,
		Kind:         idmdomain.AgentKind(row.Kind),
		OwnerUserID:  uuidString(row.OwnerUserID),
		OwnerGroupID: uuidString(row.OwnerGroupID),
		Status:       idmdomain.AgentStatus(row.Status),
		CreatedAt:    row.CreatedAt,
		UpdatedAt:    row.UpdatedAt,
	}
	if row.Description.Valid {
		a.Description = &row.Description.String
	}
	if row.DisabledAt.Valid {
		disabledAt := row.DisabledAt.Time
		a.DisabledAt = &disabledAt
	}
	if row.KilledAt.Valid {
		killedAt := row.KilledAt.Time
		a.KilledAt = &killedAt
	}
	err := a.Validate()
	if !a.Kind.Valid() {
		err = &agentdomain.UnknownStoredKindError{AgentID: a.ID, Kind: a.Kind, Cause: err}
	}
	return a, err
}

func (r *AgentRepository) ListAll(ctx context.Context, tenantID string) ([]*agentdomain.Agent, error) {
	rows, err := New(r.Pool).ListAgentsByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]*agentdomain.Agent, 0, len(rows))
	for _, row := range rows {
		agent, err := agentFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, agent)
	}
	return out, nil
}

// ListPage implements ports.AgentRepository.ListPage: keyset
// pagination ordered by (name, id) ascending, strictly after the given
// keyset ("", "" for the first page).
func (r *AgentRepository) ListPage(ctx context.Context, tenantID, afterName, afterID string, limit int) ([]*agentdomain.Agent, error) {
	q := New(r.Pool)
	var rows []*Agent
	var err error
	if afterName == "" && afterID == "" {
		rows, err = q.ListAgentsByTenantPage(ctx, ListAgentsByTenantPageParams{
			TenantID:  tenantID,
			PageLimit: int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
		})
	} else {
		rows, err = q.ListAgentsByTenantPageAfter(ctx, ListAgentsByTenantPageAfterParams{
			TenantID:  tenantID,
			AfterName: afterName,
			AfterID:   afterID,
			PageLimit: int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
		})
	}
	if err != nil {
		return nil, err
	}
	out := make([]*agentdomain.Agent, 0, len(rows))
	for _, row := range rows {
		agent, err := agentFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, agent)
	}
	return out, nil
}

func (r *AgentRepository) ListPageBefore(ctx context.Context, tenantID, beforeName, beforeID string, limit int) ([]*agentdomain.Agent, error) {
	q := New(r.Pool)
	var rows []*Agent
	var err error
	if beforeName == "" && beforeID == "" {
		rows, err = q.ListAgentsByTenantPageEnd(ctx, ListAgentsByTenantPageEndParams{TenantID: tenantID, PageLimit: int32(limit)}) //nolint:gosec // caller clamps limit to a small positive bound
	} else {
		rows, err = q.ListAgentsByTenantPageBefore(ctx, ListAgentsByTenantPageBeforeParams{
			TenantID: tenantID, BeforeName: beforeName, BeforeID: beforeID,
			PageLimit: int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
		})
	}
	if err != nil {
		return nil, err
	}
	slices.Reverse(rows)
	out := make([]*agentdomain.Agent, 0, len(rows))
	for _, row := range rows {
		agent, err := agentFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, agent)
	}
	return out, nil
}

func (r *AgentRepository) Count(ctx context.Context, tenantID string) (int64, error) {
	return New(r.Pool).CountAgentsByTenant(ctx, tenantID)
}

func (r *AgentRepository) FindByID(ctx context.Context, tenantID, id string) (*agentdomain.Agent, error) {
	// 確認の要求は本文の値を渡すので、UUID でない値は存在しない Agent と同じに扱う。
	if !sharedpg.IsUUIDText(id) {
		return nil, nil
	}
	row, err := New(r.Pool).FindAgentByID(ctx, FindAgentByIDParams{TenantID: tenantID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return agentFromRow(row)
}

func (r *AgentRepository) Create(ctx context.Context, agent *agentdomain.Agent) error {
	row, err := agentRow(agent)
	if err != nil {
		return err
	}
	return New(r.Pool).CreateAgent(ctx, row)
}

// Update は行を FOR UPDATE で固定して読み直し、change を当てて同じトランザクションで保存する。
// 固定はトランザクションの終わりまで続くので、その間の別の書き込みは確定を待つ。change が Agent を止めたら、
// 失効の記録も同じトランザクションで確定する。
func (r *AgentRepository) Update(
	ctx context.Context, tenantID, id string, change agentports.AgentChange,
) (*agentdomain.Agent, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row, err := New(tx).FindAgentByIDForUpdate(ctx, FindAgentByIDForUpdateParams{TenantID: tenantID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	agent, err := agentFromRow(row)
	if err != nil {
		return nil, err
	}
	before := agent.Status
	changed, err := change(agent)
	if err != nil {
		return nil, err
	}
	if !changed {
		return agent, nil
	}
	updated, err := agentRow(agent)
	if err != nil {
		return nil, err
	}
	if err := New(tx).UpdateAgent(ctx, UpdateAgentParams{
		TenantID: tenantID, ID: id, Name: updated.Name, NameKey: updated.NameKey, Description: updated.Description, Kind: updated.Kind,
		OwnerUserID: updated.OwnerUserID, OwnerGroupID: updated.OwnerGroupID, Status: updated.Status,
		UpdatedAt: updated.UpdatedAt, DisabledAt: updated.DisabledAt, KilledAt: updated.KilledAt,
	}); err != nil {
		return nil, err
	}
	if agent.Status != before {
		if err := r.recordStatusStop(ctx, tx, agent); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return agent, nil
}

// agentRow は、検査した Agent を保存の形にする。
func agentRow(agent *agentdomain.Agent) (CreateAgentParams, error) {
	if err := agent.Validate(); err != nil {
		return CreateAgentParams{}, err
	}
	var owners [2]pgtype.UUID
	for i, id := range []string{agent.OwnerUserID, agent.OwnerGroupID} {
		if id == "" {
			continue
		}
		if err := owners[i].Scan(id); err != nil {
			return CreateAgentParams{}, err
		}
	}
	return CreateAgentParams{
		ID:           agent.ID,
		TenantID:     agent.TenantID,
		Name:         agent.Name,
		NameKey:      idmdomain.NameKey(agent.Name),
		Description:  textOrNil(agent.Description),
		Kind:         string(agent.Kind),
		OwnerUserID:  owners[0],
		OwnerGroupID: owners[1],
		Status:       string(agent.Status),
		CreatedAt:    agent.CreatedAt,
		UpdatedAt:    agent.UpdatedAt,
		DisabledAt:   timestamptzOrNil(agent.DisabledAt),
		KilledAt:     timestamptzOrNil(agent.KilledAt),
	}, nil
}

func (r *AgentRepository) Delete(ctx context.Context, tenantID, id string) error {
	return New(r.Pool).DeleteAgent(ctx, DeleteAgentParams{TenantID: tenantID, ID: id})
}

func (r *AgentRepository) ListBindings(ctx context.Context, tenantID, agentID string) ([]*agentdomain.AgentCredentialBinding, error) {
	rows, err := New(r.Pool).ListAgentBindingsByAgent(ctx, ListAgentBindingsByAgentParams{
		TenantID: tenantID, AgentID: agentID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]*agentdomain.AgentCredentialBinding, 0, len(rows))
	for _, row := range rows {
		binding := &agentdomain.AgentCredentialBinding{AgentID: row.AgentID, ClientID: row.ClientID, CreatedAt: row.CreatedAt}
		if err := binding.Validate(); err != nil {
			return nil, err
		}
		out = append(out, binding)
	}
	return out, nil
}

func (r *AgentRepository) AddBinding(ctx context.Context, binding *agentdomain.AgentCredentialBinding) (bool, error) {
	if err := binding.Validate(); err != nil {
		return false, err
	}
	n, err := New(r.Pool).AddAgentBinding(ctx, AddAgentBindingParams{
		AgentID: binding.AgentID, ClientID: binding.ClientID, CreatedAt: binding.CreatedAt,
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (r *AgentRepository) RemoveBinding(ctx context.Context, tenantID, agentID, clientID string) (bool, error) {
	n, err := New(r.Pool).RemoveAgentBinding(ctx, RemoveAgentBindingParams{
		TenantID: tenantID, AgentID: agentID, ClientID: clientID,
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (r *AgentRepository) RevokeBinding(ctx context.Context, tenantID, agentID, clientID string, at time.Time) (bool, error) {
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (bool, error) {
		removed, err := New(tx).RemoveAgentBinding(ctx, RemoveAgentBindingParams{TenantID: tenantID, AgentID: agentID, ClientID: clientID})
		if err != nil || removed == 0 {
			return false, err
		}
		return true, r.recordStop(ctx, tx, &idmdomain.AgentCredentialUnbound{At: at, TenantID: tenantID, AgentID: agentID, ClientID: clientID})
	})
}

func (r *AgentRepository) FindByClientID(ctx context.Context, tenantID, clientID string) (*agentdomain.Agent, error) {
	// client_id の列は TEXT である。URL の client_id もあるので、UUID の形かどうかで絞り込まない。
	row, err := New(r.Pool).FindAgentByClientID(ctx, FindAgentByClientIDParams{TenantID: tenantID, ClientID: clientID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return agentFromRow(row)
}
