package db_memory

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ambi/idmagic/backend/shared/kernel"
	sharedmem "github.com/ambi/idmagic/backend/shared/storage/db_memory"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
)

// McpResourceServerRepository

type McpResourceServerRepository struct {
	mu    sync.RWMutex
	byID  map[string]*oauthdomain.McpResourceServer // key: sharedmem.TenantKey(tenant_id, resource_server_id)
	byRes map[string]*oauthdomain.McpResourceServer // key: sharedmem.TenantKey(tenant_id, resource)
}

func NewMcpResourceServerRepository() *McpResourceServerRepository {
	return &McpResourceServerRepository{
		byID:  map[string]*oauthdomain.McpResourceServer{},
		byRes: map[string]*oauthdomain.McpResourceServer{},
	}
}

// Seed は起動時のサンプル登録投入に使う (テスト・デモ用)。
func (r *McpResourceServerRepository) Seed(m *oauthdomain.McpResourceServer) {
	_ = r.Save(context.Background(), m)
}

func cloneMcpResourceServer(m *oauthdomain.McpResourceServer) *oauthdomain.McpResourceServer {
	cloned := *m
	cloned.ScopeHints = oauthdomain.CloneScopeHints(m.ScopeHints)
	cloned.Scopes = slices.Clone(m.Scopes)
	if m.Hosting != nil {
		hosting := *m.Hosting
		hosting.AllowedOrigins = slices.Clone(m.Hosting.AllowedOrigins)
		cloned.Hosting = &hosting
	}
	if m.Downstream != nil {
		downstream := *m.Downstream
		downstream.Scopes = slices.Clone(m.Downstream.Scopes)
		cloned.Downstream = &downstream
	}
	cloned.AIApplicationIDs = slices.Clone(m.AIApplicationIDs)
	cloned.AccessRules = slices.Clone(m.AccessRules)
	for i := range cloned.AccessRules {
		rule := &cloned.AccessRules[i]
		rule.Scopes = slices.Clone(rule.Scopes)
		rule.Limits = slices.Clone(rule.Limits)
		for j := range rule.Limits {
			rule.Limits[j].By = slices.Clone(rule.Limits[j].By)
		}
		if rule.Tool != nil {
			tool := *rule.Tool
			tool.Impact = rule.Tool.Impact.Clone()
			rule.Tool = &tool
		}
		if rule.Condition != nil {
			condition := *rule.Condition
			rule.Condition = &condition
		}
	}
	return &cloned
}

func (r *McpResourceServerRepository) ListAll(_ context.Context, tenantID string) ([]*oauthdomain.McpResourceServer, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*oauthdomain.McpResourceServer, 0)
	for _, m := range r.byID {
		if m.TenantID == tenantID {
			out = append(out, cloneMcpResourceServer(m))
		}
	}
	slices.SortFunc(out, func(a, b *oauthdomain.McpResourceServer) int { return strings.Compare(a.Resource, b.Resource) })
	return out, nil
}

func (r *McpResourceServerRepository) FindByID(_ context.Context, tenantID, resourceServerID string) (*oauthdomain.McpResourceServer, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	m := r.byID[sharedmem.ScopedKey(tenantID, resourceServerID, kernel.DefaultTenantID)]
	if m == nil {
		return nil, nil
	}
	return cloneMcpResourceServer(m), nil
}

func (r *McpResourceServerRepository) FindByResource(_ context.Context, tenantID, resource string) (*oauthdomain.McpResourceServer, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	m := r.byRes[sharedmem.ScopedKey(tenantID, resource, kernel.DefaultTenantID)]
	if m == nil {
		return nil, nil
	}
	return cloneMcpResourceServer(m), nil
}

func (r *McpResourceServerRepository) FindByClientID(_ context.Context, tenantID, clientID string) (*oauthdomain.McpResourceServer, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, m := range r.byID {
		if m.TenantID == tenantID && clientID != "" && m.ClientID == clientID {
			return cloneMcpResourceServer(m), nil
		}
	}
	return nil, nil
}

func (r *McpResourceServerRepository) Save(_ context.Context, m *oauthdomain.McpResourceServer) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	sharedmem.DefaultScope(&m.TenantID, kernel.DefaultTenantID)
	cloned := cloneMcpResourceServer(m)
	r.byID[sharedmem.ScopedKey(m.TenantID, m.ID, kernel.DefaultTenantID)] = cloned
	r.byRes[sharedmem.ScopedKey(m.TenantID, m.Resource, kernel.DefaultTenantID)] = cloned
	return nil
}

func (r *McpResourceServerRepository) SaveIfUnchanged(_ context.Context, m *oauthdomain.McpResourceServer, expectedUpdatedAt time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := sharedmem.ScopedKey(m.TenantID, m.ID, kernel.DefaultTenantID)
	current := r.byID[key]
	if current == nil || !current.UpdatedAt.Equal(expectedUpdatedAt) {
		return false, nil
	}
	cloned := cloneMcpResourceServer(m)
	r.byID[key] = cloned
	r.byRes[sharedmem.ScopedKey(m.TenantID, m.Resource, kernel.DefaultTenantID)] = cloned
	return true, nil
}

func (r *McpResourceServerRepository) Delete(_ context.Context, tenantID, resourceServerID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := sharedmem.ScopedKey(tenantID, resourceServerID, kernel.DefaultTenantID)
	m := r.byID[key]
	if m == nil {
		return nil
	}
	delete(r.byID, key)
	delete(r.byRes, sharedmem.ScopedKey(tenantID, m.Resource, kernel.DefaultTenantID))
	return nil
}
