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

	accessports "github.com/ambi/idmagic/idmagic/accesscontrol/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	approvaldomain "github.com/ambi/idmagic/idmagic/oauth2/internal/approval/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

const (
	evalResource = "https://mcp.example/"
	evalClient   = "rs-client"
)

var (
	evalTenant   = pgstore.ID("tenant-a")
	evalServerID = pgstore.ID("rs-1")
	evalAlice    = pgstore.ID("alice")
	evalApproval = pgstore.ID("approval-1")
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

func evalServer(t *testing.T) oauthports.McpResourceServerRepository {
	t.Helper()
	repo := pgstore.NewMcpResourceServerRepository(t)
	repo.Seed(&oauthdomain.McpResourceServer{
		TenantID: evalTenant, ID: evalServerID, Resource: evalResource, Name: "rs", Scopes: []string{"docs:read", "docs:write"},
		State: oauthdomain.McpResourceServerActive, ClientID: evalClient,
	})
	return repo
}

func evalRequest() ResourceAccessRequest {
	return ResourceAccessRequest{
		TenantID: evalTenant, ClientID: evalClient, Resource: evalResource, Token: "token",
		ResourceType: spec.ResourceTypeMcpOperation, ResourceID: "d1", Relation: spec.RelationMcpInvoke,
	}
}

func evalAgentToken() *oauthports.IntrospectionResult {
	return &oauthports.IntrospectionResult{
		Active: true, JTI: "jti", Sub: "agent-client", ClientID: "agent-client", Scope: "docs:read docs:write",
		Aud: []string{evalResource}, PrincipalType: oauthdomain.PrincipalTypeAgent, AgentID: "A1",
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
		token  *oauthports.IntrospectionResult
		mutate func(*ResourceAccessRequest)
		reason string
	}{
		{name: "無効なトークン", token: &oauthports.IntrospectionResult{Active: false}, reason: oauthdomain.ReasonTokenRejected},
		{name: "別の資源宛て", token: withToken(func(r *oauthports.IntrospectionResult) { r.Aud = []string{"https://other.example/"} }), reason: oauthdomain.ReasonTokenRejected},
		{name: "未登録の関係", token: evalAgentToken(), mutate: func(r *ResourceAccessRequest) { r.Relation = "owner" }, reason: oauthdomain.ReasonOperationNotRegistered},
		{name: "未登録の型", token: evalAgentToken(), mutate: func(r *ResourceAccessRequest) { r.ResourceType = "folder" }, reason: oauthdomain.ReasonOperationNotRegistered},
		{name: "Agent へ解決できない act", token: withToken(func(r *oauthports.IntrospectionResult) {
			r.PrincipalType, r.AgentID, r.Sub = "", "", evalAlice
			r.Act = map[string]any{"sub": "some-client"}
		}), reason: oauthdomain.ReasonPrincipalUnresolved},
		{name: "mTLS の拇印がない", token: withToken(func(r *oauthports.IntrospectionResult) {
			r.SenderConstraint = &oauthdomain.SenderConstraint{Type: spec.SenderConstraintMTLS, X5TS256: "thumb"}
		}), reason: oauthdomain.ReasonSenderProofInvalid},
		{name: "mTLS の拇印が違う", token: withToken(func(r *oauthports.IntrospectionResult) {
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
				Servers: evalServer(t), Tokens: evalTokens{result: tc.token}, Relations: relations, Approvals: pgstore.NewApprovalRequestStore(t),
			}, in, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if decision.Permitted || !slices.Equal(decision.Reasons, []string{tc.reason}) {
				t.Fatalf("decision=%+v, want reason %s", decision, tc.reason)
			}
			if len(relations.got) != 0 {
				t.Fatalf("関係の判定へ進んだ: %+v", relations.got)
			}
		})
	}
}

//spec:covers REQ-OAUTH2-062: 主体と行為者をトークンから導き、接続先の利用割当を判定すること
func TestEvaluateResourceAccessDerivesPrincipalsFromToken(t *testing.T) {
	now := time.Now().UTC()
	token := approvedToken()
	token.AgentChain = []string{"A1", "A2"}
	token.Act = map[string]any{"sub": "agent-client"}
	approvals := approvedStore(t, now)
	relations := &evalRelations{decision: accessports.RelationDecision{Permitted: true}}
	var events []spec.DomainEvent

	decision, err := EvaluateResourceAccess(evalTenantContext(), ResourceAccessDeps{
		Servers: evalServer(t), Tokens: evalTokens{result: token}, Relations: relations, Approvals: approvals,
		Emit: func(event spec.DomainEvent) { events = append(events, event) },
	}, approvedRequest("k", `{"amount":100}`), now)
	if err != nil {
		t.Fatal(err)
	}
	if !decision.Permitted {
		t.Fatalf("decision=%+v", decision)
	}
	got := relations.got[0]
	want := []accessports.PrincipalRef{{Type: "agent", ID: "A1"}, {Type: "agent", ID: "A2"}}
	if got.Subject != (accessports.PrincipalRef{Type: "user", ID: evalAlice}) || !slices.Equal(got.Actors, want) {
		t.Fatalf("subject=%+v actors=%+v", got.Subject, got.Actors)
	}
	if got.TenantID != evalTenant || got.Relation != spec.RelationMcpUse || got.ResourceID != evalServerID {
		t.Fatalf("check=%+v", got)
	}
	event, ok := events[0].(*oauthdomain.ResourceAccessEvaluated)
	if !ok || !event.Permitted || event.ResourceServerID != evalServerID || event.TokenID != "jti" {
		t.Fatalf("event=%+v", events)
	}
}

//spec:covers REQ-OAUTH2-062, REQ-AUTHORIZATION-005: 評価不能を許可へ倒さないこと
func TestEvaluateResourceAccessFailsClosed(t *testing.T) {
	boom := errors.New("down")
	server, approvals := evalServer(t), pgstore.NewApprovalRequestStore(t)
	cases := map[string]ResourceAccessDeps{
		"トークンの検証の失敗": {Servers: server, Tokens: evalTokens{err: boom}, Relations: &evalRelations{}, Approvals: approvals},
		"関係のストアの失敗":  {Servers: server, Tokens: evalTokens{result: evalAgentToken()}, Relations: &evalRelations{err: boom}, Approvals: approvals},
		"関係が未配線":     {Servers: server, Tokens: evalTokens{result: evalAgentToken()}, Approvals: approvals},
		"承認が未配線":     {Servers: server, Tokens: evalTokens{result: evalAgentToken()}, Relations: &evalRelations{}},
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

func approvedDetail() spec.AuthorizationDetail {
	return spec.AuthorizationDetail{
		Type: oauthdomain.ApprovedOperationDetailType, Locations: []string{evalResource}, Actions: []string{spec.RelationMcpInvoke}, Identifier: "d1",
		Fields: map[string]any{"amount": float64(100)},
	}
}

func approvedToken() *oauthports.IntrospectionResult {
	token := evalAgentToken()
	// 承認するのは User なので、承認を持つのは、User を代行する Agent のトークンである。
	token.PrincipalType, token.Sub = "", evalAlice
	token.ApprovalRequestID = evalApproval
	token.AuthorizationDetails = []spec.AuthorizationDetail{approvedDetail()}
	return token
}

// seedEvalParties は、承認の行が参照する User とクライアントを用意する。
func seedEvalParties(t *testing.T) {
	t.Helper()
	pgstore.SeedUsers(t, evalTenant, evalAlice, pgstore.ID("mallory"))
	pgstore.SeedClients(t, evalTenant, "agent-client", "generic-client", "other-client", evalClient)
}

func approvedStore(t *testing.T, now time.Time) *pgstore.ApprovalRequestStore {
	t.Helper()
	seedEvalParties(t)
	store := pgstore.NewApprovalRequestStore(t)
	// 一つのテストが承認を使い終えて、新しい承認を求めることがある。
	if err := store.DeleteAllForSub(evalTenantContext(), evalAlice); err != nil {
		t.Fatal(err)
	}
	if err := store.Create(evalTenantContext(), &approvaldomain.ApprovalRequest{
		ID: evalApproval, ClientID: "agent-client", UserID: evalAlice, AuthReqIDHash: "hash", IntervalSeconds: 5,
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
		{name: "関係の不許可", token: approvedToken(), relation: accessports.RelationDecision{Reasons: []string{reasonOperationAssignmentRequired}}, in: approvedRequest("k", `{"amount":100}`), reason: reasonOperationAssignmentRequired},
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
				Servers: evalServer(t), Tokens: evalTokens{result: tc.token},
				Relations: &evalRelations{decision: tc.relation}, Approvals: store,
			}, tc.in, now)
			if err != nil {
				t.Fatal(err)
			}
			if decision.Permitted || !slices.Equal(decision.Reasons, []string{tc.reason}) {
				t.Fatalf("decision=%+v, want %s", decision, tc.reason)
			}
			rec, err := store.FindByID(ctx, evalApproval)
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
		Servers: evalServer(t), Tokens: evalTokens{result: approvedToken()},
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
		Servers: evalServer(t), Tokens: evalTokens{result: approvedToken()},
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
	if !strings.Contains(encoded, `"approvalRequestId":"`+evalApproval+`"`) || !strings.Contains(encoded, decision.ApprovedOperation.OperationDigest) {
		t.Fatalf("event lacks correlation: %s", encoded)
	}
}

type failingClaimStore struct {
	*pgstore.ApprovalRequestStore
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
		Servers: evalServer(t), Tokens: evalTokens{result: approvedToken()},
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

//spec:covers REQ-OAUTH2-115: WAG から発行したトークンの評価は Agent を主体にし、外部主体と発行の根拠も監査に残す
func TestEvaluationAuditNamesTheLinkedAgentAndExternalSubject(t *testing.T) {
	token := wagAgentToken("wag:opaque")
	subject, actors, resolved, err := principalsFromToken(context.Background(), ResourceAccessDeps{}, "t1", token)
	if err != nil || !resolved || subject != (accessports.PrincipalRef{Type: oauthdomain.PrincipalTypeAgent, ID: "A1"}) || len(actors) != 0 {
		t.Fatalf("subject=%+v actors=%v resolved=%v err=%v", subject, actors, resolved, err)
	}
	audit := newEvaluationAudit(token, subject, actors)
	if audit.userID != "" || audit.agentID != "A1" || audit.externalSubject != "wag:opaque" || audit.wagProviderID != "p1" || audit.wagAgentLinkID != "l1" {
		t.Fatalf("audit = %+v", audit)
	}
}

//spec:covers REQ-OAUTH2-079: Agent の主体の act がゲートウェイだけなら主体を導き、登録のないクライアントでは導かない
func TestEvaluateResolvesAnAgentBehindAGateway(t *testing.T) {
	token := evalAgentToken()
	token.Act = map[string]any{"sub": evalClient}
	relations := &evalRelations{decision: accessports.RelationDecision{Permitted: true}}
	evaluate := func() ResourceAccessDecision {
		decision, err := EvaluateResourceAccess(evalTenantContext(), ResourceAccessDeps{
			Servers: evalServer(t), Tokens: evalTokens{result: token}, Relations: relations, Approvals: pgstore.NewApprovalRequestStore(t),
		}, evalRequest(), time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		return decision
	}
	// 承認するのは User なので、Agent が主体のトークンは承認の要求で止まる。割り当てを確かめる相手が、
	// 導いた主体を表す。
	if decision := evaluate(); !slices.Equal(decision.Reasons, []string{oauthdomain.ReasonApprovalRequired}) ||
		len(relations.got) != 1 || relations.got[0].Subject != (accessports.PrincipalRef{Type: oauthdomain.PrincipalTypeAgent, ID: "A1"}) {
		t.Fatalf("gateway: %+v checks=%+v", decision, relations.got)
	}
	token.Act = map[string]any{"sub": "unregistered"}
	if decision := evaluate(); decision.Permitted || decision.Reasons[0] != oauthdomain.ReasonPrincipalUnresolved {
		t.Fatalf("unregistered: %+v", decision)
	}
	token.Act = map[string]any{"sub": evalClient, "act": map[string]any{"sub": "other"}}
	if decision := evaluate(); decision.Permitted || decision.Reasons[0] != oauthdomain.ReasonPrincipalUnresolved {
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
	expiredStore := func(t *testing.T) *pgstore.ApprovalRequestStore {
		t.Helper()
		seedEvalParties(t)
		store := pgstore.NewApprovalRequestStore(t)
		if err := store.Create(evalTenantContext(), &approvaldomain.ApprovalRequest{
			ID: evalApproval, ClientID: "agent-client", UserID: evalAlice, AuthReqIDHash: "hash", IntervalSeconds: 5,
			State: spec.ApprovalConsumed, AuthorizationDetails: []spec.AuthorizationDetail{approvedDetail()},
			RequestedAt: now.Add(-time.Hour), ExpiresAt: now.Add(-time.Minute),
		}); err != nil {
			t.Fatal(err)
		}
		return store
	}

	cases := []struct {
		name     string
		token    *oauthports.IntrospectionResult
		relation accessports.RelationDecision
		store    func(*testing.T) *pgstore.ApprovalRequestStore
		in       ResourceAccessRequest
		reason   string
		want     []spec.AuthorizationDetail
	}{
		{
			name: "明細のない通常のトークン", token: plainToken(), relation: allow,
			in: approvedRequest("k", `{"amount":100}`), reason: oauthdomain.ReasonApprovalRequired,
			want: []spec.AuthorizationDetail{paymentFor(map[string]any{"amount": float64(100)})},
		},
		{
			name: "引数のない操作", token: plainToken(), relation: allow,
			in: approvedRequest("k", ""), reason: oauthdomain.ReasonApprovalRequired,
			want: []spec.AuthorizationDetail{paymentFor(nil)},
		},
		{
			name: "承認と異なる引数", token: approvedToken(), relation: allow,
			in: approvedRequest("k", `{"amount":1}`), reason: oauthdomain.ReasonApprovedOperationMismatch,
			want: []spec.AuthorizationDetail{paymentFor(map[string]any{"amount": float64(1)})},
		},
		{
			name: "期限切れの承認", token: approvedToken(), relation: allow, store: expiredStore,
			in: approvedRequest("k", `{"amount":100}`), reason: oauthdomain.ReasonApprovalExpired,
			want: []spec.AuthorizationDetail{paymentFor(map[string]any{"amount": float64(100)})},
		},
		{
			name: "関係の不許可", token: plainToken(),
			relation: accessports.RelationDecision{Reasons: []string{reasonOperationAssignmentRequired}},
			in:       approvedRequest("k", `{"amount":100}`), reason: reasonOperationAssignmentRequired,
		},
		{
			name: "オブジェクトでない引数", token: approvedToken(), relation: allow,
			in: approvedRequest("k", `[]`), reason: oauthdomain.ReasonApprovedOperationMismatch,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			newStore := tc.store
			if newStore == nil {
				newStore = func(t *testing.T) *pgstore.ApprovalRequestStore {
					t.Helper()
					return approvedStore(t, now)
				}
			}
			store := newStore(t)
			decision, err := EvaluateResourceAccess(evalTenantContext(), ResourceAccessDeps{
				Servers: evalServer(t), Tokens: evalTokens{result: tc.token},
				Relations: &evalRelations{decision: tc.relation}, Approvals: store,
			}, tc.in, now)
			if err != nil {
				t.Fatal(err)
			}
			if decision.Permitted || !slices.Equal(decision.Reasons, []string{tc.reason}) {
				t.Fatalf("decision=%+v, want %s", decision, tc.reason)
			}
			got, err := json.Marshal(decision.Remediation)
			if err != nil {
				t.Fatal(err)
			}
			want, err := json.Marshal(tc.want)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("remediation=%s, want %s", got, want)
			}
		})
	}

	t.Run("使用済みの承認", func(t *testing.T) {
		store := approvedStore(t, now)
		deps := ResourceAccessDeps{
			Servers: evalServer(t), Tokens: evalTokens{result: approvedToken()},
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
