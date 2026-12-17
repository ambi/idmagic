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
//spec:covers REQ-OAUTH2-085: 保護リソースの宛先、スコープ、影響度、評価できるクライアント、ホスティング、規則とその条件、回数の上限、上流の宛先をすべて読み戻すこと。
func RunMcpCatalogCAS(t *testing.T, repo oauthports.McpResourceServerRepository, tenantID, id string, now time.Time) {
	t.Helper()
	ctx := context.Background()
	mcpServerRoundTrip(t, repo, tenantID, id, now)
	rule := oauthdomain.ResourceAccessRule{ResourceType: "idmagic_mcp_operation", Relation: "invoke", Scopes: []string{"read"}, Tool: &oauthdomain.ResourceAccessTool{ID: "operation-first", Name: "read", DisplayName: "閲覧"}}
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
	server.UpdatedAt = now.Add(time.Microsecond)
	if saved, err := repo.SaveIfUnchanged(ctx, server, previous); err != nil || !saved {
		t.Fatalf("remove: %v %v", saved, err)
	}
	previous = server.UpdatedAt
	rule.Tool.ID = "operation-second"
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
	if err != nil || current.Name != "Catalog" || current.AccessRules[0].Tool.ID != "operation-second" {
		t.Fatalf("current=%+v err=%v", current, err)
	}
	if err := repo.Delete(ctx, tenantID, id); err != nil {
		t.Fatal(err)
	}
	if saved, err := repo.SaveIfUnchanged(ctx, server, server.UpdatedAt); err != nil || saved {
		t.Fatalf("deleted: %v %v", saved, err)
	}
}

// mcpServerRoundTrip は、評価と委譲が読む保護リソースの項目をすべて読み戻すことを確かめる。評価は読み出した規則、条件、
// 上限で許可を決め、ホスティングは読み出した上流と認証方式で転送する。
func mcpServerRoundTrip(t *testing.T, repo oauthports.McpResourceServerRepository, tenantID, id string, now time.Time) {
	t.Helper()
	ctx := context.Background()
	impact := &oauthdomain.PermissionImpact{Changes: "irreversible", PersonalData: new(true)}
	full := &oauthdomain.McpResourceServer{
		TenantID: tenantID, ID: id, Resource: "https://" + id + ".example/mcp", Name: "Round trip", Scopes: []string{"pay"},
		ScopeHints: map[string]*oauthdomain.PermissionImpact{"pay": impact}, ClientID: "client-" + id,
		Hosting:          &oauthdomain.HostedMcpConfiguration{UpstreamURL: "https://upstream.example/mcp", Authentication: "token_vault", ConnectorID: "connector-1", AllowedOrigins: []string{"https://app.example"}},
		AIApplicationIDs: []string{"app-" + id},
		AccessRules: []oauthdomain.ResourceAccessRule{{
			Tool:         &oauthdomain.ResourceAccessTool{Impact: impact, ID: "tool-1", Name: "pay", DisplayName: "支払う", ResourceIDArgument: "account_id"},
			ResourceType: "idmagic_mcp_operation", Relation: "invoke", Scopes: []string{"pay"}, AuthorizationDetailType: "payment",
			Condition: &oauthdomain.ResourceAccessCondition{DenyWhen: "attributes.blocked == true", RequireApprovalWhen: "attributes.amount > 100", ApprovalDetailType: "payment"},
			Limits:    []oauthdomain.ResourceAccessLimit{{By: []oauthdomain.ResourceAccessLimitUnit{oauthdomain.ResourceAccessLimitByAgent}, MaxRequests: 3, WindowSeconds: 60}},
		}},
		State: oauthdomain.McpResourceServerDisabled, CreatedAt: now, UpdatedAt: now.Add(time.Minute),
	}
	// 検証は承認の条件と承認済みの操作の要求を同じ規則に置くことを許さない。後者は下で足す規則で往復させる。
	// 上流の宛先はセルフホスト型だけが持てるので、ホスティングを外した登録で往復させる。
	testing_roundtrip.RequireFullyPopulated(t, *full,
		testing_roundtrip.Except("AccessRules[].RequiresApprovedOperation", "二つ目の規則で真を往復させる"),
		testing_roundtrip.Except("Downstream", "ホスティングを外した登録で往復させる"))
	full.AccessRules = append(full.AccessRules, oauthdomain.ResourceAccessRule{
		ResourceType: "idmagic_mcp_operation", Relation: "invoke", Scopes: []string{"pay"},
		Tool:                      &oauthdomain.ResourceAccessTool{ID: "tool-2", Name: "refund", DisplayName: "返金する"},
		AuthorizationDetailType:   "payment",
		RequiresApprovedOperation: true,
	})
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
	selfHosted := *full
	selfHosted.Hosting = nil
	selfHosted.Downstream = &oauthdomain.McpDownstream{Resource: "https://downstream.example/mcp", Scopes: []string{"files.read", "files.write"}}
	if err := selfHosted.Validate(); err != nil {
		t.Fatalf("セルフホスト型の入力が検証を通らない: %v", err)
	}
	if err := repo.Save(ctx, &selfHosted); err != nil {
		t.Fatalf("Save self-hosted: %v", err)
	}
	got, err = repo.FindByID(ctx, tenantID, id)
	if err != nil || got == nil {
		t.Fatalf("FindByID self-hosted = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, selfHosted, *got)
	if err := repo.Delete(ctx, tenantID, id); err != nil {
		t.Fatalf("Delete self-hosted: %v", err)
	}
}
