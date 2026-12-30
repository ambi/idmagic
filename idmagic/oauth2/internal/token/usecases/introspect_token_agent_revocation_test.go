package usecases

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"

	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/sharedsignals"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// Agent 主体の access token は issued_at と SharedSignals の revocation epoch を比較する。
//
// 境界の両側を踏むのは、比較演算子の向きを取り違えた実装を片側だけでは見分けられないためである。
//
//spec:covers EX-OAUTH2-012-01, EX-OAUTH2-012-02: epoch 以前に発行された token は fail-closed で active=false だけを返して claim を 1 つも運ばず、epoch より後に発行された token は active=true と claim を返す。
func TestIntrospectToken_AgentRevocationEpoch(t *testing.T) {
	ctx := tenantContext()
	now := time.Now().UTC()

	pgstore.SeedUsers(t, tenancydomain.DefaultTenantID, pgstore.ID("user_1"))
	pgstore.SeedClients(t, tenancydomain.DefaultTenantID, "agent_client")
	agentRepo := idmanagement.NewPostgresModule(pgstore.DB(t)).AgentRepo
	if err := testing_put.Agent(testing_tenant.Default(context.Background()), agentRepo, &agentdomain.Agent{
		ID: pgstore.ID("agent_1"), TenantID: tenancydomain.DefaultTenantID, Name: "agent_1",
		// 無効化でエポックを進めた後に再有効化した Agent である。
		Kind: idmdomain.AgentKindAutonomous, OwnerUserID: pgstore.ID("user_1"), Status: idmdomain.AgentStatusActive,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	if _, err := agentRepo.AddBinding(testing_tenant.Default(context.Background()), &agentdomain.AgentCredentialBinding{
		AgentID: pgstore.ID("agent_1"), ClientID: "agent_client", CreatedAt: now,
	}); err != nil {
		t.Fatalf("seed binding: %v", err)
	}

	epochRepo := sharedsignals.NewPostgresModule(pgstore.DB(t)).RevocationEpochRepo
	epoch := now
	if err := epochRepo.Advance(testing_tenant.Default(context.Background()), ssdomain.AgentRevocationEpoch{
		AgentID: pgstore.ID("agent_1"), TenantID: tenancydomain.DefaultTenantID,
		Epoch: epoch, Reason: ssdomain.RevocationReasonAgentDisabled, AdvancedAt: epoch,
	}); err != nil {
		t.Fatalf("seed epoch: %v", err)
	}

	introspector := &fakeIntrospector{}
	deps := IntrospectDeps{
		Introspector: introspector, RefreshStore: pgstore.NewRefreshTokenStore(t),
		AgentRepo: agentRepo, RevocationEpochRepo: epochRepo,
	}

	t.Run("IssuedBeforeEpochIsInactive", func(t *testing.T) {
		introspector.result = &oauthports.IntrospectionResult{
			Active: true, JTI: "jti-before", ClientID: "agent_client", Sub: "agent_client",
			Scope: "openid", Iat: epoch.Add(-time.Minute).Unix(), Exp: epoch.Add(time.Hour).Unix(),
		}
		resp, err := IntrospectToken(ctx, deps, IntrospectInput{Token: "t", TokenTypeHint: "access_token"}, now)
		if err != nil {
			t.Fatal(err)
		}
		assertOnlyInactive(t, resp)
	})

	t.Run("IssuedAfterEpochStaysActive", func(t *testing.T) {
		introspector.result = &oauthports.IntrospectionResult{
			Active: true, JTI: "jti-after", ClientID: "agent_client", Sub: "agent_client",
			Scope: "openid", Iat: epoch.Add(time.Minute).Unix(), Exp: epoch.Add(time.Hour).Unix(),
		}
		resp, err := IntrospectToken(ctx, deps, IntrospectInput{Token: "t", TokenTypeHint: "access_token"}, now)
		if err != nil {
			t.Fatal(err)
		}
		if !resp.Active {
			t.Fatal("expected a token issued after the revocation epoch to stay active")
		}
		if resp.Sub != "agent_client" || resp.Scope != "openid" {
			t.Fatalf("再有効化の後に再発行された token の claim が失われている: %+v", resp)
		}
	})

	t.Run("NonAgentClientIsUnaffected", func(t *testing.T) {
		introspector.result = &oauthports.IntrospectionResult{
			Active: true, JTI: "jti-non-agent", ClientID: "not_bound_to_any_agent",
			Iat: epoch.Add(-time.Hour).Unix(), Exp: epoch.Add(time.Hour).Unix(),
		}
		resp, err := IntrospectToken(ctx, deps, IntrospectInput{Token: "t", TokenTypeHint: "access_token"}, now)
		if err != nil {
			t.Fatal(err)
		}
		if !resp.Active {
			t.Fatal("expected a non-agent client's token to be unaffected by revocation epoch")
		}
	})
}
