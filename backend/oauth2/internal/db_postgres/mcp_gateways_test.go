package db_postgres_test

import (
	"context"
	"errors"
	"testing"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthpg "github.com/ambi/idmagic/backend/oauth2/internal/db_postgres"
	"github.com/ambi/idmagic/backend/oauth2/internal/testing_contract"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
)

func TestMcpGatewayContract(t *testing.T) {
	db := pgtest.Require(t)
	testing_contract.RunMcpGatewayContract(t, &oauthpg.McpGatewayRepository{Pool: db}, &oauthpg.McpResourceServerRepository{Pool: db},
		testing_contract.McpGatewayFixture{TenantID: seedTenant(t, db).ID, NewID: func() string { return newUUID(t) }, Now: testClock()})
}

func TestMcpRelayContract(t *testing.T) {
	db := pgtest.Require(t)
	testing_contract.RunMcpRelayContract(t, &oauthpg.McpRelayRepository{Pool: db}, &oauthpg.McpGatewayRepository{Pool: db}, &oauthpg.McpResourceServerRepository{Pool: db},
		testing_contract.McpGatewayFixture{TenantID: seedTenant(t, db).ID, NewID: func() string { return newUUID(t) }, Now: testClock()})
}

//spec:covers REQ-OAUTH2-128: Gateway の上流が参照する接続先の削除を、参照の制約で拒否する。
func TestMcpResourceServerDeleteInUse(t *testing.T) {
	db := pgtest.Require(t)
	ctx := context.Background()
	tenantID, now := seedTenant(t, db).ID, testClock()
	servers := &oauthpg.McpResourceServerRepository{Pool: db}
	gateways := &oauthpg.McpGatewayRepository{Pool: db}
	server := &oauthdomain.McpResourceServer{
		TenantID: tenantID, ID: newUUID(t), Resource: "https://files.example/mcp", Name: "Files", Scopes: []string{},
		State: oauthdomain.McpResourceServerActive, CreatedAt: now, UpdatedAt: now,
	}
	if err := servers.Save(ctx, server); err != nil {
		t.Fatal(err)
	}
	gateway := &oauthdomain.McpGateway{
		TenantID: tenantID, ID: newUUID(t), Name: "Gateway", Hosting: oauthdomain.McpGatewaySelfHosted, ClientID: "client-" + newUUID(t),
		Upstreams: []oauthdomain.McpGatewayUpstream{{Path: "files", ResourceServerID: server.ID}}, CreatedAt: now, UpdatedAt: now,
	}
	if err := gateways.Create(ctx, gateway); err != nil {
		t.Fatal(err)
	}
	if err := servers.Delete(ctx, tenantID, server.ID); !errors.Is(err, oauthports.ErrMcpResourceServerInUse) {
		t.Fatalf("Delete in use = %v", err)
	}
	if got, err := servers.FindByID(ctx, tenantID, server.ID); err != nil || got == nil {
		t.Fatalf("deleted in-use server: (%+v, %v)", got, err)
	}
	if err := gateways.Delete(ctx, tenantID, gateway.ID); err != nil {
		t.Fatal(err)
	}
	if err := servers.Delete(ctx, tenantID, server.ID); err != nil {
		t.Fatalf("Delete after gateway removal = %v", err)
	}
}
