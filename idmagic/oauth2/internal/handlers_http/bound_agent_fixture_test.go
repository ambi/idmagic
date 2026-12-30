package handlers_http_test

import (
	"context"
	"testing"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// boundAgent は、clientID を Active な所有者の Agent に束縛した保存先を返し、所有者を users に置く。利用者のいない
// トークンを接続先宛てに得られるのは割当を持てる Agent だけなので、そのグラントのテストはクライアントを Agent に
// 束縛する (REQ-OAUTH2-124)。
func boundAgent(t *testing.T, users userports.UserRepository, clientID string) agentports.AgentRepository {
	t.Helper()
	agents := idmanagement.NewPostgresModule(pgstore.DB(t)).AgentRepo
	bindActiveAgent(t, users, agents, pgstore.ID("agent-"+clientID), clientID)
	return agents
}

// bindActiveAgent は、Active な所有者と Autonomous な Agent を置き、clientID に束縛する。
func bindActiveAgent(t *testing.T, users userports.UserRepository, agents agentports.AgentRepository, agentID, clientID string) {
	t.Helper()
	ctx, now := testing_tenant.Default(context.Background()), clock.Now()
	ownerID := "owner-" + clientID
	// クライアントを後で登録するテストのために、束縛の親の行だけを先に作る。
	pgstore.SeedClients(t, tenancydomain.DefaultTenantID, clientID)
	seedUsers(t, users, activeUser(pgstore.ID(ownerID), ownerID))
	if err := testing_put.Agent(ctx, agents, &agentdomain.Agent{
		ID: agentID, TenantID: tenancydomain.DefaultTenantID, Name: agentID, Kind: idmdomain.AgentKindAutonomous,
		OwnerUserID: pgstore.ID(ownerID), Status: idmdomain.AgentStatusActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := agents.AddBinding(ctx, &agentdomain.AgentCredentialBinding{AgentID: agentID, ClientID: clientID, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
}
