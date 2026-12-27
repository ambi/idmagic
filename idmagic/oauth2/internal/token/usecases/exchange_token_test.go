package usecases

import (
	"context"
	"errors"
	"testing"
	"time"

	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"

	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/kernel"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
)

type denyAuthorizer struct {
	last spec.AuthZRequest
}

func (d *denyAuthorizer) Authorize(_ context.Context, req spec.AuthZRequest) (spec.AuthZResponse, error) {
	d.last = req
	return spec.AuthZResponse{Permit: false, Reasons: []string{"test_policy_denied"}}, nil
}

// recordingIssuer は SignAccessToken の入力を記録するスタブ。
type recordingIssuer struct {
	lastInput oauthports.AccessTokenInput
	calls     int
}

func (r *recordingIssuer) SignAccessToken(_ context.Context, in oauthports.AccessTokenInput) (string, string, error) {
	r.calls++
	r.lastInput = in
	return "exchanged-access-token", "jti-exch", nil
}

func (r *recordingIssuer) SignIDToken(context.Context, oauthports.IDTokenInput) (string, error) {
	return "", nil
}
func (r *recordingIssuer) AccessTokenTTLSeconds() int { return 600 }
func (r *recordingIssuer) IDTokenTTLSeconds() int     { return 3600 }

// tokenIntrospector は token 文字列ごとに異なる結果を返すスタブ。
type tokenIntrospector struct {
	results map[string]*oauthports.IntrospectionResult
}

func (s tokenIntrospector) IntrospectAccessToken(_ context.Context, token string) (*oauthports.IntrospectionResult, error) {
	if r, ok := s.results[token]; ok {
		return r, nil
	}
	return &oauthports.IntrospectionResult{Active: false}, nil
}

func newExchangeTokenDeps(t *testing.T, issuer *recordingIssuer, results map[string]*oauthports.IntrospectionResult) ExchangeTokenDeps {
	t.Helper()
	clientRepo := pgstore.NewClientRepository(t)
	clientRepo.Seed(&oauthdomain.OAuth2Client{
		ClientID:   "client",
		ClientType: spec.ClientConfidential,
		GrantTypes: []spec.GrantType{spec.GrantTokenExchange},
		Scope:      "read write",
		CreatedAt:  time.Now().UTC(),
	})
	servers := newFakeMcpResourceServerRepo(&oauthdomain.McpResourceServer{
		TenantID:     kernel.DefaultTenantID,
		ID:           "rs-api-example",
		Resource:     "https://api.example",
		Name:         "API Example",
		DPoPRequired: new(false),
		Scopes:       []string{"read", "write"},
		State:        oauthdomain.McpResourceServerActive,
	})
	return ExchangeTokenDeps{
		ClientRepo:            clientRepo,
		Introspector:          tokenIntrospector{results: results},
		TokenIssuer:           issuer,
		McpResourceServerRepo: servers,
		Narrower:              narrowerFor(servers),
	}
}

func TestExchangeTokenBuildsActAndAudience(t *testing.T) {
	issuer := &recordingIssuer{}
	deps := newExchangeTokenDeps(t, issuer, map[string]*oauthports.IntrospectionResult{
		"subj": {Active: true, Sub: pgstore.ID("user-1"), Scope: "read write"},
	})
	res, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
		ClientID: "client", SubjectToken: "subj", Resource: []string{"https://api.example"},
	}, time.Now().UTC())
	if err != nil {
		t.Fatalf("ExchangeToken: %v", err)
	}
	if res.IssuedTokenType != tokenTypeAccessTokenURN {
		t.Fatalf("issued_token_type=%q", res.IssuedTokenType)
	}
	if got := issuer.lastInput.Audiences; len(got) != 1 || got[0] != "https://api.example" {
		t.Fatalf("aud=%v, want [https://api.example]", got)
	}
	if issuer.lastInput.Sub != pgstore.ID("user-1") {
		t.Fatalf("sub=%q, want user-1 (delegation keeps subject sub)", issuer.lastInput.Sub)
	}
	act := issuer.lastInput.Act
	if act == nil || act["sub"] != "client" {
		t.Fatalf("act=%v, want act.sub=client (authenticated client is current actor)", act)
	}
	if _, nested := act["act"]; nested {
		t.Fatalf("act は入れ子であってはなりません (subject に act 無し): %v", act)
	}
}

