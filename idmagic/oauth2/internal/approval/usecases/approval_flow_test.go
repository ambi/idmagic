package usecases_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"

	agentdomain "github.com/ambi/idmagic/idmagic/idmanagement/agent/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	approvalusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/approval/usecases"
	"github.com/ambi/idmagic/idmagic/oauth2/internal/testing_detailtypes"
	oauthusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/usecases"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	notificationports "github.com/ambi/idmagic/idmagic/shared/notification/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

//spec:covers REQ-OAUTH2-041: CIBA requires exactly one hint and an openid scope.
func TestValidateStartApprovalInputRejectsMalformedCIBARequest(t *testing.T) {
	tests := []approvalusecases.StartApprovalInput{
		{LoginHint: "alice", Scope: "profile"},
		{Scope: "openid"},
		{LoginHint: "alice", IDTokenHint: "token", Scope: "openid"},
	}
	for _, input := range tests {
		if err := approvalusecases.ValidateStartApprovalInput(input); err == nil {
			t.Fatalf("ValidateStartApprovalInput(%+v) accepted malformed request", input)
		}
	}
}

type recordingNotifier struct {
	notification notificationports.Notification
}

func (n *recordingNotifier) Notify(_ context.Context, notification notificationports.Notification) bool {
	n.notification = notification
	return true
}

