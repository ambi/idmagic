package usecases

import (
	"context"
	"errors"
	"slices"
	"testing"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// stageRelations は主体ごとの割当の段階を持ち、段階の累積と、主体と行為者の全員が段階を持つことを求める
// 判定 (REQ-AUTHORIZATION-004、REQ-AUTHORIZATION-016) を模す。
type stageRelations struct {
	stages map[string]string
	err    error
	checks []accessports.RelationCheck
}

func (r *stageRelations) CheckRelation(_ context.Context, check accessports.RelationCheck) (accessports.RelationDecision, error) {
	r.checks = append(r.checks, check)
	if r.err != nil {
		return accessports.RelationDecision{}, r.err
	}
	holds := func(p accessports.PrincipalRef) bool {
		return slices.Index(spec.McpStageRelations, r.stages[p.Type+":"+p.ID]) >= slices.Index(spec.McpStageRelations, check.Relation)
	}
	if !holds(check.Subject) {
		return accessports.RelationDecision{}, nil
	}
	for _, actor := range check.Actors {
		if !holds(actor) {
			return accessports.RelationDecision{}, nil
		}
	}
	return accessports.RelationDecision{Permitted: true}, nil
}

func tierServer() *oauthdomain.McpResourceServer {
	return &oauthdomain.McpResourceServer{
		TenantID: "t1", ID: "srv", Resource: "https://mcp.example/", Scopes: []string{"files.read"},
		State: oauthdomain.McpResourceServerActive,
	}
}

func tierContext() context.Context { return tenantports.WithTenantID(context.Background(), "t1") }

//spec:covers REQ-OAUTH2-124: 利用者の現在の割当の段階が持つ段階のスコープだけを残し、ほかのスコープは変えない。
func TestTierScopeNarrowerKeepsTheUsersStage(t *testing.T) {
	requested := []string{"files.read", spec.ScopeMcpRead, spec.ScopeMcpWrite, spec.ScopeMcpDestructive, oauthdomain.OfflineAccessScope}
	cases := map[string][]string{
		spec.RelationMcpUseRead:       {"files.read", spec.ScopeMcpRead, oauthdomain.OfflineAccessScope},
		spec.RelationMcpUseReversible: {"files.read", spec.ScopeMcpRead, spec.ScopeMcpWrite, oauthdomain.OfflineAccessScope},
		spec.RelationMcpUseAll:        requested,
		"":                            {"files.read", oauthdomain.OfflineAccessScope},
	}
	for stage, want := range cases {
		relations := &stageRelations{stages: map[string]string{"user:u1": stage}}
		narrower := TierScopeNarrower{Servers: newFakeMcpResourceServerRepo(tierServer()), Relations: relations}
		got, err := narrower.Narrow(tierContext(), []string{"https://mcp.example/"}, TierPrincipal{Sub: "u1", ClientID: "app"}, requested)
		if err != nil {
			t.Fatalf("stage %q: %v", stage, err)
		}
		if !slices.Equal(got, want) {
			t.Errorf("stage %q: got %v, want %v", stage, got, want)
		}
	}
}

//spec:covers REQ-OAUTH2-124: 本人の代理の Agent では、本人と Agent の両方が持つ段階に絞る。
func TestTierScopeNarrowerTakesTheNarrowerOfUserAndAgent(t *testing.T) {
	relations := &stageRelations{stages: map[string]string{"user:u1": spec.RelationMcpUseReversible, "agent:a1": spec.RelationMcpUseRead}}
	narrower := TierScopeNarrower{Servers: newFakeMcpResourceServerRepo(tierServer()), Relations: relations, RequestingAgentID: "a1"}
	got, err := narrower.Narrow(tierContext(), []string{"https://mcp.example/"}, TierPrincipal{Sub: "u1", ClientID: "agent-client"}, spec.McpTierScopes)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []string{spec.ScopeMcpRead}) {
		t.Fatalf("got %v, want only mcp.read", got)
	}
	for _, check := range relations.checks {
		if check.Subject != (accessports.PrincipalRef{Type: "user", ID: "u1"}) || len(check.Actors) != 1 || check.Actors[0].ID != "a1" {
			t.Fatalf("check did not pair the user with the agent: %+v", check)
		}
	}
}

