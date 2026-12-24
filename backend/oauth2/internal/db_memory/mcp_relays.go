package db_memory

import (
	"context"

	"github.com/ambi/idmagic/backend/shared/kernel"
	sharedmem "github.com/ambi/idmagic/backend/shared/storage/db_memory"

	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
)

// McpRelayRepository は接続先と Gateway の保存先を同時にロックし、両方を保存するか、どちらも変えない。
type McpRelayRepository struct {
	servers  *McpResourceServerRepository
	gateways *McpGatewayRepository
}

func NewMcpRelayRepository(servers *McpResourceServerRepository, gateways *McpGatewayRepository) *McpRelayRepository {
	return &McpRelayRepository{servers: servers, gateways: gateways}
}

func (r *McpRelayRepository) Save(_ context.Context, registration oauthports.McpRelayRegistration) (bool, error) {
	r.servers.mu.Lock()
	defer r.servers.mu.Unlock()
	r.gateways.mu.Lock()
	defer r.gateways.mu.Unlock()
	g := registration.Gateway
	gatewayKey := sharedmem.ScopedKey(g.TenantID, g.ID, kernel.DefaultTenantID)
	if expected := registration.ExpectedUpdatedAt; expected != nil {
		if current := r.gateways.byID[gatewayKey]; current == nil || !current.UpdatedAt.Equal(*expected) {
			return false, nil
		}
	}
	for _, server := range registration.ResourceServers {
		if r.servers.byRes[sharedmem.ScopedKey(server.TenantID, server.Resource, kernel.DefaultTenantID)] != nil {
			return false, oauthports.ErrMcpGatewayBindingTaken
		}
	}
	if r.gateways.conflicts(g) {
		return false, oauthports.ErrMcpGatewayBindingTaken
	}
	for _, server := range registration.ResourceServers {
		cloned := cloneMcpResourceServer(server)
		r.servers.byID[sharedmem.ScopedKey(server.TenantID, server.ID, kernel.DefaultTenantID)] = cloned
		r.servers.byRes[sharedmem.ScopedKey(server.TenantID, server.Resource, kernel.DefaultTenantID)] = cloned
	}
	r.gateways.byID[gatewayKey] = cloneMcpGateway(g)
	return true, nil
}
