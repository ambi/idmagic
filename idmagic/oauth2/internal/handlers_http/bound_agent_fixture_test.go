package handlers_http_test

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// boundAgent は、clientID を Active な所有者の Agent に束縛した保存先を返し、所有者を users に置く。利用者のいない
// トークンを接続先宛てに得られるのは割当を持てる Agent だけなので、そのグラントのテストはクライアントを Agent に
// 束縛する (REQ-OAUTH2-124)。
func boundAgent(t *testing.T, users userports.UserRepository, clientID string) agentports.AgentRepository {
	t.Helper()
	ctx, now := context.Background(), time.Now().UTC()
	agentID, ownerID := "agent-"+clientID, "owner-"+clientID
	if err := users.Save(ctx, &userdomain.User{
		ID: ownerID, TenantID: tenancydomain.DefaultTenantID, PreferredUsername: ownerID,
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive, StatusChangedAt: &now},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	agents := idmanagement.NewMemoryModule().AgentRepo
	if err := agents.Save(ctx, &agentdomain.Agent{
		ID: agentID, TenantID: tenancydomain.DefaultTenantID, Name: agentID, Kind: idmdomain.AgentKindAutonomous,
		OwnerUserID: ownerID, Status: idmdomain.AgentStatusActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := agents.AddBinding(ctx, &agentdomain.AgentCredentialBinding{AgentID: agentID, ClientID: clientID, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	return agents
}
