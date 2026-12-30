package usecases

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/sharedsignals"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// 失効判定は、現在の client_id の束縛ではなく、トークンが発行時に記録した Agent を読む。
// 束縛の解除、再束縛、削除、委譲の連鎖のそれぞれで、現在の束縛からは発行時の Agent に
// たどり着けない。対照として、発行時の Agent がすべて Active でエポックより後のトークンは
// 有効のままであることを置く。
//
//spec:covers REQ-OAUTH2-012: 発行時の Agent (agent_chain と agent_id) のエポック、存在、状態で判定し、現在の束縛に依存しない
func TestIntrospectToken_UsesIssuanceTimeAgents(t *testing.T) {
	ctx := tenantContext()
	epoch := time.Now().UTC().Truncate(time.Second)
	before := epoch.Add(-time.Minute).Unix()
	after := epoch.Add(time.Minute).Unix()

	pgstore.SeedUsers(t, tenancydomain.DefaultTenantID, pgstore.ID("user_1"))
	pgstore.SeedClients(t, tenancydomain.DefaultTenantID, "shared_client")
	agents := idmanagement.NewPostgresModule(pgstore.DB(t)).AgentRepo
	epochs := sharedsignals.NewPostgresModule(pgstore.DB(t)).RevocationEpochRepo
	seed := func(id string, status idmdomain.AgentStatus) {
		t.Helper()
		if err := testing_put.Agent(testing_tenant.Default(context.Background()), agents, &agentdomain.Agent{
			ID: id, TenantID: tenancydomain.DefaultTenantID, Name: id, Kind: idmdomain.AgentKindAutonomous,
			OwnerUserID: pgstore.ID("user_1"), Status: status, CreatedAt: epoch, UpdatedAt: epoch,
		}); err != nil {
			t.Fatal(err)
		}
	}
	advance := func(id string) {
		t.Helper()
		if err := epochs.Advance(testing_tenant.Default(context.Background()), ssdomain.AgentRevocationEpoch{
			AgentID: id, TenantID: tenancydomain.DefaultTenantID, Epoch: epoch,
			Reason: ssdomain.RevocationReasonAgentCredentialUnbound, AdvancedAt: epoch,
		}); err != nil {
			t.Fatal(err)
		}
	}
	// unbound は束縛を解除してエポックを進めた Agent、rebound はその後でクライアントを
	// 束縛し直した先の Agent である。stopped はエポックより先に状態だけが止まった Agent。
	seed(pgstore.ID("unbound"), idmdomain.AgentStatusActive)
	advance(pgstore.ID("unbound"))
	seed(pgstore.ID("rebound"), idmdomain.AgentStatusActive)
	if _, err := agents.AddBinding(testing_tenant.Default(context.Background()), &agentdomain.AgentCredentialBinding{
		AgentID: pgstore.ID("rebound"), ClientID: "shared_client", CreatedAt: epoch,
	}); err != nil {
		t.Fatal(err)
	}
	seed(pgstore.ID("stopped"), idmdomain.AgentStatusDisabled)
	seed(pgstore.ID("subject"), idmdomain.AgentStatusActive)

	introspector := &fakeIntrospector{}
	deps := IntrospectDeps{
		Introspector: introspector, RefreshStore: pgstore.NewRefreshTokenStore(t),
		AgentRepo: agents, RevocationEpochRepo: epochs,
	}
	cases := []struct {
		name   string
		token  oauthports.IntrospectionResult
		active bool
	}{
		{"束縛を解除した Agent の agent_id", oauthports.IntrospectionResult{ClientID: "released_client", AgentID: pgstore.ID("unbound"), Iat: before}, false},
		{"別の Agent へ束縛し直したクライアントの解除前のトークン", oauthports.IntrospectionResult{ClientID: "shared_client", AgentChain: []string{pgstore.ID("unbound")}, Iat: before}, false},
		{"束縛し直した先の Agent のもとで発行したトークン", oauthports.IntrospectionResult{ClientID: "shared_client", AgentChain: []string{pgstore.ID("rebound")}, Iat: after}, true},
		{"削除した Agent", oauthports.IntrospectionResult{ClientID: "deleted_client", AgentChain: []string{pgstore.ID("deleted")}, Iat: after}, false},
		{"エポックの前に状態が止まった Agent", oauthports.IntrospectionResult{ClientID: "stopped_client", AgentChain: []string{pgstore.ID("stopped")}, Iat: after}, false},
		{"連鎖の中間の Agent のエポックより前", oauthports.IntrospectionResult{ClientID: "c_client", AgentChain: []string{pgstore.ID("subject"), pgstore.ID("unbound")}, Iat: before}, false},
		{"連鎖の全員が Active でエポックより後", oauthports.IntrospectionResult{ClientID: "c_client", AgentChain: []string{pgstore.ID("subject"), pgstore.ID("unbound")}, Iat: after}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			token := tc.token
			token.Active, token.Sub, token.Exp = true, "sub", epoch.Add(time.Hour).Unix()
			introspector.result = &token
			resp, err := IntrospectToken(ctx, deps, IntrospectInput{Token: "t", TokenTypeHint: "access_token"}, epoch)
			if err != nil {
				t.Fatal(err)
			}
			if resp.Active != tc.active {
				t.Fatalf("active=%v、want %v", resp.Active, tc.active)
			}
			if !tc.active {
				assertOnlyInactive(t, resp)
			}
		})
	}
}

type failingAgentRepository struct {
	agentports.AgentRepository
}

func (failingAgentRepository) FindByID(context.Context, string, string) (*agentdomain.Agent, error) {
	return nil, errors.New("agent store unavailable")
}

// 発行時の Agent を読めないときは、有効として返さない。
//
//spec:covers REQ-OAUTH2-012: 発行時の Agent の状態を読めない場合はトークンを有効として返さない
func TestIntrospectToken_IssuanceAgentLookupFailureIsNotActive(t *testing.T) {
	introspector := &fakeIntrospector{result: &oauthports.IntrospectionResult{
		Active: true, Sub: "sub", ClientID: "client", AgentChain: []string{pgstore.ID("agent_1")},
		Iat: time.Now().Unix(), Exp: time.Now().Add(time.Hour).Unix(),
	}}
	resp, err := IntrospectToken(tenantContext(), IntrospectDeps{
		Introspector: introspector, RefreshStore: pgstore.NewRefreshTokenStore(t),
		AgentRepo:           failingAgentRepository{AgentRepository: idmanagement.NewPostgresModule(pgstore.DB(t)).AgentRepo},
		RevocationEpochRepo: sharedsignals.NewPostgresModule(pgstore.DB(t)).RevocationEpochRepo,
	}, IntrospectInput{Token: "t", TokenTypeHint: "access_token"}, time.Now())
	if err == nil && resp.Active {
		t.Fatal("発行時の Agent を読めないトークンを active=true で返した")
	}
}
