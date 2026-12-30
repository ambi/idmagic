package usecases

// REQ-OAUTH2-050 をトークン交換の経路で確かめる。交換は人間の承認を
// 記録しないため、交換に関与する Agent のいずれかが Supervised なら発行しない。
// 判定そのものは idmagic/oauth2/usecases の TestAgentRequiresHumanApproval が持ち、
// ここは ExchangeToken が関与する Agent をすべて洗い出していることを見る。

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"

	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/kernel"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
)

func seedSupervisionAgent(t *testing.T, repo agentports.AgentRepository, id, clientID string, kind idmdomain.AgentKind) {
	t.Helper()
	now, owner := time.Now().UTC(), pgstore.ID("owner_1")
	pgstore.SeedUsers(t, kernel.DefaultTenantID, owner)
	if err := repo.Create(testing_tenant.Default(context.Background()), &agentdomain.Agent{
		ID: id, TenantID: kernel.DefaultTenantID, Name: id, Kind: idmdomain.AgentKindAutonomous, OwnerUserID: owner,
		Status: idmdomain.AgentStatusActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	pgstore.StoreAgentKind(t, id, string(kind))
	if clientID != "" {
		pgstore.SeedClients(t, kernel.DefaultTenantID, clientID)
		if _, err := repo.AddBinding(testing_tenant.Default(context.Background()), &agentdomain.AgentCredentialBinding{
			AgentID: id, ClientID: clientID, CreatedAt: now,
		}); err != nil {
			t.Fatalf("seed binding: %v", err)
		}
	}
}

func assertApprovalRequired(t *testing.T, issuer *recordingIssuer, events []spec.DomainEvent, err error, agentID string) {
	t.Helper()
	var oauthErr *OAuthError
	if !errors.As(err, &oauthErr) || oauthErr.Code != "unauthorized_client" {
		t.Fatalf("expected unauthorized_client, got %v", err)
	}
	if issuer.calls != 0 {
		t.Fatal("a token was issued for a supervised agent")
	}
	for _, e := range events {
		if required, is := e.(*oauthdomain.AgentApprovalRequired); is && required.AgentID == agentID {
			return
		}
	}
	t.Fatalf("expected AgentApprovalRequired for %q, got %v", agentID, events)
}

//spec:covers EX-OAUTH2-050-05: ワークロード ID の attestation が Supervised な Agent の client へ写る交換は unauthorized_client で拒否され、トークンは発行されない。
func TestExchangeTokenRejectsSupervisedWorkloadAgent(t *testing.T) {
	issuer := &recordingIssuer{}
	deps := newExchangeTokenDeps(t, issuer, nil)
	deps.ClientRepo.(*pgstore.OAuth2ClientRepository).Seed(&oauthdomain.OAuth2Client{
		ClientID: "agent-bound-client", ClientType: spec.ClientConfidential,
		GrantTypes: []spec.GrantType{spec.GrantClientCredentials}, Scope: "read",
		CreatedAt: time.Now().UTC(),
	})
	agentRepo := idmanagement.NewPostgresModule(pgstore.DB(t)).AgentRepo
	seedSupervisionAgent(t, agentRepo, pgstore.ID("agent_1"), "agent-bound-client", idmdomain.AgentKindSupervised)
	deps.AgentRepo = agentRepo
	deps.WorkloadVerifier = fakeWorkloadVerifier{grant: &workloaddomain.WorkloadIdentityGrant{
		AgentID: pgstore.ID("agent_1"), ClientID: "agent-bound-client",
		TrustBundleID: "bundle_1", BindingID: "binding_1",
	}}
	var events []spec.DomainEvent
	deps.Emit = func(e spec.DomainEvent) { events = append(events, e) }

	_, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
		ClientID: "client", SubjectToken: "external-svid",
		SubjectTokenType: tokenTypeJWTURN, Resource: []string{"https://api.example"},
	}, time.Now().UTC())
	assertApprovalRequired(t, issuer, events, err, pgstore.ID("agent_1"))
}

// 一つの承認は一つのトークンに対応し、派生トークンへは継承しない。
//
//spec:covers EX-OAUTH2-050-06: 承認を経て発行済みのトークンであっても、そこからの派生は unauthorized_client で拒否される。
func TestExchangeTokenRejectsSupervisedSubjectAgent(t *testing.T) {
	testExchangeTokenRejectsSubjectAgent(t, idmdomain.AgentKindSupervised)
}

//spec:covers EX-OAUTH2-050-03: トークン交換に関与する Agent の区分が未知なら unauthorized_client で拒否する。
func TestExchangeTokenRejectsSubjectAgentWithUnknownStoredKind(t *testing.T) {
	testExchangeTokenRejectsSubjectAgent(t, idmdomain.AgentKind("mystery"))
}

func testExchangeTokenRejectsSubjectAgent(t *testing.T, kind idmdomain.AgentKind) {
	t.Helper()
	issuer := &recordingIssuer{}
	deps := newExchangeTokenDeps(t, issuer, map[string]*oauthports.IntrospectionResult{
		"approved": {Active: true, Sub: "agent-bound-client", Scope: "read write", AgentID: pgstore.ID("agent_1")},
	})
	agentRepo := idmanagement.NewPostgresModule(pgstore.DB(t)).AgentRepo
	seedSupervisionAgent(t, agentRepo, pgstore.ID("agent_1"), "agent-bound-client", kind)
	deps.AgentRepo = agentRepo
	var events []spec.DomainEvent
	deps.Emit = func(e spec.DomainEvent) { events = append(events, e) }

	_, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
		ClientID: "client", SubjectToken: "approved", Resource: []string{"https://api.example"},
	}, time.Now().UTC())
	assertApprovalRequired(t, issuer, events, err, pgstore.ID("agent_1"))
}

