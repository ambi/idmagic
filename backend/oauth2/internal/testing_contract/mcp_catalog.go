package testing_contract

import (
	"context"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/testing_roundtrip"
)

// RunMcpCatalogCAS は、保護リソースの全項目の往復と、操作の削除と再登録を挟んだ古い保存の拒否を両保存先で確認する。
//
//spec:covers REQ-OAUTH2-085: 保護リソースの宛先、スコープ、影響度、割当の規則、許可した AI アプリをすべて読み戻すこと。
func RunMcpCatalogCAS(t *testing.T, repo oauthports.McpResourceServerRepository, tenantID, id string, now time.Time) {
	t.Helper()
	ctx := context.Background()
	mcpServerRoundTrip(t, repo, tenantID, id, now)
	rule := oauthdomain.ResourceAccessRule{ResourceType: "document", Relation: "viewer", Scopes: []string{"read"}}
	server := &oauthdomain.McpResourceServer{TenantID: tenantID, ID: id, Resource: "https://" + id + ".example/", Name: "Catalog", Scopes: []string{"read"}, AccessRules: []oauthdomain.ResourceAccessRule{rule}, State: oauthdomain.McpResourceServerActive, CreatedAt: now, UpdatedAt: now}
	if err := repo.Save(ctx, server); err != nil {
		t.Fatal(err)
	}
	stale, err := repo.FindByID(ctx, tenantID, id)
	if err != nil {
		t.Fatal(err)
	}
	previous := server.UpdatedAt
	server.AccessRules = nil
	server.AccessTokenTTLSeconds = 60
	server.UpdatedAt = now.Add(time.Microsecond)
	if saved, err := repo.SaveIfUnchanged(ctx, server, previous); err != nil || !saved {
		t.Fatalf("remove: %v %v", saved, err)
	}
	previous = server.UpdatedAt
	rule.Relation = "editor"
	server.AccessRules = []oauthdomain.ResourceAccessRule{rule}
	server.UpdatedAt = now.Add(2 * time.Microsecond)
	if saved, err := repo.SaveIfUnchanged(ctx, server, previous); err != nil || !saved {
		t.Fatalf("recreate: %v %v", saved, err)
	}
	stale.Name = "stale"
	stale.UpdatedAt = now.Add(time.Second)
	if saved, err := repo.SaveIfUnchanged(ctx, stale, now); err != nil || saved {
		t.Fatalf("stale update: %v %v", saved, err)
	}
	current, err := repo.FindByID(ctx, tenantID, id)
	if err != nil || current.Name != "Catalog" || current.AccessRules[0].Relation != "editor" || current.TokenLifetimeSeconds() != 60 {
		t.Fatalf("current=%+v err=%v", current, err)
	}
	if err := repo.Delete(ctx, tenantID, id); err != nil {
		t.Fatal(err)
	}
	if saved, err := repo.SaveIfUnchanged(ctx, server, server.UpdatedAt); err != nil || saved {
		t.Fatalf("deleted: %v %v", saved, err)
	}
}

// mcpServerRoundTrip は、評価と委譲が読む保護リソースの項目をすべて読み戻すことを確かめる。評価は読み出した規則で
// 許可を決める。Gateway の項目は Gateway の登録が持つ (RunMcpGatewayContract)。
func mcpServerRoundTrip(t *testing.T, repo oauthports.McpResourceServerRepository, tenantID, id string, now time.Time) {
	t.Helper()
	ctx := context.Background()
	impact := &oauthdomain.PermissionImpact{Changes: "irreversible", PersonalData: new(true)}
	full := &oauthdomain.McpResourceServer{
		TenantID: tenantID, ID: id, Resource: "https://" + id + ".example/mcp", Name: "Round trip", Scopes: []string{"pay"},
		ScopeHints:            map[string]*oauthdomain.PermissionImpact{"pay": impact},
		AIApplicationIDs:      []string{"app-" + id},
		AccessTokenTTLSeconds: 120,
		DPoPRequired:          new(true),
		AccessRules: []oauthdomain.ResourceAccessRule{{
			ResourceType: "payment", Relation: "payer", Scopes: []string{"pay"},
		}},
		State: oauthdomain.McpResourceServerDisabled, CreatedAt: now, UpdatedAt: now.Add(time.Minute),
	}
	testing_roundtrip.RequireFullyPopulated(t, *full)
	if err := full.Validate(); err != nil {
		t.Fatalf("契約の入力が検証を通らない: %v", err)
	}
	if err := repo.Save(ctx, full); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := repo.FindByID(ctx, tenantID, id)
	if err != nil || got == nil {
		t.Fatalf("FindByID = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, *full, *got)
	if err := repo.Delete(ctx, tenantID, id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
}
