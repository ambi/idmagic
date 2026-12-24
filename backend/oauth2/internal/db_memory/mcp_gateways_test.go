package db_memory

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	"github.com/ambi/idmagic/backend/oauth2/internal/testing_contract"
)

func TestMcpGatewayContract(t *testing.T) {
	var next atomic.Int64
	testing_contract.RunMcpGatewayContract(t, NewMcpGatewayRepository(), NewMcpResourceServerRepository(), testing_contract.McpGatewayFixture{
		TenantID: "tenant-1",
		NewID:    func() string { return fmt.Sprintf("id-%d", next.Add(1)) },
		Now:      time.Now().UTC().Truncate(time.Microsecond),
	})
}

func TestMcpRelayContract(t *testing.T) {
	var next atomic.Int64
	servers, gateways := NewMcpResourceServerRepository(), NewMcpGatewayRepository()
	testing_contract.RunMcpRelayContract(t, NewMcpRelayRepository(servers, gateways), gateways, servers, testing_contract.McpGatewayFixture{
		TenantID: "tenant-1",
		NewID:    func() string { return fmt.Sprintf("id-%d", next.Add(1)) },
		Now:      time.Now().UTC().Truncate(time.Microsecond),
	})
}

//spec:covers REQ-OAUTH2-091: 上流の設定と許可 Origin を、保存後の入力や読み取り値の書き換えで変更しない。
func TestManagedMcpGatewayEditsRequireSave(t *testing.T) {
	repo := NewMcpGatewayRepository()
	ctx := context.Background()
	gateway := &oauthdomain.McpGateway{
		TenantID: "tenant", ID: "gateway", Name: "Gateway", Hosting: oauthdomain.McpGatewayManaged, ClientID: "client",
		Upstreams: []oauthdomain.McpGatewayUpstream{{
			Path: "docs", ResourceServerID: "docs", UpstreamURL: "https://upstream.example/mcp", Authentication: "token_exchange",
			AllowedOrigins: []string{"https://agent.example"},
		}},
	}
	if err := repo.Create(ctx, gateway); err != nil {
		t.Fatal(err)
	}
	gateway.Upstreams[0].UpstreamURL = "https://changed.example"
	gateway.Upstreams[0].AllowedOrigins[0] = "https://changed.example"
	loaded, err := repo.FindByID(ctx, "tenant", "gateway")
	if err != nil || loaded.Upstreams[0].UpstreamURL != "https://upstream.example/mcp" || loaded.Upstreams[0].AllowedOrigins[0] != "https://agent.example" {
		t.Fatalf("input changed configuration: %+v %v", loaded, err)
	}
	loaded.Upstreams[0].AllowedOrigins[0] = "https://changed.example"
	again, err := repo.FindByID(ctx, "tenant", "gateway")
	if err != nil || again.Upstreams[0].AllowedOrigins[0] != "https://agent.example" {
		t.Fatalf("read changed configuration: %+v %v", again, err)
	}
}
