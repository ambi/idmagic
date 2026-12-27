package db_postgres

import (
	"testing"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
	workloadports "github.com/ambi/idmagic/idmagic/workloadidentity/internal/ports"
	"github.com/ambi/idmagic/idmagic/workloadidentity/internal/testing_contract"
)

//spec:covers REQ-WORKLOADIDENTITY-028: 対応付けの変更は発行元の設定バージョンを進め、重複を拒否し、テナント境界を保つ
func TestWAGAgentLinkContract(t *testing.T) {
	db := pgtest.Require(t)
	tenant := seedTenant(t, db)
	testing_contract.RunWAGAgentLinks(t, testing_contract.WAGAgentLinkFixture{
		Repository: &WAGRepository{Pool: db}, TenantA: tenant.ID, TenantB: seedTenant(t, db).ID, ProviderID: newUUID(t),
		AgentID: seedAgent(t, db, tenant.ID).ID, OtherAgentID: seedAgent(t, db, tenant.ID).ID, Missing: newUUID(t),
		LinkIDs: [4]string{newUUID(t), newUUID(t), newUUID(t), newUUID(t)}, Now: testClock(),
	})
}

//spec:covers REQ-WORKLOADIDENTITY-028: Agent を削除しても個別の対応付けは対応先のないまま残り、その主体を条件の対応付けへ移さない
func TestDeletingAnAgentKeepsItsWAGLinkWithoutATarget(t *testing.T) {
	db := pgtest.Require(t)
	tenant := seedTenant(t, db)
	agent := seedAgent(t, db, tenant.ID)
	repo := &WAGRepository{Pool: db}
	provider := workloaddomain.WAGProvider{
		ID: newUUID(t), TenantID: tenant.ID, Name: "deleted agent", Issuer: "https://deleted-agent.example.test",
		Profile: workloaddomain.WAGProfileGeneric, IdentityClaim: "sub", Enabled: true, Revision: 1,
	}
	if err := repo.Create(t.Context(), provider); err != nil {
		t.Fatal(err)
	}
	link, err := workloaddomain.NewWAGAgentLink(new("worker-1"), nil)
	if err != nil {
		t.Fatal(err)
	}
	link.ID, link.TenantID, link.ProviderID, link.AgentID = newUUID(t), tenant.ID, provider.ID, agent.ID
	link.CreatedAt, link.UpdatedAt = testClock(), testClock()
	if found, err := repo.CreateLink(t.Context(), link); !found || err != nil {
		t.Fatalf("create = (%v, %v)", found, err)
	}
	if err := idmanagement.NewPostgresModule(db).AgentRepo.Delete(t.Context(), tenant.ID, agent.ID); err != nil {
		t.Fatalf("delete the agent: %v", err)
	}
	links, err := repo.ListLinks(t.Context(), tenant.ID, workloadports.WAGAgentLinkFilter{ProviderID: provider.ID})
	if err != nil || len(links) != 1 || links[0].AgentID != "" || links[0].Subject != "worker-1" || !links[0].Enabled {
		t.Fatalf("links after deleting the agent = (%+v, %v)", links, err)
	}
}
