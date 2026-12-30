package db_postgres

import (
	"context"
	"errors"
	"time"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
	workloadports "github.com/ambi/idmagic/idmagic/workloadidentity/internal/ports"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// AgentWorkloadBindingRepository は AgentWorkloadBinding を PostgreSQL に
// 永続化する。クエリは sqlc 生成。
type AgentWorkloadBindingRepository struct{ Pool sharedpg.DB }

func bindingFromRow(row *AgentWorkloadBinding) (*workloaddomain.AgentWorkloadBinding, error) {
	b := &workloaddomain.AgentWorkloadBinding{
		ID: row.ID, TenantID: row.TenantID, TrustBundleID: row.TrustBundleID,
		SubjectPattern: row.SubjectPattern, AgentID: row.AgentID,
		Status:    workloaddomain.AgentWorkloadBindingStatus(row.Status),
		CreatedAt: row.CreatedAt, UpdatedAt: &row.UpdatedAt,
		DisabledAt: timestamptzPtrOrNil(row.DisabledAt),
	}
	return b, b.Validate()
}

func (r *AgentWorkloadBindingRepository) ListByTrustBundle(ctx context.Context, tenantID, trustBundleID string) ([]*workloaddomain.AgentWorkloadBinding, error) {
	if !sharedpg.IsUUIDText(trustBundleID) {
		return []*workloaddomain.AgentWorkloadBinding{}, nil
	}
	rows, err := New(r.Pool).ListAgentWorkloadBindingsByTrustBundle(ctx, ListAgentWorkloadBindingsByTrustBundleParams{
		TenantID: tenantID, TrustBundleID: trustBundleID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]*workloaddomain.AgentWorkloadBinding, 0, len(rows))
	for _, row := range rows {
		b, err := bindingFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

func (r *AgentWorkloadBindingRepository) FindByID(ctx context.Context, tenantID, id string) (*workloaddomain.AgentWorkloadBinding, error) {
	// UUID の形でない ID の行はない。
	if !sharedpg.IsUUIDText(id) {
		return nil, nil
	}
	row, err := New(r.Pool).FindAgentWorkloadBindingByID(ctx, FindAgentWorkloadBindingByIDParams{TenantID: tenantID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return bindingFromRow(row)
}

// bindingConflict は、同じ信頼設定の中の subject_pattern の重複を ErrBindingPatternConflict に写す。
func bindingConflict(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return workloadports.ErrBindingPatternConflict
	}
	return err
}

func (r *AgentWorkloadBindingRepository) Create(ctx context.Context, b *workloaddomain.AgentWorkloadBinding) error {
	if err := b.Validate(); err != nil {
		return err
	}
	return bindingConflict(New(r.Pool).CreateAgentWorkloadBinding(ctx, CreateAgentWorkloadBindingParams{
		ID: b.ID, TenantID: b.TenantID, TrustBundleID: b.TrustBundleID, SubjectPattern: b.SubjectPattern,
		AgentID: b.AgentID, Status: string(b.Status), CreatedAt: b.CreatedAt, UpdatedAt: updatedAtOr(b.UpdatedAt, b.CreatedAt),
		DisabledAt: timestamptzOrNilPtr(b.DisabledAt),
	}))
}

func (r *AgentWorkloadBindingRepository) Update(ctx context.Context, tenantID, id string, change workloadports.BindingChange) (*workloaddomain.AgentWorkloadBinding, error) {
	if !sharedpg.IsUUIDText(id) {
		return nil, nil
	}
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (*workloaddomain.AgentWorkloadBinding, error) {
		q := New(tx)
		key := LockAgentWorkloadBindingParams{TenantID: tenantID, ID: id}
		if _, err := q.LockAgentWorkloadBinding(ctx, key); errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
		row, err := q.FindAgentWorkloadBindingByID(ctx, FindAgentWorkloadBindingByIDParams(key))
		if err != nil {
			return nil, err
		}
		b, err := bindingFromRow(row)
		if err != nil {
			return nil, err
		}
		changed, err := change(b)
		if err != nil {
			return nil, err
		}
		if !changed {
			return b, nil
		}
		if err := b.Validate(); err != nil {
			return nil, err
		}
		if err := q.UpdateAgentWorkloadBinding(ctx, UpdateAgentWorkloadBindingParams{
			TenantID: tenantID, ID: id, SubjectPattern: b.SubjectPattern, AgentID: b.AgentID, Status: string(b.Status),
			UpdatedAt: updatedAtOr(b.UpdatedAt, b.CreatedAt), DisabledAt: timestamptzOrNilPtr(b.DisabledAt),
		}); err != nil {
			return nil, bindingConflict(err)
		}
		return b, nil
	})
}

func (r *AgentWorkloadBindingRepository) Delete(ctx context.Context, tenantID, id string) error {
	if !sharedpg.IsUUIDText(id) {
		return nil
	}
	return New(r.Pool).DeleteAgentWorkloadBinding(ctx, DeleteAgentWorkloadBindingParams{TenantID: tenantID, ID: id})
}

func (r *AgentWorkloadBindingRepository) UpdateMapping(ctx context.Context, tenantID, id string, pattern, agentID *string, at time.Time) (*workloaddomain.AgentWorkloadBinding, error) {
	// UUID の形でない ID の行はない。
	if !sharedpg.IsUUIDText(id) {
		return nil, nil
	}
	row, err := New(r.Pool).UpdateAgentWorkloadBindingMapping(ctx, UpdateAgentWorkloadBindingMappingParams{TenantID: tenantID, ID: id, SubjectPattern: textOrNilPtr(pattern), AgentID: textOrNilPtr(agentID), UpdatedAt: at})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return nil, workloadports.ErrBindingPatternConflict
	}
	if err != nil {
		return nil, err
	}
	return bindingFromRow(row)
}
