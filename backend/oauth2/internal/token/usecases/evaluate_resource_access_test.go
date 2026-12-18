package usecases

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	approvalmemory "github.com/ambi/idmagic/backend/oauth2/internal/approval/db_memory"
	approvaldomain "github.com/ambi/idmagic/backend/oauth2/internal/approval/domain"
	"github.com/ambi/idmagic/backend/oauth2/internal/db_memory"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

const (
	evalTenant   = "tenant-1"
	evalResource = "https://mcp.example/"
	evalClient   = "rs-client"
)

type evalTokens struct {
	result *oauthports.IntrospectionResult
	err    error
}

func (e evalTokens) IntrospectAccessToken(context.Context, string) (*oauthports.IntrospectionResult, error) {
	return e.result, e.err
}

type evalRelations struct {
	decision accessports.RelationDecision
	err      error
	got      []accessports.RelationCheck
}

func (r *evalRelations) CheckRelation(_ context.Context, check accessports.RelationCheck) (accessports.RelationDecision, error) {
	r.got = append(r.got, check)
	return r.decision, r.err
}

func evalServer(t *testing.T, accessRules ...oauthdomain.ResourceAccessRule) oauthports.McpResourceServerRepository {
	t.Helper()
	repo := db_memory.NewMcpResourceServerRepository()
	if err := repo.Save(context.Background(), &oauthdomain.McpResourceServer{
		TenantID: evalTenant, ID: "rs-1", Resource: evalResource, Name: "rs", Scopes: []string{"docs:read"},
		ClientID: evalClient, AccessRules: accessRules, State: oauthdomain.McpResourceServerActive,
	}); err != nil {
		t.Fatal(err)
	}
	return repo
}

// evalExchangeServer は、上流の宛先を持つセルフホスト型の登録である (REQ-OAUTH2-117)。
func evalExchangeServer(t *testing.T, downstream string, accessRules ...oauthdomain.ResourceAccessRule) oauthports.McpResourceServerRepository {
	t.Helper()
	repo := db_memory.NewMcpResourceServerRepository()
	if err := repo.Save(context.Background(), &oauthdomain.McpResourceServer{
		TenantID: evalTenant, ID: "rs-1", Resource: evalResource, Name: "rs", Scopes: []string{"docs:read"},
		ClientID: evalClient, AccessRules: accessRules, State: oauthdomain.McpResourceServerActive,
		Downstream: &oauthdomain.McpDownstream{Resource: downstream, Scopes: []string{"files.read"}},
	}); err != nil {
		t.Fatal(err)
	}
	return repo
}

func evalRequest() ResourceAccessRequest {
	return ResourceAccessRequest{
		TenantID: evalTenant, ClientID: evalClient, Token: "token",
		ResourceType: spec.ResourceTypeMcpOperation, ResourceID: "d1", Relation: spec.RelationMcpInvoke,
	}
}

func evalAgentToken() *oauthports.IntrospectionResult {
	return &oauthports.IntrospectionResult{
		Active: true, JTI: "jti", Sub: "agent-client", ClientID: "agent-client", Scope: "docs:read",
		Aud: []string{evalResource}, PrincipalType: oauthdomain.PrincipalTypeAgent, AgentID: "A1",
	}
}

var evalRule = toolEvaluationRule("d1")

func toolEvaluationRule(name string) oauthdomain.ResourceAccessRule {
	return oauthdomain.ResourceAccessRule{
		ResourceType: spec.ResourceTypeMcpOperation, Relation: spec.RelationMcpInvoke, Scopes: []string{"docs:read"},
		Tool: &oauthdomain.ResourceAccessTool{ID: "operation-" + name, Name: name, DisplayName: name},
	}
}

