package testing_contract

import (
	"context"
	"testing"
	"time"
	"uuid"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
)

// RunMcpCatalogCAS は、保護リソースの全項目の往復と、スコープの削除と再登録を挟んだ古い保存の拒否を両保存先で確認する。
//
//spec:covers REQ-OAUTH2-052: 保護リソースの宛先、スコープ、スコープの説明をすべて読み戻すこと。
func RunMcpCatalogCAS(t *testing.T, repo oauthports.McpResourceServerRepository, tenantID, id string, now time.Time) {
	t.Helper()
	ctx := context.Background()
	mcpServerRoundTrip(t, repo, tenantID, id, now)
	mcpServersByClient(t, repo, tenantID, id, now)
	server := &oauthdomain.McpResourceServer{TenantID: tenantID, ID: id, Resource: "https://" + id + ".example/", Name: "Catalog", Scopes: []string{"read"}, State: oauthdomain.McpResourceServerActive, CreatedAt: now, UpdatedAt: now}
	if err := repo.Create(ctx, server); err != nil {
		t.Fatal(err)
	}
	stale, err := repo.FindByID(ctx, tenantID, id)
	if err != nil {
		t.Fatal(err)
	}
	previous := server.UpdatedAt
	server.Scopes = []string{}
	server.AccessTokenTTLSeconds = 60
	server.UpdatedAt = now.Add(time.Microsecond)
	if saved, err := repo.SaveIfUnchanged(ctx, server, previous); err != nil || !saved {
		t.Fatalf("remove: %v %v", saved, err)
	}
	previous = server.UpdatedAt
	server.Scopes = []string{"edit"}
	server.UpdatedAt = now.Add(2 * time.Microsecond)
	if saved, err := repo.SaveIfUnchanged(ctx, server, previous); err != nil || !saved {
		t.Fatalf("recreate: %v %v", saved, err)
	}
	testing_invariants.RequireRejected(t, *server, func(m *oauthdomain.McpResourceServer) error {
		_, err := repo.SaveIfUnchanged(ctx, m, server.UpdatedAt)
		return err
	}, func() (*oauthdomain.McpResourceServer, error) { return repo.FindByID(ctx, tenantID, id) })
	stale.Name = "stale"
	stale.UpdatedAt = now.Add(time.Second)
	if saved, err := repo.SaveIfUnchanged(ctx, stale, now); err != nil || saved {
		t.Fatalf("stale update: %v %v", saved, err)
	}
	current, err := repo.FindByID(ctx, tenantID, id)
	if err != nil || current.Name != "Catalog" || len(current.Scopes) != 1 || current.Scopes[0] != "edit" || current.TokenLifetimeSeconds() != 60 {
		t.Fatalf("current=%+v err=%v", current, err)
	}
	if err := repo.Delete(ctx, tenantID, id); err != nil {
		t.Fatal(err)
	}
	if saved, err := repo.SaveIfUnchanged(ctx, server, server.UpdatedAt); err != nil || saved {
		t.Fatalf("deleted: %v %v", saved, err)
	}
}

// mcpServersByClient は、クライアントを結んだ登録だけを同じテナントから返し、空の値では何も返さないことを確かめる。
//
//spec:covers REQ-OAUTH2-143: 一つのクライアントを複数の MCP サーバーへ結べ、別のテナントと別のクライアントの登録を混ぜないこと。
func mcpServersByClient(t *testing.T, repo oauthports.McpResourceServerRepository, tenantID, id string, now time.Time) {
	t.Helper()
	ctx := context.Background()
	other, unbound := uuid.NewV4().String(), uuid.NewV4().String()
	for serverID, clientID := range map[string]string{id: "shared-client", other: "shared-client", unbound: ""} {
		if err := repo.Create(ctx, &oauthdomain.McpResourceServer{
			TenantID: tenantID, ID: serverID, Resource: "https://" + serverID + ".example/", Name: serverID, Scopes: []string{},
			ClientID: clientID, State: oauthdomain.McpResourceServerActive, CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		tenantID, clientID string
		want               int
	}{{tenantID, "shared-client", 2}, {tenantID, "another-client", 0}, {tenantID, "", 0}, {"00000000-0000-4000-8000-0000000000ff", "shared-client", 0}} {
		if got, err := repo.ListByClientID(ctx, tc.tenantID, tc.clientID); err != nil || len(got) != tc.want {
			t.Fatalf("ListByClientID(%q, %q) = %+v, %v, want %d", tc.tenantID, tc.clientID, got, err, tc.want)
		}
	}
	for _, serverID := range []string{id, other, unbound} {
		if err := repo.Delete(ctx, tenantID, serverID); err != nil {
			t.Fatal(err)
		}
	}
}

// mcpServerRoundTrip は、評価と委譲が読む保護リソースの項目をすべて読み戻すことを確かめる。
func mcpServerRoundTrip(t *testing.T, repo oauthports.McpResourceServerRepository, tenantID, id string, now time.Time) {
	t.Helper()
	ctx := context.Background()
	full := &oauthdomain.McpResourceServer{
		TenantID: tenantID, ID: id, Resource: "https://" + id + ".example/mcp", Name: "Round trip", Scopes: []string{"pay"},
		ScopeDescriptions:     map[string]oauthdomain.ScopeDescription{"pay": {Ja: "支払い", En: "Pay"}},
		AccessTokenTTLSeconds: 120,
		DPoPRequired:          new(true),
		ClientID:              "gateway-client",
		Downstream:            &oauthdomain.McpDownstream{Resource: "https://downstream.example/api", Scopes: []string{"files.read"}},
		State:                 oauthdomain.McpResourceServerDisabled, CreatedAt: now, UpdatedAt: now.Add(time.Minute),
	}
	testing_roundtrip.RequireFullyPopulated(t, *full)
	if err := full.Validate(); err != nil {
		t.Fatalf("契約の入力が検証を通らない: %v", err)
	}
	if err := repo.Create(ctx, full); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := repo.FindByID(ctx, tenantID, id)
	if err != nil || got == nil {
		t.Fatalf("FindByID = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, *full, *got)
	testing_invariants.RequireRejected(t, *full, func(server *oauthdomain.McpResourceServer) error { return repo.Create(ctx, server) }, func() (*oauthdomain.McpResourceServer, error) { return repo.FindByID(ctx, tenantID, id) })
	recreated := *full
	recreated.Name = "Recreated"
	testing_invariants.RequireCreateKeepsExisting(t, &recreated, func(server *oauthdomain.McpResourceServer) error { return repo.Create(ctx, server) }, func() (*oauthdomain.McpResourceServer, error) { return repo.FindByID(ctx, tenantID, id) })
	if err := repo.Delete(ctx, tenantID, id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
}