//spec:covers REQ-OAUTH2-124: Agent が主体のトークンは Agent の段階で、外部ワークロードは発行ポリシーの段階で絞り、主体のないクライアントには段階のスコープを残さない。
func TestTierScopeNarrowerResolvesThePrincipalLikeTheEvaluation(t *testing.T) {
	wag := &oauthdomain.WAGIssuance{ProviderID: "iss", PolicyID: "pol", ProviderRevision: 1}
	relations := &stageRelations{stages: map[string]string{
		"agent:a1":                            spec.RelationMcpUseAll,
		"wag_policy:" + wag.PolicySubjectID(): spec.RelationMcpUseRead,
	}}
	narrower := TierScopeNarrower{Servers: newFakeMcpResourceServerRepo(tierServer()), Relations: relations}
	for name, tc := range map[string]struct {
		principal TierPrincipal
		want      []string
	}{
		"Agent":       {TierPrincipal{Sub: "agent-client", ClientID: "agent-client", AgentID: "a1"}, spec.McpTierScopes},
		"外部ワークロード":    {TierPrincipal{Sub: "opaque", ClientID: "c", WAG: wag}, []string{spec.ScopeMcpRead}},
		"主体のないクライアント": {TierPrincipal{Sub: "machine", ClientID: "machine"}, []string{}},
	} {
		got, err := narrower.Narrow(tierContext(), []string{"https://mcp.example/"}, tc.principal, spec.McpTierScopes)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}

//spec:covers REQ-OAUTH2-124: 割当を読めないときは絞らずに発行させず、一つの接続先を指さない発行には段階のスコープを残さず、段階のスコープのない発行は判定しない。
func TestTierScopeNarrowerFailsClosedAndSkipsOtherAudiences(t *testing.T) {
	failing := &stageRelations{err: errors.New("store down")}
	narrower := TierScopeNarrower{Servers: newFakeMcpResourceServerRepo(tierServer()), Relations: failing}
	if _, err := narrower.Narrow(tierContext(), []string{"https://mcp.example/"}, TierPrincipal{Sub: "u1"}, spec.McpTierScopes); !errors.Is(err, ErrTierScopesUnavailable) {
		t.Fatalf("err = %v, want ErrTierScopesUnavailable", err)
	}
	unwired := TierScopeNarrower{Servers: newFakeMcpResourceServerRepo(tierServer())}
	if _, err := unwired.Narrow(tierContext(), []string{"https://mcp.example/"}, TierPrincipal{Sub: "u1"}, spec.McpTierScopes); !errors.Is(err, ErrTierScopesUnavailable) {
		t.Fatalf("unwired err = %v, want ErrTierScopesUnavailable", err)
	}
	for name, tc := range map[string]struct {
		audiences, scopes, want []string
	}{
		"ほかの宛先":      {[]string{"https://other.example/"}, []string{"openid", spec.ScopeMcpRead}, []string{"openid"}},
		"宛先なし":       {nil, []string{"openid", spec.ScopeMcpRead}, []string{"openid"}},
		"複数の宛先":      {[]string{"https://mcp.example/", "https://other.example/"}, []string{spec.ScopeMcpRead}, []string{}},
		"段階のスコープがない": {[]string{"https://mcp.example/"}, []string{"files.read"}, []string{"files.read"}},
	} {
		got, err := narrower.Narrow(tierContext(), tc.audiences, TierPrincipal{Sub: "u1"}, tc.scopes)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, %v; want %v", name, got, err, tc.want)
		}
	}
	if len(failing.checks) != 1 {
		t.Fatalf("checks = %d, want only the first failing check", len(failing.checks))
	}
}

func TestGrantsResourceAccess(t *testing.T) {
	if GrantsResourceAccess([]string{oauthdomain.OfflineAccessScope}) || GrantsResourceAccess(nil) {
		t.Fatal("offline_access alone granted access")
	}
	if !GrantsResourceAccess([]string{spec.ScopeMcpRead, oauthdomain.OfflineAccessScope}) {
		t.Fatal("a tier scope did not grant access")
	}
}

//spec:covers REQ-OAUTH2-124, REQ-OAUTH2-125: 発行の入力を絞って印を付け、何も残らなければ指定の誤りで、割当を読めなければ temporarily_unavailable で拒む。
func TestNarrowIssuanceMarksTheInputAndMapsFailures(t *testing.T) {
	relations := &stageRelations{stages: map[string]string{"user:u1": spec.RelationMcpUseRead}}
	narrower := TierScopeNarrower{Servers: newFakeMcpResourceServerRepo(tierServer()), Relations: relations}
	in := oauthports.AccessTokenInput{Client: &oauthdomain.OAuth2Client{ClientID: "app"}, Sub: "u1", Audiences: []string{"https://mcp.example/"}, Scopes: spec.McpTierScopes}
	if err := narrower.NarrowIssuance(tierContext(), &in, "invalid_scope"); err != nil {
		t.Fatal(err)
	}
	if !in.TierScopesNarrowed || !slices.Equal(in.Scopes, []string{spec.ScopeMcpRead}) {
		t.Fatalf("in = %+v", in)
	}
	unassigned := oauthports.AccessTokenInput{Client: &oauthdomain.OAuth2Client{ClientID: "app"}, Sub: "u2", Audiences: []string{"https://mcp.example/"}, Scopes: []string{spec.ScopeMcpRead, oauthdomain.OfflineAccessScope}}
	var oauthErr *OAuthError
	if err := narrower.NarrowIssuance(tierContext(), &unassigned, "invalid_grant"); !errors.As(err, &oauthErr) || oauthErr.Code != "invalid_grant" {
		t.Fatalf("err = %v, want invalid_grant", err)
	}
	failing := TierScopeNarrower{Servers: newFakeMcpResourceServerRepo(tierServer()), Relations: &stageRelations{err: errors.New("down")}}
	in = oauthports.AccessTokenInput{Client: &oauthdomain.OAuth2Client{ClientID: "app"}, Sub: "u1", Audiences: []string{"https://mcp.example/"}, Scopes: spec.McpTierScopes}
	if err := failing.NarrowIssuance(tierContext(), &in, "invalid_scope"); !errors.As(err, &oauthErr) || oauthErr.Code != "temporarily_unavailable" {
		t.Fatalf("err = %v, want temporarily_unavailable", err)
	}
	if in.TierScopesNarrowed {
		t.Fatal("a failed narrowing marked the input")
	}
}