//spec:covers REQ-OAUTH2-062: 不許可の理由と、関係の判定へ進まないこと
func TestEvaluateResourceAccessDenials(t *testing.T) {
	withToken := func(mutate func(*oauthports.IntrospectionResult)) *oauthports.IntrospectionResult {
		token := evalAgentToken()
		mutate(token)
		return token
	}
	cases := []struct {
		name   string
		rule   oauthdomain.ResourceAccessRule
		token  *oauthports.IntrospectionResult
		mutate func(*ResourceAccessRequest)
		reason string
	}{
		{name: "無効なトークン", rule: evalRule, token: &oauthports.IntrospectionResult{Active: false}, reason: oauthdomain.ReasonTokenRejected},
		{name: "別の資源宛て", rule: evalRule, token: withToken(func(r *oauthports.IntrospectionResult) { r.Aud = []string{"https://other.example/"} }), reason: oauthdomain.ReasonTokenRejected},
		{name: "未登録の関係", rule: evalRule, token: evalAgentToken(), mutate: func(r *ResourceAccessRequest) { r.Relation = "owner" }, reason: oauthdomain.ReasonOperationNotRegistered},
		{name: "未登録の型", rule: evalRule, token: evalAgentToken(), mutate: func(r *ResourceAccessRequest) { r.ResourceType = "folder" }, reason: oauthdomain.ReasonOperationNotRegistered},
		{name: "Agent へ解決できない act", rule: evalRule, token: withToken(func(r *oauthports.IntrospectionResult) {
			r.PrincipalType, r.AgentID, r.Sub = "", "", "alice"
			r.Act = map[string]any{"sub": "some-client"}
		}), reason: oauthdomain.ReasonPrincipalUnresolved},
		{name: "mTLS の拇印がない", rule: evalRule, token: withToken(func(r *oauthports.IntrospectionResult) {
			r.SenderConstraint = &oauthdomain.SenderConstraint{Type: spec.SenderConstraintMTLS, X5TS256: "thumb"}
		}), reason: oauthdomain.ReasonSenderProofInvalid},
		{name: "mTLS の拇印が違う", rule: evalRule, token: withToken(func(r *oauthports.IntrospectionResult) {
			r.SenderConstraint = &oauthdomain.SenderConstraint{Type: spec.SenderConstraintMTLS, X5TS256: "thumb"}
		}), mutate: func(r *ResourceAccessRequest) { r.CertificateThumbprint = "other" }, reason: oauthdomain.ReasonSenderProofInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			relations := &evalRelations{decision: accessports.RelationDecision{Permitted: true}}
			in := evalRequest()
			if tc.mutate != nil {
				tc.mutate(&in)
			}
			decision, err := EvaluateResourceAccess(context.Background(), ResourceAccessDeps{
				Servers: evalServer(t, tc.rule), Tokens: evalTokens{result: tc.token}, Relations: relations,
			}, in, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if decision.Permitted || !slices.Equal(decision.Reasons, []string{tc.reason}) {
				t.Fatalf("decision=%+v, want reason %s", decision, tc.reason)
			}
			if decision.Scope != "" || decision.AuthorizationDetails != nil {
				t.Fatalf("不許可でクレームを返した: %+v", decision)
			}
			if len(relations.got) != 0 {
				t.Fatalf("関係の判定へ進んだ: %+v", relations.got)
			}
		})
	}
}