func TestExchangeTokenRejectsAccountScopeFromClientSubject(t *testing.T) {
	issuer := &recordingIssuer{}
	deps := newExchangeTokenDeps(t, issuer, map[string]*oauthports.IntrospectionResult{
		"subj": {Active: true, Sub: "service-client", ClientID: "service-client", Scope: "account:read"},
	})
	deps.McpResourceServerRepo = newFakeMcpResourceServerRepo(&oauthdomain.McpResourceServer{
		TenantID: kernel.DefaultTenantID,
		ID:       "realm-api", Resource: "https://api.example", Name: "Realm API", Scopes: []string{"account:read"}, State: oauthdomain.McpResourceServerActive,
	})
	_, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{ClientID: "client", SubjectToken: "subj", Resource: []string{"https://api.example"}}, time.Now().UTC())
	if err == nil {
		t.Fatal("client subject received account scope")
	}
	if issuer.calls != 0 {
		t.Fatal("token was issued")
	}
}

//spec:covers RFC8693-ACT-NESTING: subject_token がすでに持つ act を、現在の行為者の act の内側へ入れ子にする。
func TestExchangeTokenNestsExistingActChain(t *testing.T) {
	issuer := &recordingIssuer{}
	deps := newExchangeTokenDeps(t, issuer, map[string]*oauthports.IntrospectionResult{
		"subj": {Active: true, Sub: pgstore.ID("user-1"), Scope: "read", Act: map[string]any{"sub": "svc-a"}},
	})
	_, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
		ClientID: "client", SubjectToken: "subj", Resource: []string{"https://api.example"},
	}, time.Now().UTC())
	if err != nil {
		t.Fatalf("ExchangeToken: %v", err)
	}
	act := issuer.lastInput.Act
	if act["sub"] != "client" {
		t.Fatalf("outer act.sub=%v, want client", act["sub"])
	}
	nested, ok := act["act"].(map[string]any)
	if !ok || nested["sub"] != "svc-a" {
		t.Fatalf("nested act=%v, want {sub: svc-a}", act["act"])
	}
}

func TestExchangeTokenRejectsExceedingMaxDepth(t *testing.T) {
	// 既存 act が深さ 3 (MaxDelegationDepth) → 交換すると深さ 4 で拒否。
	deep := map[string]any{"sub": "a3", "act": map[string]any{"sub": "a2", "act": map[string]any{"sub": "a1"}}}
	issuer := &recordingIssuer{}
	deps := newExchangeTokenDeps(t, issuer, map[string]*oauthports.IntrospectionResult{
		"subj": {Active: true, Sub: pgstore.ID("user-1"), Scope: "read", Act: deep},
	})
	_, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
		ClientID: "client", SubjectToken: "subj", Resource: []string{"https://api.example"},
	}, time.Now().UTC())
	if err == nil {
		t.Fatal("max depth 超過が拒否されませんでした")
	}
	if issuer.calls != 0 {
		t.Fatal("拒否されたのにトークンが発行されました")
	}
}

func TestExchangeTokenRejectsInactiveSubject(t *testing.T) {
	issuer := &recordingIssuer{}
	deps := newExchangeTokenDeps(t, issuer, map[string]*oauthports.IntrospectionResult{
		"subj": {Active: false},
	})
	_, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
		ClientID: "client", SubjectToken: "subj", Resource: []string{"https://api.example"},
	}, time.Now().UTC())
	if err == nil {
		t.Fatal("inactive subject_token が拒否されませんでした")
	}
}

func TestExchangeTokenEnforcesMayAct(t *testing.T) {
	issuer := &recordingIssuer{}
	deps := newExchangeTokenDeps(t, issuer, map[string]*oauthports.IntrospectionResult{
		// may_act.sub != currentActor("client") → 拒否。
		"subj": {Active: true, Sub: pgstore.ID("user-1"), Scope: "read", MayAct: map[string]any{"sub": "other"}},
	})
	_, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
		ClientID: "client", SubjectToken: "subj", Resource: []string{"https://api.example"},
	}, time.Now().UTC())
	if err == nil {
		t.Fatal("may_act 違反が拒否されませんでした")
	}

	// may_act.sub == currentActor → 許可。
	issuer2 := &recordingIssuer{}
	deps2 := newExchangeTokenDeps(t, issuer2, map[string]*oauthports.IntrospectionResult{
		"subj": {Active: true, Sub: pgstore.ID("user-1"), Scope: "read", MayAct: map[string]any{"sub": "client"}},
	})
	if _, err := ExchangeToken(testing_tenant.Default(context.Background()), deps2, ExchangeTokenInput{
		ClientID: "client", SubjectToken: "subj", Resource: []string{"https://api.example"},
	}, time.Now().UTC()); err != nil {
		t.Fatalf("may_act 一致時に拒否されました: %v", err)
	}
}

