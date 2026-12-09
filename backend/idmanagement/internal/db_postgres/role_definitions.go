package db_postgres

import (
	"context"
	"errors"
	"time"

	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	idmports "github.com/ambi/idmagic/backend/idmanagement/internal/ports"
	sharedpg "github.com/ambi/idmagic/backend/shared/storage/db_postgres"

	"github.com/jackc/pgx/v5"
)

// RoleDefinitionRepository は role_definitions を所有する PostgreSQL のアダプターである。
type RoleDefinitionRepository struct{ Pool sharedpg.DB }

var _ idmports.RoleDefinitionRepository = (*RoleDefinitionRepository)(nil)

func (r *RoleDefinitionRepository) List(ctx context.Context, tenantID string) ([]idmdomain.RoleDefinition, error) {
	rows, err := New(r.Pool).ListRoleDefinitions(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	return roleDefinitionsFromRows(rows), nil
}

// Create はテナントの行をロックして同じテナントの作成を直列にし、ロックの中で読んだ定義に
// check を当ててから挿入する。件数と大文字と小文字を区別しない衝突は一意制約では表せない。
func (r *RoleDefinitionRepository) Create(ctx context.Context, def idmdomain.RoleDefinition, check func([]idmdomain.RoleDefinition) error) error {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // rollback after commit is a no-op
	q := New(tx)
	if _, err := q.LockTenantForRoleDefinitions(ctx, def.TenantID); err != nil {
		return err
	}
	rows, err := q.ListRoleDefinitions(ctx, def.TenantID)
	if err != nil {
		return err
	}
	if err := check(roleDefinitionsFromRows(rows)); err != nil {
		return err
	}
	if err := q.InsertRoleDefinition(ctx, InsertRoleDefinitionParams{
		ID: def.ID, TenantID: def.TenantID, Name: def.Name, Description: def.Description,
		CreatedAt: def.CreatedAt, UpdatedAt: def.UpdatedAt,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *RoleDefinitionRepository) UpdateDescription(ctx context.Context, tenantID, id, description string, now time.Time) (*idmdomain.RoleDefinition, error) {
	row, err := New(r.Pool).UpdateRoleDefinitionDescription(ctx, UpdateRoleDefinitionDescriptionParams{
		TenantID: tenantID, ID: id, Description: description, UpdatedAt: now,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, idmports.ErrRoleDefinitionNotFound
	}
	if err != nil {
		return nil, err
	}
	def := roleDefinitionFromRow(row)
	return &def, nil
}

func (r *RoleDefinitionRepository) Delete(ctx context.Context, tenantID, id string) error {
	deleted, err := New(r.Pool).DeleteRoleDefinition(ctx, DeleteRoleDefinitionParams{TenantID: tenantID, ID: id})
	if err != nil {
		return err
	}
	if deleted == 0 {
		return idmports.ErrRoleDefinitionNotFound
	}
	return nil
}

func roleDefinitionsFromRows(rows []*RoleDefinition) []idmdomain.RoleDefinition {
	out := make([]idmdomain.RoleDefinition, len(rows))
	for i, row := range rows {
		out[i] = roleDefinitionFromRow(row)
	}
	return out
}

func roleDefinitionFromRow(row *RoleDefinition) idmdomain.RoleDefinition {
	return idmdomain.RoleDefinition{
		ID: row.ID, TenantID: row.TenantID, Name: row.Name, Description: row.Description,
		CreatedAt: row.CreatedAt.UTC(), UpdatedAt: row.UpdatedAt.UTC(),
	}
}