//spec:covers REQ-OAUTH2-062: 主体と行為者をトークンから導き、規則のスコープを求めること
func TestEvaluateResourceAccessDerivesPrincipalsFromToken(t *testing.T) {
	token := evalAgentToken()
	token.PrincipalType, token.AgentID, token.Sub = "", "A1", "alice"
	token.AgentChain = []string{"A1", "A2"}
	token.Act = map[string]any{"sub": "agent-client"}
	token.AuthorizationDetails = []spec.AuthorizationDetail{{Type: "t"}}
	relations := &evalRelations{decision: accessports.RelationDecision{Permitted: true}}
	var events []spec.DomainEvent

	decision, err := EvaluateResourceAccess(context.Background(), ResourceAccessDeps{
		Servers: evalServer(t, evalRule), Tokens: evalTokens{result: token}, Relations: relations,
		Emit: func(event spec.DomainEvent) { events = append(events, event) },
	}, evalRequest(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !decision.Permitted || decision.DelegationMode != oauthdomain.DelegationModeOnBehalfOf || len(decision.AuthorizationDetails) != 1 {
		t.Fatalf("decision=%+v", decision)
	}
	got := relations.got[0]
	want := []accessports.PrincipalRef{{Type: "agent", ID: "A1"}, {Type: "agent", ID: "A2"}}
	if got.Subject != (accessports.PrincipalRef{Type: "user", ID: "alice"}) || !slices.Equal(got.Actors, want) {
		t.Fatalf("subject=%+v actors=%+v", got.Subject, got.Actors)
	}
	if got.TenantID != evalTenant || !slices.Equal(got.RequiredScopes, []string{"docs:read"}) || !slices.Equal(got.GrantedScopes, []string{"docs:read"}) {
		t.Fatalf("check=%+v", got)
	}
	event, ok := events[0].(*oauthdomain.ResourceAccessEvaluated)
	if !ok || !event.Permitted || event.ResourceServerID != "rs-1" || event.TokenID != "jti" {
		t.Fatalf("event=%+v", events)
	}
}

//spec:covers REQ-OAUTH2-062, REQ-AUTHORIZATION-005: 評価不能を許可へ倒さないこと
func TestEvaluateResourceAccessFailsClosed(t *testing.T) {
	boom := errors.New("down")
	server := evalServer(t, evalRule)
	cases := map[string]ResourceAccessDeps{
		"トークンの検証の失敗": {Servers: server, Tokens: evalTokens{err: boom}, Relations: &evalRelations{}},
		"関係のストアの失敗":  {Servers: server, Tokens: evalTokens{result: evalAgentToken()}, Relations: &evalRelations{err: boom}},
		"未配線":        {Servers: server, Tokens: evalTokens{result: evalAgentToken()}},
	}
	for name, deps := range cases {
		t.Run(name, func(t *testing.T) {
			decision, err := EvaluateResourceAccess(context.Background(), deps, evalRequest(), time.Now())
			if err == nil || decision.Permitted {
				t.Fatalf("decision=%+v err=%v", decision, err)
			}
		})
	}
}

//spec:covers REQ-OAUTH2-063: htu の範囲を文字列の前方一致で判定しないこと
func TestHTUWithinResource(t *testing.T) {
	cases := []struct {
		htu, resource string
		want          bool
	}{
		{"https://mcp.example/tools/a", "https://mcp.example/", true},
		{"https://mcp.example/mcp/a", "https://mcp.example/mcp", true},
		{"https://mcp.example/mcp", "https://mcp.example/mcp", true},
		{"https://mcp.example/mcpx", "https://mcp.example/mcp", false},
		{"https://mcp.example.evil/a", "https://mcp.example", false},
		{"http://mcp.example/a", "https://mcp.example/", false},
		{"://bad", "https://mcp.example/", false},
	}
	for _, tc := range cases {
		if got := htuWithinResource(tc.htu, tc.resource); got != tc.want {
			t.Errorf("htuWithinResource(%q, %q)=%v", tc.htu, tc.resource, got)
		}
	}
}

// approvedRule は承認を求める操作の規則である。承認の要否は Gateway の規則の結果が決める。
func approvedRule() oauthdomain.ResourceAccessRule {
	return evalRule
}

func approvedDetail() spec.AuthorizationDetail {
	return spec.AuthorizationDetail{
		Type: oauthdomain.ApprovedOperationDetailType, Locations: []string{evalResource}, Actions: []string{spec.RelationMcpInvoke}, Identifier: "d1",
		Fields: map[string]any{"amount": float64(100)},
	}
}

func approvedToken() *oauthports.IntrospectionResult {
	token := evalAgentToken()
	token.ApprovalRequestID = "approval-1"
	token.AuthorizationDetails = []spec.AuthorizationDetail{approvedDetail()}
	return token
}

func approvedStore(t *testing.T, now time.Time) *approvalmemory.ApprovalRequestStore {
	t.Helper()
	store := approvalmemory.NewApprovalRequestStore()
	if err := store.Save(evalTenantContext(), &approvaldomain.ApprovalRequest{
		ID: "approval-1", ClientID: "agent-client", UserID: "agent-client", AuthReqIDHash: "hash",
		State: spec.ApprovalConsumed, AuthorizationDetails: []spec.AuthorizationDetail{approvedDetail()},
		RequestedAt: now.Add(-time.Minute), ExpiresAt: now.Add(time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	return store
}

func evalTenantContext() context.Context {
	return tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{ID: evalTenant}, "", "")
}

func approvedRequest(key, parameters string) ResourceAccessRequest {
	in := evalRequest()
	in.OperationKey, in.OperationParameters = key, parameters
	in.GatewayRule = gatewayRule(rules.RequireApproval)
	return in
}

// 拒否は承認を消費しない。消費してしまうと、拒否された後の正しい操作を実行できなくなる。
//
//spec:covers REQ-OAUTH2-065: 不許可の要求が使用権を記録しないこと
func TestApprovedOperationDenialsDoNotClaim(t *testing.T) {
	now := time.Now().UTC()
	allow := accessports.RelationDecision{Permitted: true}
	cases := []struct {
		name     string
		token    *oauthports.IntrospectionResult
		relation accessports.RelationDecision
		in       ResourceAccessRequest
		reason   string
	}{
		{name: "引数の不一致", token: approvedToken(), relation: allow, in: approvedRequest("k", `{"amount":1}`), reason: oauthdomain.ReasonApprovedOperationMismatch},
		{name: "比較できない引数", token: approvedToken(), relation: allow, in: approvedRequest("k", `[]`), reason: oauthdomain.ReasonApprovedOperationMismatch},
		{name: "関係の不許可", token: approvedToken(), relation: accessports.RelationDecision{Reasons: []string{"denied"}}, in: approvedRequest("k", `{"amount":100}`), reason: "denied"},
		{name: "承認の識別子がない", token: func() *oauthports.IntrospectionResult {
			token := approvedToken()
			token.ApprovalRequestID = ""
			return token
		}(), relation: allow, in: approvedRequest("k", `{"amount":100}`), reason: oauthdomain.ReasonApprovalRequired},
		{name: "別のクライアントのトークン", token: func() *oauthports.IntrospectionResult {
			token := approvedToken()
			token.ClientID = "other"
			return token
		}(), relation: allow, in: approvedRequest("k", `{"amount":100}`), reason: oauthdomain.ReasonApprovalExpired},
		{name: "別の主体のトークン", token: func() *oauthports.IntrospectionResult {
			token := approvedToken()
			token.Sub = "other"
			return token
		}(), relation: allow, in: approvedRequest("k", `{"amount":100}`), reason: oauthdomain.ReasonApprovalExpired},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := evalTenantContext()
			store := approvedStore(t, now)
			decision, err := EvaluateResourceAccess(ctx, ResourceAccessDeps{
				Servers: evalServer(t, approvedRule()), Tokens: evalTokens{result: tc.token},
				Relations: &evalRelations{decision: tc.relation}, Approvals: store,
			}, tc.in, now)
			if err != nil {
				t.Fatal(err)
			}
			if decision.Permitted || !slices.Equal(decision.Reasons, []string{tc.reason}) {
				t.Fatalf("decision=%+v, want %s", decision, tc.reason)
			}
			rec, err := store.FindByID(ctx, "approval-1")
			if err != nil || rec.Use != nil {
				t.Fatalf("使用権を記録した: %+v %v", rec, err)
			}
		})
	}
}

// 別の鍵で並行しても許可は一つだけで、勝者の鍵の再送は許可のままである。
//
//spec:covers REQ-OAUTH2-065: 並行する別の鍵の要求で一方だけを許可すること
func TestApprovedOperationConcurrentKeysHaveOneWinner(t *testing.T) {
	now := time.Now().UTC()
	ctx := evalTenantContext()
	store := approvedStore(t, now)
	deps := ResourceAccessDeps{
		Servers: evalServer(t, approvedRule()), Tokens: evalTokens{result: approvedToken()},
		Relations: &evalRelations{decision: accessports.RelationDecision{Permitted: true}}, Approvals: store,
	}
	// evalRelations は呼び出しを記録するので、並行の主題は比較交換に絞って一つのストアへ向ける。
	var wg sync.WaitGroup
	var mu sync.Mutex
	winners := []string{}
	for _, key := range []string{"k1", "k2", "k3", "k4", "k5", "k6", "k7", "k8"} {
		wg.Go(func() {
			local := deps
			local.Relations = &evalRelations{decision: accessports.RelationDecision{Permitted: true}}
			decision, err := EvaluateResourceAccess(ctx, local, approvedRequest(key, `{"amount":100}`), now)
			if err != nil {
				t.Error(err)
				return
			}
			if decision.Permitted {
				mu.Lock()
				winners = append(winners, key)
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if len(winners) != 1 {
		t.Fatalf("winners=%v, want exactly one", winners)
	}
	replay, err := EvaluateResourceAccess(ctx, deps, approvedRequest(winners[0], `{"amount":100}`), now)
	if err != nil || !replay.Permitted || replay.ApprovedOperation == nil || !replay.ApprovedOperation.Replayed {
		t.Fatalf("replay=%+v err=%v", replay, err)
	}
}

//spec:covers REQ-OAUTH2-065: 監査が引数と鍵の平文を持たず、相関を持つこと
func TestApprovedOperationEventCarriesNoSecretValues(t *testing.T) {
	now := time.Now().UTC()
	var events []spec.DomainEvent
	in := approvedRequest("secret-operation-key", `{"amount":100}`)
	decision, err := EvaluateResourceAccess(evalTenantContext(), ResourceAccessDeps{
		Servers: evalServer(t, approvedRule()), Tokens: evalTokens{result: approvedToken()},
		Relations: &evalRelations{decision: accessports.RelationDecision{Permitted: true}}, Approvals: approvedStore(t, now),
		Emit: func(event spec.DomainEvent) { events = append(events, event) },
	}, in, now)
	if err != nil || !decision.Permitted || len(events) != 1 {
		t.Fatalf("decision=%+v err=%v events=%v", decision, err, events)
	}
	raw, err := json.Marshal(events[0])
	if err != nil {
		t.Fatal(err)
	}
	encoded := string(raw)
	if strings.Contains(encoded, "secret-operation-key") || strings.Contains(encoded, `"amount"`) {
		t.Fatalf("event leaks arguments: %s", encoded)
	}
	if !strings.Contains(encoded, `"approvalRequestId":"approval-1"`) || !strings.Contains(encoded, decision.ApprovedOperation.OperationDigest) {
		t.Fatalf("event lacks correlation: %s", encoded)
	}
}

type failingClaimStore struct {
	*approvalmemory.ApprovalRequestStore
	err error
}

func (s failingClaimStore) ClaimUse(context.Context, string, approvaldomain.ApprovalUse, time.Time) (*approvaldomain.ApprovalRequest, bool, error) {
	return nil, false, s.err
}

//spec:covers REQ-OAUTH2-065: 使用権の記録の失敗と鍵の欠落と未配線を許可へ倒さないこと
func TestApprovedOperationFailsClosed(t *testing.T) {
	now := time.Now().UTC()
	ctx := evalTenantContext()
	base := ResourceAccessDeps{
		Servers: evalServer(t, approvedRule()), Tokens: evalTokens{result: approvedToken()},
		Relations: &evalRelations{decision: accessports.RelationDecision{Permitted: true}},
	}
	unwired := base
	if decision, err := EvaluateResourceAccess(ctx, unwired, approvedRequest("k", `{"amount":100}`), now); !errors.Is(err, ErrResourceAccessNotConfigured) || decision.Permitted {
		t.Fatalf("未配線 decision=%+v err=%v", decision, err)
	}
	boom := errors.New("down")
	failing := base
	failing.Approvals = failingClaimStore{ApprovalRequestStore: approvedStore(t, now), err: boom}
	if decision, err := EvaluateResourceAccess(ctx, failing, approvedRequest("k", `{"amount":100}`), now); !errors.Is(err, boom) || decision.Permitted {
		t.Fatalf("記録の失敗 decision=%+v err=%v", decision, err)
	}
	if decision, err := EvaluateResourceAccess(ctx, failing, approvedRequest("", `{"amount":100}`), now); !errors.Is(err, ErrOperationKeyRequired) || decision.Permitted {
		t.Fatalf("鍵の欠落 decision=%+v err=%v", decision, err)
	}
}

//spec:covers REQ-OAUTH2-062: 利用者の主体と代行の Agent、Agent の主体の記録の形
func TestEvaluationAuditNamesThePrincipals(t *testing.T) {
	agent := func(id string) accessports.PrincipalRef {
		return accessports.PrincipalRef{Type: oauthdomain.PrincipalTypeAgent, ID: id}
	}
	token := &oauthports.IntrospectionResult{JTI: "j"}
	delegated := newEvaluationAudit(token, accessports.PrincipalRef{Type: "user", ID: "alice"}, []accessports.PrincipalRef{agent("A1"), agent("A2")})
	if delegated.userID != "alice" || delegated.agentID != "A1" || len(delegated.actorChain) != 2 {
		t.Fatalf("delegated = %+v", delegated)
	}
	autonomous := newEvaluationAudit(token, agent("A1"), nil)
	if autonomous.userID != "" || autonomous.agentID != "A1" || autonomous.actorChain != nil {
		t.Fatalf("autonomous = %+v", autonomous)
	}
}

//spec:covers REQ-OAUTH2-115: 外部ワークロードは発行ポリシーを主体にし、利用者や Agent として記録しない
func TestEvaluationAuditNamesTheExternalWorkloadAndPolicy(t *testing.T) {
	token := &oauthports.IntrospectionResult{
		JTI: "j", Sub: "wag:opaque", PrincipalType: oauthdomain.PrincipalTypeExternalWorkload,
		WAG: &oauthdomain.WAGIssuance{ProviderID: "p1", PolicyID: "pol1", ProviderRevision: 3},
	}
	subject, actors, resolved, err := principalsFromToken(context.Background(), ResourceAccessDeps{}, "t1", token)
	if err != nil || !resolved || subject.Type != oauthdomain.PrincipalTypeWAGPolicy || subject.ID != "p1/pol1" || len(actors) != 0 {
		t.Fatalf("subject=%+v actors=%v resolved=%v err=%v", subject, actors, resolved, err)
	}
	audit := newEvaluationAudit(token, subject, actors)
	if audit.userID != "" || audit.agentID != "" || audit.externalSubject != "wag:opaque" || audit.wagProviderID != "p1" || audit.wagPolicyID != "pol1" {
		t.Fatalf("audit = %+v", audit)
	}
	for name, change := range map[string]func(*oauthports.IntrospectionResult){
		"no issuance": func(r *oauthports.IntrospectionResult) { r.WAG = nil },
		"act":         func(r *oauthports.IntrospectionResult) { r.Act = map[string]any{"sub": "someone"} },
	} {
		unresolved := *token
		change(&unresolved)
		if _, _, resolved, err := principalsFromToken(context.Background(), ResourceAccessDeps{}, "t1", &unresolved); resolved || err != nil {
			t.Fatalf("%s: resolved=%v err=%v", name, resolved, err)
		}
	}
}

// gatewayRuleVersion は試験の規則の版である。IdMagic は版を読まず、記録だけする。
var gatewayRuleVersion = strings.Repeat("ab", 32)

func gatewayRule(outcome rules.Outcome, limits ...rules.Limit) *rules.Result {
	return &rules.Result{Version: gatewayRuleVersion, Outcome: outcome, Limits: limits}
}

//spec:covers REQ-OAUTH2-062: Gateway の規則の結果は割当の判定の後に適用し、監査に版と結果を残すこと
func TestEvaluateResourceAccessAppliesTheGatewayRule(t *testing.T) {
	run := func(t *testing.T, relations *evalRelations, token *oauthports.IntrospectionResult, result *rules.Result) (ResourceAccessDecision, *oauthdomain.ResourceAccessEvaluated) {
		t.Helper()
		var event *oauthdomain.ResourceAccessEvaluated
		in := evalRequest()
		in.GatewayRule = result
		decision, err := EvaluateResourceAccess(context.Background(), ResourceAccessDeps{
			Servers: evalServer(t, evalRule), Tokens: evalTokens{result: token}, Relations: relations,
			Emit: func(recorded spec.DomainEvent) { event, _ = recorded.(*oauthdomain.ResourceAccessEvaluated) },
		}, in, time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		return decision, event
	}
	permit := func() *evalRelations {
		return &evalRelations{decision: accessports.RelationDecision{Permitted: true}}
	}
	for _, tc := range []struct {
		outcome   rules.Outcome
		permitted bool
		reason    string
	}{
		{rules.Allow, true, ""},
		{rules.Deny, false, oauthdomain.ReasonConditionDenied},
		{rules.Indeterminate, false, oauthdomain.ReasonConditionIndeterminate},
	} {
		decision, event := run(t, permit(), evalAgentToken(), gatewayRule(tc.outcome))
		if decision.Permitted != tc.permitted || (tc.reason != "" && !slices.Equal(decision.Reasons, []string{tc.reason})) {
			t.Fatalf("%s: %+v", tc.outcome, decision)
		}
		if event.GatewayRuleVersion != gatewayRuleVersion || event.GatewayRuleOutcome != string(tc.outcome) {
			t.Fatalf("%s の監査: %+v", tc.outcome, event)
		}
	}

	// 無効なトークンと割当の不許可では規則の結果を適用せず記録しないので、結果で割当を探らせない。
	if decision, event := run(t, permit(), &oauthports.IntrospectionResult{Active: false}, gatewayRule(rules.Deny)); !slices.Equal(decision.Reasons, []string{oauthdomain.ReasonTokenRejected}) || event.GatewayRuleOutcome != "" {
		t.Fatalf("無効なトークン: %+v %+v", decision, event)
	}
	denied := &evalRelations{decision: accessports.RelationDecision{Reasons: []string{"no_relation"}}}
	for _, outcome := range []rules.Outcome{rules.Allow, rules.RequireApproval} {
		if decision, event := run(t, denied, evalAgentToken(), gatewayRule(outcome)); !slices.Equal(decision.Reasons, []string{"no_relation"}) || event.GatewayRuleVersion != "" || decision.Remediation != nil {
			t.Fatalf("割当の不許可で %s: %+v %+v", outcome, decision, event)
		}
	}
	// 規則の結果のない評価は、規則の監査を持たない。
	if decision, event := run(t, permit(), evalAgentToken(), nil); !decision.Permitted || event.GatewayRuleVersion != "" || event.GatewayRuleOutcome != "" {
		t.Fatalf("規則なし: %+v %+v", decision, event)
	}
}

//spec:covers REQ-OAUTH2-062: 形の不正な gateway_rule を評価の前に拒否すること
func TestEvaluateResourceAccessRejectsMalformedGatewayRule(t *testing.T) {
	tooMany := make([]rules.Limit, 9)
	for i := range tooMany {
		tooMany[i] = rules.Limit{MaxRequests: 1, WindowSeconds: i + 1}
	}
	for name, result := range map[string]*rules.Result{
		"短い版":      {Version: "ab", Outcome: rules.Allow},
		"大文字の版":    {Version: strings.Repeat("AB", 32), Outcome: rules.Allow},
		"未知の結果":    {Version: gatewayRuleVersion, Outcome: "maybe"},
		"空の結果":     {Version: gatewayRuleVersion},
		"9 件の上限":   {Version: gatewayRuleVersion, Outcome: rules.Allow, Limits: tooMany},
		"未知の単位":    {Version: gatewayRuleVersion, Outcome: rules.Allow, Limits: []rules.Limit{{By: []rules.LimitUnit{"resource"}, MaxRequests: 1, WindowSeconds: 1}}},
		"回数 0 の上限": {Version: gatewayRuleVersion, Outcome: rules.Allow, Limits: []rules.Limit{{MaxRequests: 0, WindowSeconds: 1}}},
	} {
		t.Run(name, func(t *testing.T) {
			in := evalRequest()
			in.GatewayRule = result
			_, err := EvaluateResourceAccess(context.Background(), ResourceAccessDeps{
				Servers: evalServer(t, evalRule), Tokens: evalTokens{result: evalAgentToken()},
				Relations: &evalRelations{decision: accessports.RelationDecision{Permitted: true}},
			}, in, time.Now().UTC())
			if !errors.Is(err, ErrInvalidGatewayRule) {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

type failingGrantStore struct {
	oauthports.TokenExchangeGrantStore
}

func (failingGrantStore) Save(context.Context, string, oauthdomain.TokenExchangeGrant) error {
	return errors.New("unavailable")
}

//spec:covers REQ-OAUTH2-079: 登録の交換先だけに一度の許可を発行し、交換先でない宛先、未配線、保存の失敗で許可を返さない
func TestEvaluateIssuesATokenExchangeGrant(t *testing.T) {
	now := time.Now().UTC()
	evaluate := func(store oauthports.TokenExchangeGrantStore, resource string) (ResourceAccessDecision, error) {
		in := evalRequest()
		in.TokenExchangeResource = resource
		return EvaluateResourceAccess(evalTenantContext(), ResourceAccessDeps{
			Servers: evalExchangeServer(t, "https://down.example/mcp", evalRule), Tokens: evalTokens{result: evalAgentToken()},
			Relations: &evalRelations{decision: accessports.RelationDecision{Permitted: true}}, Grants: store,
		}, in, now)
	}
	store := db_memory.NewTokenExchangeGrantStore()
	decision, err := evaluate(store, "https://down.example/mcp")
	if err != nil || !decision.Permitted || decision.TokenExchangeGrant == "" {
		t.Fatalf("decision=%+v err=%v", decision, err)
	}
	claimed, err := store.Claim(evalTenantContext(), oauthdomain.HashTokenExchangeGrant(decision.TokenExchangeGrant), oauthdomain.TokenExchangeGrant{
		ClientID: evalClient, SubjectTokenID: "jti", Resource: "https://down.example/mcp",
	}, now.Add(oauthdomain.TokenExchangeGrantTTL-time.Second))
	if err != nil || !claimed {
		t.Fatalf("claimed=%v err=%v", claimed, err)
	}

	if decision, err := evaluate(store, ""); err != nil || !decision.Permitted || decision.TokenExchangeGrant != "" {
		t.Fatalf("without a destination: decision=%+v err=%v", decision, err)
	}
	decision, err = evaluate(store, "https://other.example/mcp")
	if err != nil || decision.Permitted || decision.TokenExchangeGrant != "" || decision.Reasons[0] != oauthdomain.ReasonTokenExchangeNotPermitted {
		t.Fatalf("undeclared: decision=%+v err=%v", decision, err)
	}
	if _, err := evaluate(nil, "https://down.example/mcp"); !errors.Is(err, ErrResourceAccessNotConfigured) {
		t.Fatalf("no store: err=%v", err)
	}
	if decision, err := evaluate(failingGrantStore{}, "https://down.example/mcp"); err == nil || decision.Permitted {
		t.Fatalf("failed save: decision=%+v err=%v", decision, err)
	}
}

//spec:covers REQ-OAUTH2-079: 承認の操作は交換を求めると不許可になり、使用権を記録しない
func TestApprovedOperationGetsNoTokenExchangeGrant(t *testing.T) {
	now := time.Now().UTC()
	ctx := evalTenantContext()
	store := approvedStore(t, now)
	in := approvedRequest("k", `{"amount":100}`)
	in.TokenExchangeResource = "https://down.example/mcp"
	decision, err := EvaluateResourceAccess(ctx, ResourceAccessDeps{
		Servers: evalExchangeServer(t, "https://down.example/mcp", approvedRule()), Tokens: evalTokens{result: approvedToken()},
		Relations: &evalRelations{decision: accessports.RelationDecision{Permitted: true}}, Approvals: store,
		Grants: db_memory.NewTokenExchangeGrantStore(),
	}, in, now)
	if err != nil || decision.Permitted || decision.Reasons[0] != oauthdomain.ReasonTokenExchangeNotPermitted {
		t.Fatalf("decision=%+v err=%v", decision, err)
	}
	record, err := store.FindByID(ctx, approvedToken().ApprovalRequestID)
	if err != nil || record.Use != nil {
		t.Fatalf("use=%+v err=%v", record.Use, err)
	}
}

//spec:covers REQ-OAUTH2-079: Agent の主体の act がゲートウェイだけなら主体を導き、登録のないクライアントでは導かない
func TestEvaluateResolvesAnAgentBehindAGateway(t *testing.T) {
	token := evalAgentToken()
	token.Act = map[string]any{"sub": evalClient}
	relations := &evalRelations{decision: accessports.RelationDecision{Permitted: true}}
	evaluate := func() ResourceAccessDecision {
		decision, err := EvaluateResourceAccess(evalTenantContext(), ResourceAccessDeps{
			Servers: evalServer(t, evalRule), Tokens: evalTokens{result: token}, Relations: relations,
		}, evalRequest(), time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		return decision
	}
	if decision := evaluate(); !decision.Permitted {
		t.Fatalf("gateway: %+v", decision)
	}
	token.Act = map[string]any{"sub": "unregistered"}
	if decision := evaluate(); decision.Permitted || decision.Reasons[0] != oauthdomain.ReasonPrincipalUnresolved {
		t.Fatalf("unregistered: %+v", decision)
	}
	token.Act = map[string]any{"sub": evalClient, "act": map[string]any{"sub": "other"}}
	if decision := evaluate(); decision.Permitted {
		t.Fatalf("nested: %+v", decision)
	}
}

// 承認がないか使えないことだけで拒否したとき、Agent が次に要求する明細を、要求と登録の写しとして返す。
// 期待値は draft-ietf-oauth-rar-metadata-remediation-00 の RAR の明細の形から独立に書く。
//
//spec:covers REQ-OAUTH2-065: 承認の不足、期限切れ、引数の不一致にだけ明細を返し、使用済みとほかの不許可には返さないこと
func TestEvaluateResourceAccess_REQ_OAUTH2_065_Remediation(t *testing.T) {
	now := time.Now().UTC()
	allow := accessports.RelationDecision{Permitted: true}
	plainToken := evalAgentToken
	paymentFor := func(fields map[string]any) spec.AuthorizationDetail {
		return spec.AuthorizationDetail{
			Type: oauthdomain.ApprovedOperationDetailType, Locations: []string{"https://mcp.example/"}, Actions: []string{spec.RelationMcpInvoke}, Identifier: "d1", Fields: fields,
		}
	}
	expiredStore := func(t *testing.T) *approvalmemory.ApprovalRequestStore {
		t.Helper()
		store := approvalmemory.NewApprovalRequestStore()
		if err := store.Save(evalTenantContext(), &approvaldomain.ApprovalRequest{
			ID: "approval-1", ClientID: "agent-client", UserID: "agent-client", AuthReqIDHash: "hash",
			State: spec.ApprovalConsumed, AuthorizationDetails: []spec.AuthorizationDetail{approvedDetail()},
			RequestedAt: now.Add(-time.Hour), ExpiresAt: now.Add(-time.Minute),
		}); err != nil {
			t.Fatal(err)
		}
		return store
	}

	cases := []struct {
		name     string
		rule     oauthdomain.ResourceAccessRule
		token    *oauthports.IntrospectionResult
		relation accessports.RelationDecision
		store    func(*testing.T) *approvalmemory.ApprovalRequestStore
		in       ResourceAccessRequest
		reason   string
		want     []spec.AuthorizationDetail
	}{
		{
			name: "明細のない通常のトークン", rule: approvedRule(), token: plainToken(), relation: allow,
			in: approvedRequest("k", `{"amount":100}`), reason: oauthdomain.ReasonApprovalRequired,
			want: []spec.AuthorizationDetail{paymentFor(map[string]any{"amount": float64(100)})},
		},
		{
			name: "引数のない操作", rule: approvedRule(), token: plainToken(), relation: allow,
			in: approvedRequest("k", ""), reason: oauthdomain.ReasonApprovalRequired,
			want: []spec.AuthorizationDetail{paymentFor(nil)},
		},
		{
			name: "承認と異なる引数", rule: approvedRule(), token: approvedToken(), relation: allow,
			in: approvedRequest("k", `{"amount":1}`), reason: oauthdomain.ReasonApprovedOperationMismatch,
			want: []spec.AuthorizationDetail{paymentFor(map[string]any{"amount": float64(1)})},
		},
		{
			name: "期限切れの承認", rule: approvedRule(), token: approvedToken(), relation: allow, store: expiredStore,
			in: approvedRequest("k", `{"amount":100}`), reason: oauthdomain.ReasonApprovalExpired,
			want: []spec.AuthorizationDetail{paymentFor(map[string]any{"amount": float64(100)})},
		},
		{
			name: "関係の不許可", rule: approvedRule(), token: plainToken(),
			relation: accessports.RelationDecision{Reasons: []string{"no_relation"}},
			in:       approvedRequest("k", `{"amount":100}`), reason: "no_relation",
		},
		{
			name: "オブジェクトでない引数", rule: approvedRule(), token: approvedToken(), relation: allow,
			in: approvedRequest("k", `[]`), reason: oauthdomain.ReasonApprovedOperationMismatch,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := approvedStore(t, now)
			if tc.store != nil {
				store = tc.store(t)
			}
			decision, err := EvaluateResourceAccess(evalTenantContext(), ResourceAccessDeps{
				Servers: evalServer(t, tc.rule), Tokens: evalTokens{result: tc.token},
				Relations: &evalRelations{decision: tc.relation}, Approvals: store,
			}, tc.in, now)
			if err != nil {
				t.Fatal(err)
			}
			if decision.Permitted || !slices.Equal(decision.Reasons, []string{tc.reason}) {
				t.Fatalf("decision=%+v, want %s", decision, tc.reason)
			}
			got, _ := json.Marshal(decision.Remediation)
			want, _ := json.Marshal(tc.want)
			if !bytes.Equal(got, want) {
				t.Fatalf("remediation=%s, want %s", got, want)
			}
		})
	}

	t.Run("使用済みの承認", func(t *testing.T) {
		store := approvedStore(t, now)
		deps := ResourceAccessDeps{
			Servers: evalServer(t, approvedRule()), Tokens: evalTokens{result: approvedToken()},
			Relations: &evalRelations{decision: allow}, Approvals: store,
		}
		if first, err := EvaluateResourceAccess(evalTenantContext(), deps, approvedRequest("first", `{"amount":100}`), now); err != nil || !first.Permitted {
			t.Fatalf("first=%+v %v", first, err)
		}
		decision, err := EvaluateResourceAccess(evalTenantContext(), deps, approvedRequest("second", `{"amount":100}`), now)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(decision.Reasons, []string{oauthdomain.ReasonApprovalAlreadyUsed}) || decision.Remediation != nil {
			t.Fatalf("decision=%+v", decision)
		}
	})
}