//spec:covers EX-OAUTH2-050-01: 交換を行うクライアント自身が Supervised な Agent に束縛されているなら、利用者のトークンを代行する交換も unauthorized_client で拒否され、AgentApprovalRequired が残る。
func TestExchangeTokenRejectsSupervisedActingClient(t *testing.T) {
	testExchangeTokenRejectsActingClient(t, idmdomain.AgentKindSupervised)
}

//spec:covers EX-OAUTH2-050-03: トークン交換を要求するクライアントに束縛された Agent の区分が未知なら unauthorized_client で拒否する。
func TestExchangeTokenRejectsActingClientWithUnknownStoredKind(t *testing.T) {
	testExchangeTokenRejectsActingClient(t, idmdomain.AgentKind("mystery"))
}

func testExchangeTokenRejectsActingClient(t *testing.T, kind idmdomain.AgentKind) {
	t.Helper()
	issuer := &recordingIssuer{}
	deps := newExchangeTokenDeps(t, issuer, map[string]*oauthports.IntrospectionResult{
		"subj": {Active: true, Sub: pgstore.ID("user-1"), Scope: "read write"},
	})
	agentRepo := idmanagement.NewPostgresModule(pgstore.DB(t)).AgentRepo
	seedSupervisionAgent(t, agentRepo, pgstore.ID("agent_2"), "client", kind)
	deps.AgentRepo = agentRepo
	var events []spec.DomainEvent
	deps.Emit = func(e spec.DomainEvent) { events = append(events, e) }

	_, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
		ClientID: "client", SubjectToken: "subj", Resource: []string{"https://api.example"},
	}, time.Now().UTC())
	assertApprovalRequired(t, issuer, events, err, pgstore.ID("agent_2"))
}

//spec:covers EX-OAUTH2-050-07: 交換に関与するどの Agent も autonomous なら交換は成立する。
func TestExchangeTokenAllowsAutonomousAgents(t *testing.T) {
	issuer := &recordingIssuer{}
	deps := newExchangeTokenDeps(t, issuer, map[string]*oauthports.IntrospectionResult{
		"subj": {Active: true, Sub: "agent-bound-client", Scope: "read write", AgentID: pgstore.ID("agent_1")},
	})
	deps.ClientRepo.(*pgstore.OAuth2ClientRepository).Seed(&oauthdomain.OAuth2Client{
		ClientID: "agent-bound-client", ClientType: spec.ClientConfidential, Scope: "read write", CreatedAt: time.Now().UTC(),
	})
	agentRepo := idmanagement.NewPostgresModule(pgstore.DB(t)).AgentRepo
	seedSupervisionAgent(t, agentRepo, pgstore.ID("agent_1"), "agent-bound-client", idmdomain.AgentKindAutonomous)
	seedSupervisionAgent(t, agentRepo, pgstore.ID("agent_2"), "client", idmdomain.AgentKindAutonomous)
	deps.AgentRepo = agentRepo

	if _, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
		ClientID: "client", SubjectToken: "subj", Resource: []string{"https://api.example"},
	}, time.Now().UTC()); err != nil {
		t.Fatalf("expected autonomous agents to be unaffected: %v", err)
	}
	if issuer.calls != 1 {
		t.Fatalf("expected one issuance, got %d", issuer.calls)
	}
}

//spec:covers EX-OAUTH2-050-03: ワークロード認可グラントの対応先の区分が未知なら発行前に拒否する。
func TestWorkloadGrantRejectsLinkedAgentWithUnknownStoredKind(t *testing.T) {
	ctx := testing_tenant.Default(t.Context())
	agentRepo := idmanagement.NewPostgresModule(pgstore.DB(t)).AgentRepo
	agentID := pgstore.ID("agent_1")
	seedSupervisionAgent(t, agentRepo, agentID, "", idmdomain.AgentKind("mystery"))
	var events []spec.DomainEvent
	reason, err := rejectLinkedAgent(ctx, AgentIssuanceDeps{
		AgentRepo: agentRepo,
		Emit:      func(e spec.DomainEvent) { events = append(events, e) },
	}, workloaddomain.VerifiedWAG{
		TenantID: kernel.DefaultTenantID,
		Link:     workloaddomain.WAGAgentLink{AgentID: agentID},
	}, time.Now().UTC())
	oauthErr, ok := errors.AsType[*OAuthError](err)
	if !ok || oauthErr.Code != "unauthorized_client" || reason != "agent_requires_approval" {
		t.Fatalf("reason=%q err=%v, want unauthorized_client and agent_requires_approval", reason, err)
	}
	if len(events) != 1 {
		t.Fatalf("got %d events, want one", len(events))
	}
	required, ok := events[0].(*oauthdomain.AgentApprovalRequired)
	if !ok || required.AgentID != agentID || required.Kind != "mystery" {
		t.Fatalf("unexpected approval event: %+v", events[0])
	}
}
