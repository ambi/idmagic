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
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
)

// McpGatewayRepository は Gateway の登録をメモリーに保持する。一意性の条件は PostgreSQL の制約と同じに確かめる。
type McpGatewayRepository struct {
	mu   sync.RWMutex
	byID map[string]*oauthdomain.McpGateway // key: sharedmem.ScopedKey(tenant_id, gateway_id)
}

func NewMcpGatewayRepository() *McpGatewayRepository {
	return &McpGatewayRepository{byID: map[string]*oauthdomain.McpGateway{}}
}

func cloneMcpGateway(g *oauthdomain.McpGateway) *oauthdomain.McpGateway {
	cloned := g.Clone()
	return &cloned
}

func (r *McpGatewayRepository) find(tenantID string, match func(*oauthdomain.McpGateway) bool) *oauthdomain.McpGateway {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, g := range r.byID {
		if g.TenantID == tenantID && match(g) {
			return cloneMcpGateway(g)
		}
	}
	return nil
}

func (r *McpGatewayRepository) ListAll(_ context.Context, tenantID string) ([]*oauthdomain.McpGateway, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*oauthdomain.McpGateway, 0)
	for _, g := range r.byID {
		if g.TenantID == tenantID {
			out = append(out, cloneMcpGateway(g))
		}
	}
	slices.SortFunc(out, func(a, b *oauthdomain.McpGateway) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out, nil
}

func (r *McpGatewayRepository) FindByID(_ context.Context, tenantID, gatewayID string) (*oauthdomain.McpGateway, error) {
	return r.find(tenantID, func(g *oauthdomain.McpGateway) bool { return g.ID == gatewayID }), nil
}

func (r *McpGatewayRepository) FindByClientID(_ context.Context, tenantID, clientID string) (*oauthdomain.McpGateway, error) {
	if clientID == "" {
		return nil, nil
	}
	return r.find(tenantID, func(g *oauthdomain.McpGateway) bool { return g.ClientID == clientID }), nil
}

func (r *McpGatewayRepository) FindManagedByPath(_ context.Context, tenantID, path string) (*oauthdomain.McpGateway, error) {
	return r.find(tenantID, func(g *oauthdomain.McpGateway) bool {
		return g.IsManaged() && slices.Contains(g.Paths(), path)
	}), nil
}

func (r *McpGatewayRepository) FindByResourceServer(_ context.Context, tenantID, resourceServerID string) (*oauthdomain.McpGateway, error) {
	return r.find(tenantID, func(g *oauthdomain.McpGateway) bool {
		return slices.Contains(g.ResourceServerIDs(), resourceServerID)
	}), nil
}

// conflicts は、ほかの Gateway が g の束縛のどれかを使っているかを返す。呼び出し元が書き込みのロックを持つ。
func (r *McpGatewayRepository) conflicts(g *oauthdomain.McpGateway) bool {
	ids := g.ResourceServerIDs()
	for _, other := range r.byID {
		if other.TenantID != g.TenantID || other.ID == g.ID {
			continue
		}
		if other.ClientID == g.ClientID || slices.ContainsFunc(other.ResourceServerIDs(), func(id string) bool { return slices.Contains(ids, id) }) {
			return true
		}
		if g.IsManaged() && other.IsManaged() && slices.ContainsFunc(other.Paths(), func(path string) bool { return slices.Contains(g.Paths(), path) }) {
			return true
		}
	}
	return false
}

func (r *McpGatewayRepository) Create(_ context.Context, g *oauthdomain.McpGateway) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	sharedmem.DefaultScope(&g.TenantID, kernel.DefaultTenantID)
	if r.conflicts(g) {
		return oauthports.ErrMcpGatewayBindingTaken
	}
	r.byID[sharedmem.ScopedKey(g.TenantID, g.ID, kernel.DefaultTenantID)] = cloneMcpGateway(g)
	return nil
}

func (r *McpGatewayRepository) UpdateIfUnchanged(_ context.Context, g *oauthdomain.McpGateway, expectedUpdatedAt time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := sharedmem.ScopedKey(g.TenantID, g.ID, kernel.DefaultTenantID)
	current := r.byID[key]
	if current == nil || !current.UpdatedAt.Equal(expectedUpdatedAt) {
		return false, nil
	}
	if r.conflicts(g) {
		return false, oauthports.ErrMcpGatewayBindingTaken
	}
	r.byID[key] = cloneMcpGateway(g)
	return true, nil
}

func (r *McpGatewayRepository) Delete(_ context.Context, tenantID, gatewayID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.byID, sharedmem.ScopedKey(tenantID, gatewayID, kernel.DefaultTenantID))
	return nil
}
