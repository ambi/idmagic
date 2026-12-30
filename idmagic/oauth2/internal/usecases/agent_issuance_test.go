package usecases_test

import (
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"

	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	oauthusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/usecases"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// 所有者がオフボードされた Agent は client_credentials で新しいトークンを取得できない。
// 所有者の状態は Agent の status を書き換えず、発行のたびに解決する。
//
//spec:covers EX-OAUTH2-046-01, EX-OAUTH2-046-02, EX-OAUTH2-046-04: 無効化された所有者と解決できない所有者はどちらも invalid_client で拒否され Agent は Active のまま残り、どの Agent も束縛されていないクライアントは所有者の解決を行わずに通る。
func TestResolveIssuableAgent_OwnerOffboarding(t *testing.T) {
	ctx := tenantContext(tenancydomain.DefaultTenantID)
	now := time.Now().UTC()

	seed := func(t *testing.T, ownerStatus idmdomain.UserStatus) oauthusecases.AgentIssuanceDeps {
		t.Helper()
		module := idmanagement.NewPostgresModule(pgstore.DB(t)) //nolint:contextcheck // DB はテストの文脈から自分の文脈を作る。
		agentRepo, userRepo := module.AgentRepo, module.UserRepo
		pgstore.SeedClients(t, tenancydomain.DefaultTenantID, "agent_client") //nolint:contextcheck // DB はテストの文脈から自分の文脈を作る。
		if err := testing_put.User(ctx, userRepo, &userdomain.User{
			ID: pgstore.ID("owner_1"), TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "owner_1",
			Lifecycle: userdomain.UserLifecycle{Status: ownerStatus, StatusChangedAt: &now},
			CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatalf("seed owner: %v", err)
		}
		if err := testing_put.Agent(ctx, agentRepo, &agentdomain.Agent{
			ID: pgstore.ID("agent_1"), TenantID: tenancydomain.DefaultTenantID, Name: "agent_1",
			Kind: idmdomain.AgentKindAutonomous, OwnerUserID: pgstore.ID("owner_1"), Status: idmdomain.AgentStatusActive,
			CreatedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatalf("seed agent: %v", err)
		}
		if _, err := agentRepo.AddBinding(ctx, &agentdomain.AgentCredentialBinding{
			AgentID: pgstore.ID("agent_1"), ClientID: "agent_client", CreatedAt: now,
		}); err != nil {
			t.Fatalf("seed binding: %v", err)
		}
		return oauthusecases.AgentIssuanceDeps{AgentRepo: agentRepo, UserRepo: userRepo}
	}

	t.Run("ActiveOwnerIssues", func(t *testing.T) {
		agent, err := oauthusecases.ResolveIssuableAgent(ctx, seed(t, idmdomain.UserStatusActive), "agent_client")
		if err != nil {
			t.Fatalf("expected an active owner to allow issuance: %v", err)
		}
		if agent == nil || agent.ID != pgstore.ID("agent_1") {
			t.Fatalf("expected the bound agent, got %v", agent)
		}
	})

	t.Run("DisabledOwnerRejects", func(t *testing.T) {
		deps := seed(t, idmdomain.UserStatusDisabled)
		_, err := oauthusecases.ResolveIssuableAgent(ctx, deps, "agent_client")
		assertInvalidClient(t, err)
		// 所有者の状態は Agent の status を書き換えない。
		agent, findErr := deps.AgentRepo.FindByID(ctx, tenancydomain.DefaultTenantID, pgstore.ID("agent_1"))
		if findErr != nil {
			t.Fatal(findErr)
		}
		if agent.Status != idmdomain.AgentStatusActive {
			t.Fatalf("expected the agent to stay Active, got %q", agent.Status)
		}
	})

	t.Run("DeletedOwnerRejects", func(t *testing.T) {
		_, err := oauthusecases.ResolveIssuableAgent(ctx, seed(t, idmdomain.UserStatusDeleted), "agent_client")
		assertInvalidClient(t, err)
	})

	t.Run("UnboundClientIsUnaffected", func(t *testing.T) {
		agent, err := oauthusecases.ResolveIssuableAgent(ctx, seed(t, idmdomain.UserStatusDeleted), "plain_client")
		if err != nil {
			t.Fatalf("expected a client with no bound agent to be unaffected: %v", err)
		}
		if agent != nil {
			t.Fatalf("expected no agent, got %v", agent)
		}
	})

	t.Run("DisabledAgentRejects", func(t *testing.T) {
		deps := seed(t, idmdomain.UserStatusActive)
		disabled := now
		if err := testing_put.Agent(ctx, deps.AgentRepo, &agentdomain.Agent{
			ID: pgstore.ID("agent_1"), TenantID: tenancydomain.DefaultTenantID, Name: "agent_1",
			Kind: idmdomain.AgentKindAutonomous, OwnerUserID: pgstore.ID("owner_1"), Status: idmdomain.AgentStatusDisabled,
			CreatedAt: now, UpdatedAt: now, DisabledAt: &disabled,
		}); err != nil {
			t.Fatal(err)
		}
		_, err := oauthusecases.ResolveIssuableAgent(ctx, deps, "agent_client")
		assertInvalidClient(t, err)
	})
}

func assertInvalidClient(t *testing.T, err error) {
	t.Helper()
	var oauthErr *oauthusecases.OAuthError
	if !errors.As(err, &oauthErr) {
		t.Fatalf("expected an OAuthError, got %v", err)
	}
	if oauthErr.Code != "invalid_client" {
		t.Fatalf("expected invalid_client, got %q", oauthErr.Code)
	}
}
