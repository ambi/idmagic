package usecases_test

// 主要ユースケース追跡: REQ-IDMANAGEMENT-009。

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/oauth2"

	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/oauth2/testing_clientauth"

	agentusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/agent/usecases"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

func newAgentDeps(t *testing.T) (agentusecases.AdminAgentDeps, *[]spec.DomainEvent) {
	t.Helper()
	clientRepo := oauth2.NewPostgresModule(pgstore.DB(t)).ClientRepo
	userRepo := pgstore.NewUserRepository(t)
	now := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
	// svc_client は Agent に束縛できる方式、secret_client は束縛できない方式のクライアントである
	// (REQ-IDMANAGEMENT-074)。
	for clientID, method := range map[string]oauthdomain.TokenEndpointAuthMethod{
		"svc_client":    oauthdomain.AuthMethodPrivateKeyJwt,
		"secret_client": oauthdomain.AuthMethodClientSecretBasic,
	} {
		client := &oauthdomain.OAuth2Client{
			TenantID: tenancydomain.DefaultTenantID, ClientID: clientID, ClientType: spec.ClientConfidential,
			RedirectURIs:             []string{"https://app.example/cb"},
			GrantTypes:               []spec.GrantType{spec.GrantClientCredentials},
			TokenEndpointAuthMethod:  method,
			IDTokenSignedResponseAlg: signingdomain.SigAlgPS256, FapiProfile: oauthdomain.FapiNone, CreatedAt: now, UpdatedAt: now,
		}
		if method == oauthdomain.AuthMethodPrivateKeyJwt {
			client.JWKS = testing_clientauth.NewPrivateKeyJWT(t, clientID).JWKS()
		} else {
			secret := oauthdomain.HashClientSecret("secret")
			client.ClientSecretHash = &secret
		}
		if err := testing_oauth2.PutClient(testing_tenant.Default(context.Background()), clientRepo, client); err != nil {
			t.Fatal(err)
		}
	}
	userRepo.Seed(&userdomain.User{
		ID: pgstore.ID("operator"), TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "operator",
		PasswordHash: "hash", CreatedAt: now, UpdatedAt: now,
	})
	userRepo.Seed(&userdomain.User{
		ID: pgstore.ID("user_new"), TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "user-new",
		PasswordHash: "hash", CreatedAt: now, UpdatedAt: now,
	})
	userRepo.Seed(&userdomain.User{
		ID: pgstore.ID("acme_owner"), TenantID: pgstore.ID("acme"), PreferredUsername: "acme-owner",
		PasswordHash: "hash", CreatedAt: now, UpdatedAt: now,
	})
	events := &[]spec.DomainEvent{}
	deps := agentusecases.AdminAgentDeps{
		Revocation: ignoreRevocation{},
		AgentRepo:  pgstore.NewAgentRepository(t),
		ClientRepo: clientRepo,
		UserRepo:   userRepo,
		Emit:       func(e spec.DomainEvent) error { *events = append(*events, e); return nil },
		QuotaRepo:  tenancy.NewQuotaRepository(pgstore.DB(t)),
		// GroupMemberships はエージェントの Group の所属を保つ。削除が所属を消すことを確かめるのに使う。
		GroupMemberships: pgstore.NewGroupRepository(t),
	}
	return deps, events
}

// newAgentDepsWithQuota is like newAgentDeps but pins the tenant's agents
// Hard Quota to limit.
func newAgentDepsWithQuota(t *testing.T, tenantID string, limit int) agentusecases.AdminAgentDeps {
	t.Helper()
	deps, _ := newAgentDeps(t)
	if err := deps.QuotaRepo.SetQuota(testing_tenant.Default(context.Background()), tenantID, &tenancydomain.TenantQuota{Agents: &limit}); err != nil {
		t.Fatalf("SetQuota: %v", err)
	}
	return deps
}

func agentEventTypes(events []spec.DomainEvent) []string {
	out := make([]string, len(events))
	for i, e := range events {
		out[i] = e.EventType()
	}
	return out
}