func TestExchangeTokenCannotWidenScope(t *testing.T) {
	issuer := &recordingIssuer{}
	deps := newExchangeTokenDeps(t, issuer, map[string]*oauthports.IntrospectionResult{
		"subj": {Active: true, Sub: pgstore.ID("user-1"), Scope: "read"},
	})
	_, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
		ClientID: "client", SubjectToken: "subj", Scope: "read write",
		Resource: []string{"https://api.example"},
	}, time.Now().UTC())
	if err == nil {
		t.Fatal("スコープ拡大が拒否されませんでした")
	}
}

func TestExchangeTokenDownscopes(t *testing.T) {
	issuer := &recordingIssuer{}
	deps := newExchangeTokenDeps(t, issuer, map[string]*oauthports.IntrospectionResult{
		"subj": {Active: true, Sub: pgstore.ID("user-1"), Scope: "read write"},
	})
	res, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
		ClientID: "client", SubjectToken: "subj", Scope: "read",
		Resource: []string{"https://api.example"},
	}, time.Now().UTC())
	if err != nil {
		t.Fatalf("ExchangeToken: %v", err)
	}
	if res.Scope != "read" {
		t.Fatalf("scope=%q, want read", res.Scope)
	}
}

//spec:covers RFC8707-ALL-PATHS: トークン交換の経路で、未登録の resource を invalid_target で拒否する。
func TestExchangeTokenRejectsUnregisteredResource(t *testing.T) {
	issuer := &recordingIssuer{}
	deps := newExchangeTokenDeps(t, issuer, map[string]*oauthports.IntrospectionResult{
		"subj": {Active: true, Sub: pgstore.ID("user-1"), Scope: "read"},
	})
	_, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
		ClientID: "client", SubjectToken: "subj", Resource: []string{"https://unregistered.example"},
	}, time.Now().UTC())
	assertOAuthError(t, err, "invalid_target")
	if issuer.calls != 0 {
		t.Fatal("拒否されたのにトークンが発行されました")
	}
}

func TestExchangeTokenRejectsDisabledResource(t *testing.T) {
	issuer := &recordingIssuer{}
	deps := newExchangeTokenDeps(t, issuer, map[string]*oauthports.IntrospectionResult{
		"subj": {Active: true, Sub: pgstore.ID("user-1"), Scope: "read"},
	})
	deps.McpResourceServerRepo = newFakeMcpResourceServerRepo(&oauthdomain.McpResourceServer{
		TenantID: kernel.DefaultTenantID, ID: "rs-1",
		Resource: "https://api.example", Name: "API", Scopes: []string{"read"},
		State: oauthdomain.McpResourceServerDisabled,
	})
	_, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
		ClientID: "client", SubjectToken: "subj", Resource: []string{"https://api.example"},
	}, time.Now().UTC())
	assertOAuthError(t, err, "invalid_target")
}

func TestExchangeTokenRejectsScopeExceedingResourceAllowlist(t *testing.T) {
	issuer := &recordingIssuer{}
	deps := newExchangeTokenDeps(t, issuer, map[string]*oauthports.IntrospectionResult{
		"subj": {Active: true, Sub: pgstore.ID("user-1"), Scope: "read write"},
	})
	deps.McpResourceServerRepo = newFakeMcpResourceServerRepo(&oauthdomain.McpResourceServer{
		TenantID: kernel.DefaultTenantID, ID: "rs-1",
		Resource: "https://api.example", Name: "API", Scopes: []string{"read"},
		State: oauthdomain.McpResourceServerActive,
	})
	_, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
		ClientID: "client", SubjectToken: "subj", Scope: "write",
		Resource: []string{"https://api.example"},
	}, time.Now().UTC())
	assertOAuthError(t, err, "invalid_scope")
}