func TestStartApprovalNotificationUsesFallbacksWithoutAgentOrBindingMessage(t *testing.T) {
	ctx := tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{ID: pgstore.ID("tenant-a")}, "", "")
	clientRepo := pgstore.NewClientRepository(t)
	clientRepo.Seed(&oauthdomain.OAuth2Client{
		TenantID: pgstore.ID("tenant-a"), ClientID: "demo-client", ClientType: spec.ClientConfidential,
		GrantTypes: []spec.GrantType{spec.GrantCiba}, Scope: "openid",
	})
	email := "alice@example.com"
	userRepo := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	if err := testing_put.User(context.Background(), userRepo, &userdomain.User{
		ID: pgstore.ID("alice-id"), TenantID: pgstore.ID("tenant-a"), PreferredUsername: "alice", Email: &email,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	notifier := &recordingNotifier{}
	_, err := approvalusecases.StartApproval(ctx, approvalusecases.StartApprovalDeps{
		ClientRepo: clientRepo, UserRepo: userRepo, Store: pgstore.NewApprovalRequestStore(t),
		Notifier: notifier, ApprovalURL: "https://idp.example/account/approvals",
	}, approvalusecases.StartApprovalInput{ClientID: "demo-client", LoginHint: "alice", Scope: "openid"}, time.Now().UTC())
	if err != nil {
		t.Fatalf("StartApproval() error = %v", err)
	}
	if got := notifier.notification.Vars["agent_name"]; got != "—" {
		t.Fatalf("agent_name = %q, want fallback", got)
	}
	if got := notifier.notification.Vars["binding_message"]; got != "—" {
		t.Fatalf("binding_message = %q, want fallback", got)
	}
}

type recordingTokenIssuer struct {
	mu          sync.Mutex
	accessCalls int
	accessInput oauthports.AccessTokenInput
}

func (i *recordingTokenIssuer) SignAccessToken(_ context.Context, in oauthports.AccessTokenInput) (string, string, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.accessCalls++
	i.accessInput = in
	return "access-token", "jti-1", nil
}

func (*recordingTokenIssuer) SignIDToken(context.Context, oauthports.IDTokenInput) (string, error) {
	return "id-token", nil
}

func (*recordingTokenIssuer) AccessTokenTTLSeconds() int { return 300 }
func (*recordingTokenIssuer) IDTokenTTLSeconds() int     { return 300 }

type approvalFixture struct {
	ctx          context.Context
	store        *pgstore.ApprovalRequestStore
	startDeps    approvalusecases.StartApprovalDeps
	exchangeDeps approvalusecases.ExchangeApprovalDeps
	issuer       *recordingTokenIssuer
	agentRepo    agentports.AgentRepository
}

func newApprovalFixture(t *testing.T) approvalFixture {
	t.Helper()
	ctx := tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{ID: pgstore.ID("tenant-a")}, "", "")
	clientRepo := pgstore.NewClientRepository(t)
	clientRepo.Seed(&oauthdomain.OAuth2Client{
		TenantID: pgstore.ID("tenant-a"), ClientID: "agent-app", ClientType: spec.ClientConfidential,
		GrantTypes: []spec.GrantType{spec.GrantCiba}, Scope: "openid payments.write",
	})
	clientRepo.Seed(&oauthdomain.OAuth2Client{
		TenantID: pgstore.ID("tenant-a"), ClientID: "other-app", ClientType: spec.ClientConfidential,
		GrantTypes: []spec.GrantType{spec.GrantCiba}, Scope: "openid",
	})
	userRepo := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	if err := testing_put.User(context.Background(), userRepo, &userdomain.User{
		ID: pgstore.ID("alice-id"), TenantID: pgstore.ID("tenant-a"), PreferredUsername: "alice",
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	store := pgstore.NewApprovalRequestStore(t)
	issuer := &recordingTokenIssuer{}
	detailTypes := &testing_detailtypes.Repository{}
	detailTypes.Seed(&oauthdomain.AuthorizationDetailType{
		TenantID: pgstore.ID("tenant-a"), Type: "payment_initiation", State: oauthdomain.DetailTypeEnabled,
		Schema: oauthdomain.AuthorizationDetailsSchema{}, DisplayTemplate: "Payment request",
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	})
	agentRepo := idmanagement.NewPostgresModule(pgstore.DB(t)).AgentRepo
	agent := &agentdomain.Agent{
		ID: pgstore.ID("agent-1"), TenantID: pgstore.ID("tenant-a"), Name: "Expense Agent",
		Kind: idmdomain.AgentKindSupervised, OwnerUserID: pgstore.ID("alice-id"),
		Status: idmdomain.AgentStatusActive, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if err := testing_put.Agent(ctx, agentRepo, agent); err != nil {
		t.Fatal(err)
	}
	if added, err := agentRepo.AddBinding(ctx, &agentdomain.AgentCredentialBinding{
		AgentID: agent.ID, ClientID: "agent-app", CreatedAt: time.Now().UTC(),
	}); err != nil || !added {
		t.Fatalf("bind agent: added = %v, err = %v", added, err)
	}
	return approvalFixture{
		ctx: ctx, store: store, issuer: issuer, agentRepo: agentRepo,
		startDeps: approvalusecases.StartApprovalDeps{
			ClientRepo: clientRepo, UserRepo: userRepo, AgentRepo: agentRepo, Store: store,
			AuthzDetailTypeRepo: detailTypes,
		},
		exchangeDeps: approvalusecases.ExchangeApprovalDeps{
			ClientRepo: clientRepo, UserRepo: userRepo, AgentRepo: agentRepo,
			Store: store, TokenIssuer: issuer,
		},
	}
}

// Pending polling, slow_down, approval, token claims, and replay are one flow.
//
//spec:covers EX-OAUTH2-041-09, EX-OAUTH2-041-10, EX-OAUTH2-042-01, EX-OAUTH2-042-04: a token appears only once the request is Approved, the replay refuses with invalid_grant, and the record stays Consumed.
func TestApprovalFlowPollingDecisionAndReplay(t *testing.T) {
	f := newApprovalFixture(t)
	t0 := time.Now().UTC()
	started, err := approvalusecases.StartApproval(f.ctx, f.startDeps, approvalusecases.StartApprovalInput{
		ClientID: "agent-app", LoginHint: "alice", Scope: "openid payments.write",
		AuthorizationDetailsRaw: `[{"type":"payment_initiation"}]`,
	}, t0)
	if err != nil {
		t.Fatal(err)
	}
	exchange := approvalusecases.ExchangeApprovalInput{ClientID: "agent-app", AuthReqID: started.AuthReqID}
	if _, err := approvalusecases.ExchangeApproval(f.ctx, f.exchangeDeps, exchange, t0); approvalOAuthErrorCode(err) != "authorization_pending" {
		t.Fatalf("first poll: %v", err)
	}
	if _, err := approvalusecases.ExchangeApproval(f.ctx, f.exchangeDeps, exchange, t0.Add(time.Second)); approvalOAuthErrorCode(err) != "slow_down" {
		t.Fatalf("fast poll: %v", err)
	}
	records, err := f.store.ListPendingForUser(f.ctx, pgstore.ID("alice-id"), time.Now().UTC())
	if err != nil || len(records) != 1 {
		t.Fatalf("pending records = %d, err = %v", len(records), err)
	}
	if err := approvalusecases.DecideApproval(f.ctx, f.store, nil, pgstore.ID("alice-id"), records[0].ID, true, t0.Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	result, err := approvalusecases.ExchangeApproval(f.ctx, f.exchangeDeps, exchange, t0.Add(11*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if result.AccessToken == "" || result.IDToken == "" || result.Scope != "openid payments.write" {
		t.Fatalf("unexpected token response: %+v", result)
	}
	if f.issuer.accessInput.Sub != pgstore.ID("alice-id") || f.issuer.accessInput.AgentID != "" || !slices.Equal(f.issuer.accessInput.AgentChain, []string{pgstore.ID("agent-1")}) || len(f.issuer.accessInput.AuthorizationDetails) != 1 {
		t.Fatalf("unexpected access token input: %+v", f.issuer.accessInput)
	}
	if _, err := approvalusecases.ExchangeApproval(f.ctx, f.exchangeDeps, exchange, t0.Add(12*time.Second)); approvalOAuthErrorCode(err) != "invalid_grant" {
		t.Fatalf("replay: %v", err)
	}
	if f.issuer.accessCalls != 1 {
		t.Fatalf("token issues = %d, want the replay to have issued nothing", f.issuer.accessCalls)
	}
	consumed, err := f.store.FindByID(f.ctx, records[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if consumed.State != spec.ApprovalConsumed {
		t.Fatalf("state after replay = %v, want %v", consumed.State, spec.ApprovalConsumed)
	}
}

// An exchange that answered "denied" while still issuing would look identical from the
// error alone, so the test reads the issuance count and the stored state too.
//
//spec:covers REQ-OAUTH2-042, EX-OAUTH2-042-02: a denied approval never becomes a token — the refusal is access_denied, no token is issued, and the request is left Denied.
func TestApprovalExchangeRejectsDeniedRequest(t *testing.T) {
	f := newApprovalFixture(t)
	t0 := time.Now().UTC()
	started, err := approvalusecases.StartApproval(f.ctx, f.startDeps, approvalusecases.StartApprovalInput{
		ClientID: "agent-app", LoginHint: "alice", Scope: "openid",
	}, t0)
	if err != nil {
		t.Fatal(err)
	}
	records, _ := f.store.ListPendingForUser(f.ctx, pgstore.ID("alice-id"), time.Now().UTC())
	if err := approvalusecases.DecideApproval(f.ctx, f.store, nil, pgstore.ID("alice-id"), records[0].ID, false, t0.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	_, err = approvalusecases.ExchangeApproval(f.ctx, f.exchangeDeps, approvalusecases.ExchangeApprovalInput{
		ClientID: "agent-app", AuthReqID: started.AuthReqID,
	}, t0.Add(2*time.Second))
	if approvalOAuthErrorCode(err) != "access_denied" {
		t.Fatalf("exchange error = %v, want access_denied", err)
	}
	if f.issuer.accessCalls != 0 {
		t.Fatalf("token issues = %d, want the refusal to have issued nothing", f.issuer.accessCalls)
	}
	record, err := f.store.FindByID(f.ctx, records[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if record.State != spec.ApprovalDenied {
		t.Fatalf("state = %v, want the refused exchange to leave the request denied", record.State)
	}
}

//spec:covers REQ-OAUTH2-042, EX-OAUTH2-042-08: the agent kill switch is checked again after human approval, so the exchange refuses with invalid_grant and issues no token.
func TestApprovalExchangeFailsClosedAfterAgentKill(t *testing.T) {
	f := newApprovalFixture(t)
	t0 := time.Now().UTC()
	started, err := approvalusecases.StartApproval(f.ctx, f.startDeps, approvalusecases.StartApprovalInput{
		ClientID: "agent-app", LoginHint: "alice", Scope: "openid",
	}, t0)
	if err != nil {
		t.Fatal(err)
	}
	records, _ := f.store.ListPendingForUser(f.ctx, pgstore.ID("alice-id"), time.Now().UTC())
	if err := approvalusecases.DecideApproval(f.ctx, f.store, nil, pgstore.ID("alice-id"), records[0].ID, true, t0.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	agent, err := f.agentRepo.FindByID(f.ctx, pgstore.ID("tenant-a"), pgstore.ID("agent-1"))
	if err != nil {
		t.Fatal(err)
	}
	agent.Status = idmdomain.AgentStatusKilled
	killedAt := t0.Add(2 * time.Second)
	agent.KilledAt = &killedAt
	if err := testing_put.Agent(f.ctx, f.agentRepo, agent); err != nil {
		t.Fatal(err)
	}
	_, err = approvalusecases.ExchangeApproval(f.ctx, f.exchangeDeps, approvalusecases.ExchangeApprovalInput{
		ClientID: "agent-app", AuthReqID: started.AuthReqID,
	}, t0.Add(3*time.Second))
	if approvalOAuthErrorCode(err) != "invalid_grant" || f.issuer.accessCalls != 0 {
		t.Fatalf("exchange error = %v, token issues = %d", err, f.issuer.accessCalls)
	}
}

//spec:covers REQ-OAUTH2-042, EX-OAUTH2-042-06, EX-OAUTH2-042-07: a bearer secret is bound to both its client and tenant, so neither another client nor another realm can exchange it.
func TestApprovalExchangeRejectsOtherClientAndTenant(t *testing.T) {
	f := newApprovalFixture(t)
	t0 := time.Now().UTC()
	started, err := approvalusecases.StartApproval(f.ctx, f.startDeps, approvalusecases.StartApprovalInput{
		ClientID: "agent-app", LoginHint: "alice", Scope: "openid",
	}, t0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := approvalusecases.ExchangeApproval(f.ctx, f.exchangeDeps, approvalusecases.ExchangeApprovalInput{
		ClientID: "other-app", AuthReqID: started.AuthReqID,
	}, t0); approvalOAuthErrorCode(err) != "invalid_grant" {
		t.Fatalf("other client: %v", err)
	}
	otherTenant := tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{ID: pgstore.ID("tenant-b")}, "", "")
	if _, err := approvalusecases.ExchangeApproval(otherTenant, f.exchangeDeps, approvalusecases.ExchangeApprovalInput{
		ClientID: "agent-app", AuthReqID: started.AuthReqID,
	}, t0); approvalOAuthErrorCode(err) != "invalid_grant" {
		t.Fatalf("other tenant: %v", err)
	}
}

//spec:covers REQ-OAUTH2-042, EX-OAUTH2-042-05: concurrent exchanges consume an approved request exactly once, so one of the two gets a token and the other gets invalid_grant.
func TestApprovalExchangeConcurrentConsume(t *testing.T) {
	f := newApprovalFixture(t)
	t0 := time.Now().UTC()
	started, err := approvalusecases.StartApproval(f.ctx, f.startDeps, approvalusecases.StartApprovalInput{
		ClientID: "agent-app", LoginHint: "alice", Scope: "openid",
	}, t0)
	if err != nil {
		t.Fatal(err)
	}
	records, _ := f.store.ListPendingForUser(f.ctx, pgstore.ID("alice-id"), time.Now().UTC())
	if err := approvalusecases.DecideApproval(f.ctx, f.store, nil, pgstore.ID("alice-id"), records[0].ID, true, t0.Add(time.Second)); err != nil {
		t.Fatal(err)
	}

	results := make(chan error, 2)
	input := approvalusecases.ExchangeApprovalInput{ClientID: "agent-app", AuthReqID: started.AuthReqID}
	for range 2 {
		go func() {
			_, exchangeErr := approvalusecases.ExchangeApproval(f.ctx, f.exchangeDeps, input, t0.Add(2*time.Second))
			results <- exchangeErr
		}()
	}
	successes := 0
	for range 2 {
		if err := <-results; err == nil {
			successes++
		} else if approvalOAuthErrorCode(err) != "invalid_grant" {
			t.Fatalf("concurrent exchange: %v", err)
		}
	}
	if successes != 1 || f.issuer.accessCalls != 1 {
		t.Fatalf("successful exchanges = %d, token issues = %d", successes, f.issuer.accessCalls)
	}
}

func approvalOAuthErrorCode(err error) string {
	if oauthErr, ok := errors.AsType[*oauthusecases.OAuthError](err); ok {
		return oauthErr.Code
	}
	return ""
}
