package db_memory

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	idmports "github.com/ambi/idmagic/backend/idmanagement/internal/ports"
)

// RoleDefinitionRepository はテナントのロールの定義をメモリに保存する。
type RoleDefinitionRepository struct {
	mu   sync.Mutex
	defs map[string]idmdomain.RoleDefinition // ID ごと
}

var _ idmports.RoleDefinitionRepository = (*RoleDefinitionRepository)(nil)

func NewRoleDefinitionRepository() *RoleDefinitionRepository {
	return &RoleDefinitionRepository{defs: map[string]idmdomain.RoleDefinition{}}
}

func (r *RoleDefinitionRepository) List(_ context.Context, tenantID string) ([]idmdomain.RoleDefinition, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.listLocked(tenantID), nil
}

func (r *RoleDefinitionRepository) listLocked(tenantID string) []idmdomain.RoleDefinition {
	out := []idmdomain.RoleDefinition{}
	for _, def := range r.defs {
		if def.TenantID == tenantID {
			out = append(out, def)
		}
	}
	slices.SortFunc(out, func(a, b idmdomain.RoleDefinition) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// Create はリポジトリ全体のロックの中で check を当てるので、並行した作成は直列になる。
func (r *RoleDefinitionRepository) Create(_ context.Context, def idmdomain.RoleDefinition, check func([]idmdomain.RoleDefinition) error) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := check(r.listLocked(def.TenantID)); err != nil {
		return err
	}
	r.defs[def.ID] = def
	return nil
}

func (r *RoleDefinitionRepository) UpdateDescription(_ context.Context, tenantID, id, description string, now time.Time) (*idmdomain.RoleDefinition, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	def, ok := r.defs[id]
	if !ok || def.TenantID != tenantID {
		return nil, idmports.ErrRoleDefinitionNotFound
	}
	def.Description = description
	def.UpdatedAt = now
	r.defs[id] = def
	return &def, nil
}

func (r *RoleDefinitionRepository) Delete(_ context.Context, tenantID, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	def, ok := r.defs[id]
	if !ok || def.TenantID != tenantID {
		return idmports.ErrRoleDefinitionNotFound
	}
	delete(r.defs, id)
	return nil
}