func TestExchangeTokenRequiresSingleResource(t *testing.T) {
	cases := map[string][]string{
		"missing":  nil,
		"multiple": {"https://a.example", "https://b.example"},
	}
	for name, resource := range cases {
		t.Run(name, func(t *testing.T) {
			issuer := &recordingIssuer{}
			deps := newExchangeTokenDeps(t, issuer, map[string]*oauthports.IntrospectionResult{
				"subj": {Active: true, Sub: pgstore.ID("user-1"), Scope: "read"},
			})
			_, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
				ClientID: "client", SubjectToken: "subj", Resource: resource,
			}, time.Now().UTC())
			if err == nil {
				t.Fatalf("resource=%v が拒否されませんでした", resource)
			}
		})
	}
}

func TestExchangeTokenRejectsUnsupportedRequestedTokenType(t *testing.T) {
	issuer := &recordingIssuer{}
	deps := newExchangeTokenDeps(t, issuer, map[string]*oauthports.IntrospectionResult{
		"subj": {Active: true, Sub: pgstore.ID("user-1"), Scope: "read"},
	})
	_, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
		ClientID: "client", SubjectToken: "subj", Resource: []string{"https://api.example"},
		RequestedTokenType: "urn:ietf:params:oauth:token-type:refresh_token",
	}, time.Now().UTC())
	if err == nil {
		t.Fatal("unsupported requested_token_type が拒否されませんでした")
	}
	if issuer.calls != 0 {
		t.Fatal("拒否されたのにトークンが発行されました")
	}
}

func TestExchangeTokenUsesAuthorizerPolicyGate(t *testing.T) {
	issuer := &recordingIssuer{}
	authorizer := &denyAuthorizer{}
	deps := newExchangeTokenDeps(t, issuer, map[string]*oauthports.IntrospectionResult{
		"subj": {Active: true, Sub: pgstore.ID("user-1"), Scope: "read"},
	})
	deps.Authorizer = authorizer
	_, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
		ClientID: "client", SubjectToken: "subj", Resource: []string{"https://api.example"}, Scope: "read",
	}, time.Now().UTC())
	if err == nil {
		t.Fatal("policy denial が拒否されませんでした")
	}
	if issuer.calls != 0 {
		t.Fatal("policy denial 後にトークンが発行されました")
	}
	if authorizer.last.Action != spec.ActionTokenGrantTokenExchange {
		t.Fatalf("action=%q", authorizer.last.Action)
	}
	if authorizer.last.Context.ActorUserID != "client" || authorizer.last.Context.SubjectUserID != pgstore.ID("user-1") ||
		authorizer.last.Context.Audience != "https://api.example" {
		t.Fatalf("policy context=%+v", authorizer.last.Context)
	}
	if got := authorizer.last.Resource.Properties.Scopes; len(got) != 1 || got[0] != "read" {
		t.Fatalf("policy scopes=%v", got)
	}
}

func TestExchangeTokenActorTokenBecomesActor(t *testing.T) {
	issuer := &recordingIssuer{}
	deps := newExchangeTokenDeps(t, issuer, map[string]*oauthports.IntrospectionResult{
		"subj":  {Active: true, Sub: pgstore.ID("user-1"), Scope: "read"},
		"actor": {Active: true, Sub: "svc-actor", Scope: "read"},
	})
	_, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
		ClientID: "client", SubjectToken: "subj", ActorToken: "actor",
		Resource: []string{"https://api.example"},
	}, time.Now().UTC())
	if err != nil {
		t.Fatalf("ExchangeToken: %v", err)
	}
	if issuer.lastInput.Act["sub"] != "svc-actor" {
		t.Fatalf("act.sub=%v, want svc-actor (actor_token.sub)", issuer.lastInput.Act["sub"])
	}
}

// fakeWorkloadVerifier is a stub for ports.WorkloadTokenVerifier.
type fakeWorkloadVerifier struct {
	grant *workloaddomain.WorkloadIdentityGrant
	err   error
}

func (f fakeWorkloadVerifier) VerifyWorkloadToken(context.Context, string, string, string, time.Time) (*workloaddomain.WorkloadIdentityGrant, error) {
	return f.grant, f.err
}