// defaultTenantCtx は default テナントを解決済みの context を返す。
func defaultTenantCtx() context.Context {
	return testing_tenant.Default(context.Background())
}

func tenantCtx(id string) context.Context {
	return tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{ID: id}, "https://idp.example", "")
}

func TestRegisterAgentNameUniquenessAndOwnerDefault(t *testing.T) {
	ctx := defaultTenantCtx()
	deps, events := newAgentDeps(t)
	now := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)

	agent, err := agentusecases.RegisterAgent(ctx, deps, agentusecases.RegisterAgentInput{
		Kind:        idmdomain.AgentKindAutonomous,
		ActorUserID: pgstore.ID("operator"), Name: "deploy-bot", Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if agent.OwnerUserID != pgstore.ID("operator") {
		t.Fatalf("owner_sub default = %q, want operator", agent.OwnerUserID)
	}
	// status だけが既定を持つ。kind は呼び出し側が宣言したものがそのまま残る。
	if agent.Status != idmdomain.AgentStatusActive || agent.Kind != idmdomain.AgentKindAutonomous {
		t.Fatalf("unexpected defaults: status=%q kind=%q", agent.Status, agent.Kind)
	}

	// 名前一意性 (大文字小文字無視)
	if _, err := agentusecases.RegisterAgent(ctx, deps, agentusecases.RegisterAgentInput{
		Kind:        idmdomain.AgentKindAutonomous,
		ActorUserID: pgstore.ID("operator"), Name: "Deploy-Bot", Now: now,
	}); !errors.Is(err, agentusecases.ErrAgentNameConflict) {
		t.Fatalf("expected name conflict, got %v", err)
	}

	if !slices.Equal(agentEventTypes(*events), []string{"AgentRegistered"}) {
		t.Fatalf("events = %v", agentEventTypes(*events))
	}
}

// TestRegisterAgent_rejectsWhenHardQuotaExceeded is a test
// for the SCL scenario "Hard Quota を超過したリソース作成は拒否される"
// (docs/modules/tenancy/), applied to the agents resource.
func TestRegisterAgent_rejectsWhenHardQuotaExceeded(t *testing.T) {
	ctx := defaultTenantCtx()
	deps := newAgentDepsWithQuota(t, tenancydomain.DefaultTenantID, 1)
	now := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
	if _, err := agentusecases.RegisterAgent(ctx, deps, agentusecases.RegisterAgentInput{
		Kind:        idmdomain.AgentKindAutonomous,
		ActorUserID: pgstore.ID("operator"), Name: "deploy-bot", Now: now,
	}); err != nil {
		t.Fatalf("first RegisterAgent: %v", err)
	}
	_, err := agentusecases.RegisterAgent(ctx, deps, agentusecases.RegisterAgentInput{
		Kind:        idmdomain.AgentKindAutonomous,
		ActorUserID: pgstore.ID("operator"), Name: "build-bot", Now: now,
	})
	var qErr *tenancydomain.QuotaExceededError
	if !errors.As(err, &qErr) {
		t.Fatalf("expected *domain.QuotaExceededError, got %v", err)
	}
	if qErr.Resource != tenancydomain.ResourceAgents {
		t.Fatalf("unexpected resource: %s", qErr.Resource)
	}
	list, err := agentusecases.ListAgents(ctx, deps, "", "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("expected rejected create to not persist a second agent, got %d agents", len(list))
	}
}

// TestDeleteAgent_decrementsQuotaUsage is a test: deleting
// an agent must free its quota slot so a subsequent register at the same
// limit succeeds.
func TestDeleteAgent_decrementsQuotaUsage(t *testing.T) {
	ctx := defaultTenantCtx()
	deps := newAgentDepsWithQuota(t, tenancydomain.DefaultTenantID, 1)
	now := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
	agent, err := agentusecases.RegisterAgent(ctx, deps, agentusecases.RegisterAgentInput{
		Kind:        idmdomain.AgentKindAutonomous,
		ActorUserID: pgstore.ID("operator"), Name: "deploy-bot", Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := agentusecases.DeleteAgent(ctx, deps, pgstore.ID("operator"), agent.ID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := agentusecases.RegisterAgent(ctx, deps, agentusecases.RegisterAgentInput{
		Kind:        idmdomain.AgentKindAutonomous,
		ActorUserID: pgstore.ID("operator"), Name: "build-bot", Now: now,
	}); err != nil {
		t.Fatalf("expected register to succeed after delete freed quota, got %v", err)
	}
}

func TestListAgentsAndUpdateDetails(t *testing.T) {
	ctx := defaultTenantCtx()
	deps, events := newAgentDeps(t)
	now := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
	agent, err := agentusecases.RegisterAgent(ctx, deps, agentusecases.RegisterAgentInput{
		Kind:        idmdomain.AgentKindAutonomous,
		ActorUserID: pgstore.ID("operator"), Name: "deploy-bot", Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := agentusecases.BindCredential(ctx, deps, pgstore.ID("operator"), agent.ID, "svc_client", now); err != nil {
		t.Fatal(err)
	}

	list, err := agentusecases.ListAgents(ctx, deps, "", "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Agent.ID != agent.ID || !slices.Equal(list[0].ClientIDs, []string{"svc_client"}) {
		t.Fatalf("list = %+v", list)
	}

	*events = (*events)[:0]
	newName := "deploy-bot-renamed"
	desc := "  deploy automation  "
	kind := idmdomain.AgentKindAutonomous
	updated, err := agentusecases.UpdateAgent(ctx, deps, agentusecases.UpdateAgentInput{
		ActorUserID: pgstore.ID("operator"), ID: agent.ID, Name: &newName, Description: &desc, Kind: &kind, Now: now.Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != newName || updated.Description == nil || *updated.Description != "deploy automation" || updated.Kind != kind {
		t.Fatalf("updated = %+v", updated)
	}
	if !slices.Equal(agentEventTypes(*events), []string{"AgentUpdated"}) {
		t.Fatalf("events = %v", agentEventTypes(*events))
	}

	again, err := agentusecases.UpdateAgent(ctx, deps, agentusecases.UpdateAgentInput{
		ActorUserID: pgstore.ID("operator"), ID: agent.ID, Now: now.Add(2 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if again.Name != newName {
		t.Fatalf("no-op update changed agent: %+v", again)
	}
}

func TestAgentInputValidationErrors(t *testing.T) {
	ctx := defaultTenantCtx()
	deps, events := newAgentDeps(t)
	now := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)

	if _, err := agentusecases.RegisterAgent(ctx, deps, agentusecases.RegisterAgentInput{
		Kind:        idmdomain.AgentKindAutonomous,
		ActorUserID: pgstore.ID("operator"), Name: " ", Now: now,
	}); !errors.Is(err, agentusecases.ErrAgentNameEmpty) {
		t.Fatalf("expected ErrAgentNameEmpty, got %v", err)
	}
	if _, err := agentusecases.RegisterAgent(ctx, deps, agentusecases.RegisterAgentInput{
		Kind: idmdomain.AgentKindAutonomous,
		Name: "ownerless", Now: now,
	}); !errors.Is(err, agentusecases.ErrAgentOwnerRequired) {
		t.Fatalf("expected ErrAgentOwnerRequired, got %v", err)
	}
	agent, err := agentusecases.RegisterAgent(ctx, deps, agentusecases.RegisterAgentInput{
		Kind:        idmdomain.AgentKindAutonomous,
		ActorUserID: pgstore.ID("operator"), Name: "deploy-bot", Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}

	blankName := " "
	if _, err := agentusecases.UpdateAgent(ctx, deps, agentusecases.UpdateAgentInput{
		ActorUserID: pgstore.ID("operator"), ID: agent.ID, Name: &blankName,
	}); !errors.Is(err, agentusecases.ErrAgentNameEmpty) {
		t.Fatalf("expected ErrAgentNameEmpty, got %v", err)
	}
	blankOwner := " "
	if _, err := agentusecases.UpdateAgent(ctx, deps, agentusecases.UpdateAgentInput{
		ActorUserID: pgstore.ID("operator"), ID: agent.ID, OwnerUserID: &blankOwner,
	}); !errors.Is(err, agentusecases.ErrAgentOwnerRequired) {
		t.Fatalf("expected ErrAgentOwnerRequired, got %v", err)
	}
	if _, err := agentusecases.UpdateAgent(ctx, deps, agentusecases.UpdateAgentInput{
		ActorUserID: pgstore.ID("operator"), ID: "ghost", Name: &blankName,
	}); !errors.Is(err, agentusecases.ErrAgentNotFound) {
		t.Fatalf("expected ErrAgentNotFound, got %v", err)
	}
	after, err := deps.AgentRepo.FindByID(ctx, tenancydomain.DefaultTenantID, agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after == nil || after.Name != "deploy-bot" || after.OwnerUserID != pgstore.ID("operator") {
		t.Fatalf("rejected updates changed the agent: %+v", after)
	}
	if len(*events) != 1 {
		t.Fatalf("rejected operations emitted events: %+v", *events)
	}
}

func TestGetAgentRejectsCrossTenant(t *testing.T) {
	deps, _ := newAgentDeps(t)
	now := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
	agent, err := agentusecases.RegisterAgent(defaultTenantCtx(), deps, agentusecases.RegisterAgentInput{
		Kind:        idmdomain.AgentKindAutonomous,
		ActorUserID: pgstore.ID("operator"), Name: "deploy-bot", Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	otherCtx := tenantCtx(pgstore.ID("acme"))
	if _, err := agentusecases.GetAgent(otherCtx, deps, agent.ID); !errors.Is(err, agentusecases.ErrAgentNotFound) {
		t.Fatalf("expected ErrAgentNotFound cross-tenant, got %v", err)
	}
}

func TestSetAgentDisabledThenEnable(t *testing.T) {
	ctx := defaultTenantCtx()
	deps, events := newAgentDeps(t)
	now := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
	agent, err := agentusecases.RegisterAgent(ctx, deps, agentusecases.RegisterAgentInput{
		Kind:        idmdomain.AgentKindAutonomous,
		ActorUserID: pgstore.ID("operator"), Name: "deploy-bot", Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	*events = (*events)[:0]

	disabled, err := agentusecases.SetAgentDisabled(ctx, deps, pgstore.ID("operator"), agent.ID, true, now)
	if err != nil {
		t.Fatal(err)
	}
	if disabled.Status != idmdomain.AgentStatusDisabled || disabled.DisabledAt == nil || disabled.IsActive() {
		t.Fatalf("disabled agent unexpected: %+v", disabled)
	}
	enabled, err := agentusecases.SetAgentDisabled(ctx, deps, pgstore.ID("operator"), agent.ID, false, now)
	if err != nil {
		t.Fatal(err)
	}
	if enabled.Status != idmdomain.AgentStatusActive || enabled.DisabledAt != nil || !enabled.IsActive() {
		t.Fatalf("enabled agent unexpected: %+v", enabled)
	}
	if !slices.Equal(agentEventTypes(*events), []string{"AgentDisabled", "AgentEnabled"}) {
		t.Fatalf("events = %v", agentEventTypes(*events))
	}
}

func TestKillAgentIsIrreversible(t *testing.T) {
	ctx := defaultTenantCtx()
	deps, events := newAgentDeps(t)
	now := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
	agent, err := agentusecases.RegisterAgent(ctx, deps, agentusecases.RegisterAgentInput{
		Kind:        idmdomain.AgentKindAutonomous,
		ActorUserID: pgstore.ID("operator"), Name: "deploy-bot", Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	*events = (*events)[:0]

	killed, err := agentusecases.KillAgent(ctx, deps, pgstore.ID("operator"), agent.ID, now)
	if err != nil {
		t.Fatal(err)
	}
	if killed.Status != idmdomain.AgentStatusKilled || killed.KilledAt == nil || killed.IsActive() {
		t.Fatalf("killed agent unexpected: %+v", killed)
	}
	// 再 kill / enable / update は reject
	if _, err := agentusecases.KillAgent(ctx, deps, pgstore.ID("operator"), agent.ID, now); !errors.Is(err, agentusecases.ErrAgentKilled) {
		t.Fatalf("expected ErrAgentKilled on re-kill, got %v", err)
	}
	if _, err := agentusecases.SetAgentDisabled(ctx, deps, pgstore.ID("operator"), agent.ID, false, now); !errors.Is(err, agentusecases.ErrAgentKilled) {
		t.Fatalf("expected ErrAgentKilled on enable-after-kill, got %v", err)
	}
	if _, err := agentusecases.UpdateAgent(ctx, deps, agentusecases.UpdateAgentInput{
		ActorUserID: pgstore.ID("operator"), ID: agent.ID, Name: new("x"),
	}); !errors.Is(err, agentusecases.ErrAgentKilled) {
		t.Fatalf("expected ErrAgentKilled on update-after-kill, got %v", err)
	}
	if !slices.Equal(agentEventTypes(*events), []string{"AgentKilled"}) {
		t.Fatalf("events = %v", agentEventTypes(*events))
	}
}

func TestUpdateAgentOwnerChangeEmitsOwnerChanged(t *testing.T) {
	ctx := defaultTenantCtx()
	deps, events := newAgentDeps(t)
	now := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
	agent, err := agentusecases.RegisterAgent(ctx, deps, agentusecases.RegisterAgentInput{
		Kind:        idmdomain.AgentKindAutonomous,
		ActorUserID: pgstore.ID("operator"), Name: "deploy-bot", Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	*events = (*events)[:0]

	updated, err := agentusecases.UpdateAgent(ctx, deps, agentusecases.UpdateAgentInput{
		ActorUserID: pgstore.ID("operator"), ID: agent.ID, OwnerUserID: new(pgstore.ID("user_new")), Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.OwnerUserID != pgstore.ID("user_new") {
		t.Fatalf("owner not changed: %q", updated.OwnerUserID)
	}
	if !slices.Equal(agentEventTypes(*events), []string{"AgentUpdated", "AgentOwnerChanged"}) {
		t.Fatalf("events = %v", agentEventTypes(*events))
	}
}

func TestRegisterAndUpdateAgentRejectUnknownOwner(t *testing.T) {
	ctx := defaultTenantCtx()
	deps, events := newAgentDeps(t)
	now := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
	if _, err := agentusecases.RegisterAgent(ctx, deps, agentusecases.RegisterAgentInput{
		Kind:        idmdomain.AgentKindAutonomous,
		ActorUserID: pgstore.ID("operator"), Name: "deploy-bot", OwnerUserID: "ghost", Now: now,
	}); !errors.Is(err, agentusecases.ErrAgentOwnerNotFound) {
		t.Fatalf("expected ErrAgentOwnerNotFound on register, got %v", err)
	}
	agents, err := deps.AgentRepo.ListAll(ctx, tenancydomain.DefaultTenantID)
	if err != nil {
		t.Fatal(err)
	}
	if len(agents) != 0 || len(*events) != 0 {
		t.Fatalf("rejected registration left agents=%+v events=%+v", agents, *events)
	}
	agent, err := agentusecases.RegisterAgent(ctx, deps, agentusecases.RegisterAgentInput{
		Kind:        idmdomain.AgentKindAutonomous,
		ActorUserID: pgstore.ID("operator"), Name: "deploy-bot", Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := agentusecases.UpdateAgent(ctx, deps, agentusecases.UpdateAgentInput{
		ActorUserID: pgstore.ID("operator"), ID: agent.ID, OwnerUserID: new("ghost"), Now: now,
	}); !errors.Is(err, agentusecases.ErrAgentOwnerNotFound) {
		t.Fatalf("expected ErrAgentOwnerNotFound on update, got %v", err)
	}
	after, err := deps.AgentRepo.FindByID(ctx, tenancydomain.DefaultTenantID, agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after == nil || after.OwnerUserID != pgstore.ID("operator") {
		t.Fatalf("rejected owner update changed the agent: %+v", after)
	}
	if len(*events) != 1 {
		t.Fatalf("rejected owner update emitted events: %+v", *events)
	}
}

func TestBindUnbindCredentialAndFindByClientID(t *testing.T) {
	ctx := defaultTenantCtx()
	deps, events := newAgentDeps(t)
	now := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
	agent, err := agentusecases.RegisterAgent(ctx, deps, agentusecases.RegisterAgentInput{
		Kind:        idmdomain.AgentKindAutonomous,
		ActorUserID: pgstore.ID("operator"), Name: "deploy-bot", Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	*events = (*events)[:0]

	if err := agentusecases.BindCredential(ctx, deps, pgstore.ID("operator"), agent.ID, "svc_client", now); err != nil {
		t.Fatal(err)
	}
	// 冪等再束縛は event を増やさない
	if err := agentusecases.BindCredential(ctx, deps, pgstore.ID("operator"), agent.ID, "svc_client", now); err != nil {
		t.Fatal(err)
	}
	// 未知 client は reject
	if err := agentusecases.BindCredential(ctx, deps, pgstore.ID("operator"), agent.ID, "ghost", now); !errors.Is(err, agentusecases.ErrAgentClientNotFound) {
		t.Fatalf("expected ErrAgentClientNotFound, got %v", err)
	}

	found, err := deps.AgentRepo.FindByClientID(ctx, tenancydomain.DefaultTenantID, "svc_client")
	if err != nil {
		t.Fatal(err)
	}
	if found == nil || found.ID != agent.ID {
		t.Fatalf("FindByClientID returned %+v", found)
	}

	view, err := agentusecases.GetAgent(ctx, deps, agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(view.ClientIDs, []string{"svc_client"}) {
		t.Fatalf("client_ids = %v", view.ClientIDs)
	}

	if err := agentusecases.UnbindCredential(ctx, deps, pgstore.ID("operator"), agent.ID, "svc_client", now); err != nil {
		t.Fatal(err)
	}
	found, err = deps.AgentRepo.FindByClientID(ctx, tenancydomain.DefaultTenantID, "svc_client")
	if err != nil {
		t.Fatal(err)
	}
	if found != nil {
		t.Fatalf("expected nil after unbind, got %+v", found)
	}

	if !slices.Equal(agentEventTypes(*events), []string{"AgentCredentialBound", "AgentCredentialUnbound"}) {
		t.Fatalf("events = %v", agentEventTypes(*events))
	}
}

// 別テナントの OAuth2Client は存在しないものとして拒否し、関連付けを残さないこと。
//
//spec:covers EX-IDMANAGEMENT-074-05: 別テナントの client_id のバインドが ErrAgentClientNotFound で拒否され、Agent に関連付けが残らないこと。
func TestBindCredentialRejectsClientOfAnotherTenant(t *testing.T) {
	deps, events := newAgentDeps(t)
	now := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
	acme := tenantCtx(pgstore.ID("acme"))
	agent, err := agentusecases.RegisterAgent(acme, deps, agentusecases.RegisterAgentInput{
		Kind:        idmdomain.AgentKindAutonomous,
		ActorUserID: pgstore.ID("operator"), Name: "batch-agent", OwnerUserID: pgstore.ID("acme_owner"), Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	*events = (*events)[:0]

	// svc_client は default テナントのクライアントである。
	if err := agentusecases.BindCredential(acme, deps, pgstore.ID("operator"), agent.ID, "svc_client", now); !errors.Is(err, agentusecases.ErrAgentClientNotFound) {
		t.Fatalf("expected ErrAgentClientNotFound, got %v", err)
	}
	view, err := agentusecases.GetAgent(acme, deps, agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.ClientIDs) != 0 || len(*events) != 0 {
		t.Fatalf("client_ids = %v, events = %v", view.ClientIDs, agentEventTypes(*events))
	}
}

// 拒否を書いた後に束縛する実装と区別するため、関連付けとイベントが残らないことまで読む。
//
//spec:covers EX-IDMANAGEMENT-074-06: 共有シークレットで認証するクライアントのバインドが ErrAgentClientAuthMethodNotAllowed で拒否され、Agent に関連付けもイベントも残らないこと。
func TestBindCredentialRejectsSharedSecretClient(t *testing.T) {
	ctx := defaultTenantCtx()
	deps, events := newAgentDeps(t)
	now := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
	agent, err := agentusecases.RegisterAgent(ctx, deps, agentusecases.RegisterAgentInput{
		Kind:        idmdomain.AgentKindAutonomous,
		ActorUserID: pgstore.ID("operator"), Name: "batch-agent", Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	*events = (*events)[:0]

	err = agentusecases.BindCredential(ctx, deps, pgstore.ID("operator"), agent.ID, "secret_client", now)
	if !errors.Is(err, agentusecases.ErrAgentClientAuthMethodNotAllowed) {
		t.Fatalf("expected ErrAgentClientAuthMethodNotAllowed, got %v", err)
	}
	view, err := agentusecases.GetAgent(ctx, deps, agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.ClientIDs) != 0 || len(*events) != 0 {
		t.Fatalf("client_ids = %v, events = %v", view.ClientIDs, agentEventTypes(*events))
	}
}

func TestBindCredentialRejectsClientAlreadyBoundToAnotherAgent(t *testing.T) {
	ctx := defaultTenantCtx()
	deps, _ := newAgentDeps(t)
	now := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
	first, err := agentusecases.RegisterAgent(ctx, deps, agentusecases.RegisterAgentInput{
		Kind:        idmdomain.AgentKindAutonomous,
		ActorUserID: pgstore.ID("operator"), Name: "deploy-bot", Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := agentusecases.RegisterAgent(ctx, deps, agentusecases.RegisterAgentInput{
		Kind:        idmdomain.AgentKindAutonomous,
		ActorUserID: pgstore.ID("operator"), Name: "report-bot", Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := agentusecases.BindCredential(ctx, deps, pgstore.ID("operator"), first.ID, "svc_client", now); err != nil {
		t.Fatal(err)
	}
	if err := agentusecases.BindCredential(ctx, deps, pgstore.ID("operator"), second.ID, "svc_client", now); !errors.Is(err, agentusecases.ErrAgentClientBound) {
		t.Fatalf("expected ErrAgentClientBound, got %v", err)
	}
}

func TestDeleteAgentEmitsAgentDeleted(t *testing.T) {
	ctx := defaultTenantCtx()
	deps, events := newAgentDeps(t)
	now := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
	agent, err := agentusecases.RegisterAgent(ctx, deps, agentusecases.RegisterAgentInput{
		Kind:        idmdomain.AgentKindAutonomous,
		ActorUserID: pgstore.ID("operator"), Name: "deploy-bot", Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	*events = (*events)[:0]
	if err := agentusecases.DeleteAgent(ctx, deps, pgstore.ID("operator"), agent.ID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := agentusecases.GetAgent(ctx, deps, agent.ID); !errors.Is(err, agentusecases.ErrAgentNotFound) {
		t.Fatalf("expected ErrAgentNotFound after delete, got %v", err)
	}
	if !slices.Equal(agentEventTypes(*events), []string{"AgentDeleted"}) {
		t.Fatalf("events = %v", agentEventTypes(*events))
	}
}

func TestDeleteKilledAgentIsRejected(t *testing.T) {
	ctx := defaultTenantCtx()
	deps, _ := newAgentDeps(t)
	now := time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
	agent, err := agentusecases.RegisterAgent(ctx, deps, agentusecases.RegisterAgentInput{
		Kind:        idmdomain.AgentKindAutonomous,
		ActorUserID: pgstore.ID("operator"), Name: "deploy-bot", Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := agentusecases.KillAgent(ctx, deps, pgstore.ID("operator"), agent.ID, now); err != nil {
		t.Fatal(err)
	}
	if err := agentusecases.DeleteAgent(ctx, deps, pgstore.ID("operator"), agent.ID, now); !errors.Is(err, agentusecases.ErrAgentKilled) {
		t.Fatalf("expected ErrAgentKilled, got %v", err)
	}
	found, err := agentusecases.GetAgent(ctx, deps, agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if found.Agent.Status != idmdomain.AgentStatusKilled {
		t.Fatalf("agent was deleted or changed: %+v", found.Agent)
	}
}