func (f fakeWorkloadVerifier) VerifyClientAssertion(context.Context, string, workloaddomain.WorkloadTrustBundleProfile, string, string, string, time.Time) (*workloaddomain.WorkloadClientAuthentication, error) {
	return nil, errors.New("the token exchange does not authenticate clients with JWT-SVIDs")
}

// TestExchangeTokenWorkloadFederation: subject_token_type=JWT URN の
// workload attestation を、束縛先 Agent の client の資格情報として交換する。
func TestExchangeTokenWorkloadFederation(t *testing.T) {
	issuer := &recordingIssuer{}
	deps := newExchangeTokenDeps(t, issuer, nil)
	deps.ClientRepo.(*pgstore.OAuth2ClientRepository).Seed(&oauthdomain.OAuth2Client{
		ClientID:   "agent-bound-client",
		ClientType: spec.ClientConfidential,
		GrantTypes: []spec.GrantType{spec.GrantClientCredentials},
		Scope:      "read",
		CreatedAt:  time.Now().UTC(),
	})
	deps.WorkloadVerifier = fakeWorkloadVerifier{grant: &workloaddomain.WorkloadIdentityGrant{
		AgentID: pgstore.ID("agent_1"), ClientID: "agent-bound-client",
		TrustBundleID: "bundle_1", BindingID: "binding_1",
	}}

	var events []spec.DomainEvent
	deps.Emit = func(e spec.DomainEvent) { events = append(events, e) }

	res, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
		ClientID: "client", SubjectToken: "external-svid",
		SubjectTokenType: tokenTypeJWTURN, Resource: []string{"https://api.example"},
	}, time.Now().UTC())
	if err != nil {
		t.Fatalf("ExchangeToken: %v", err)
	}
	if res.IssuedTokenType != tokenTypeAccessTokenURN {
		t.Fatalf("issued_token_type=%q", res.IssuedTokenType)
	}
	if issuer.lastInput.Sub != "agent-bound-client" {
		t.Fatalf("sub=%q, want agent-bound-client", issuer.lastInput.Sub)
	}
	if issuer.lastInput.AgentID != pgstore.ID("agent_1") {
		t.Fatalf("AgentID=%q, want agent_1", issuer.lastInput.AgentID)
	}
	found := false
	for _, e := range events {
		if we, ok := e.(*workloaddomain.WorkloadTokenExchanged); ok {
			found = true
			if we.AgentID != pgstore.ID("agent_1") || we.TrustBundleID != "bundle_1" || we.BindingID != "binding_1" {
				t.Fatalf("WorkloadTokenExchanged=%+v", we)
			}
		}
	}
	if !found {
		t.Fatal("expected WorkloadTokenExchanged to be emitted")
	}
}

// TestExchangeTokenWorkloadFederationRequiresVerifier — WorkloadVerifier が
// 未設定なら subject_token_type=JWT URN を fail-closed で拒否する。
func TestExchangeTokenWorkloadFederationRequiresVerifier(t *testing.T) {
	issuer := &recordingIssuer{}
	deps := newExchangeTokenDeps(t, issuer, nil)
	_, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
		ClientID: "client", SubjectToken: "external-svid",
		SubjectTokenType: tokenTypeJWTURN, Resource: []string{"https://api.example"},
	}, time.Now().UTC())
	if err == nil {
		t.Fatal("expected rejection when WorkloadVerifier is not configured")
	}
}

// TestExchangeTokenWorkloadFederationRejectsFailedVerification — 検証失敗は
// invalid_grant で fail-closed に拒否する。
func TestExchangeTokenWorkloadFederationRejectsFailedVerification(t *testing.T) {
	issuer := &recordingIssuer{}
	deps := newExchangeTokenDeps(t, issuer, nil)
	deps.WorkloadVerifier = fakeWorkloadVerifier{err: errWorkloadVerificationFailedForTest}
	_, err := ExchangeToken(testing_tenant.Default(context.Background()), deps, ExchangeTokenInput{
		ClientID: "client", SubjectToken: "external-svid",
		SubjectTokenType: tokenTypeJWTURN, Resource: []string{"https://api.example"},
	}, time.Now().UTC())
	if err == nil {
		t.Fatal("expected rejection on verification failure")
	}
	if issuer.calls != 0 {
		t.Fatal("token must not be issued when verification fails")
	}
}

var errWorkloadVerificationFailedForTest = errors.New("workload attestation rejected: expired")
