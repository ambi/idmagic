package usecases

import (
	"context"
	"errors"
	"slices"
	"testing"

	accessports "github.com/ambi/idmagic/idmagic/accesscontrol/ports"
	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// everything は「すべて」の割当を表す。
const everything = "*"

// assignedRelations は主体ごとの割当のスコープを持ち、主体と行為者の全員がスコープを持つことを求める判定
// (REQ-AUTHORIZATION-004、REQ-AUTHORIZATION-016) を模す。空のスコープの判定は「すべて」の割当だけが満たす。
type assignedRelations struct {
	scopes map[string][]string
	err    error
	checks []accessports.RelationCheck
}

func (r *assignedRelations) CheckRelation(_ context.Context, check accessports.RelationCheck) (accessports.RelationDecision, error) {
	r.checks = append(r.checks, check)
	if r.err != nil {
		return accessports.RelationDecision{}, r.err
	}
	for _, p := range append([]accessports.PrincipalRef{check.Subject}, check.Actors...) {
		held := r.scopes[p.Type+":"+p.ID]
		if !slices.Contains(held, everything) && (check.Scope == "" || !slices.Contains(held, check.Scope)) {
			return accessports.RelationDecision{}, nil
		}
	}
	return accessports.RelationDecision{Permitted: true}, nil
}

// boundClients は、どのクライアントにも Application が関連付いている (true) か、いない (false) 状態を模す。
type boundClients bool

func (b boundClients) HasApplication(context.Context, string, appdomain.ApplicationProtocolType, string) (bool, error) {
	return bool(b), nil
}

const docsResource = "https://mcp.example/"

func docsServer(scopes ...string) *oauthdomain.McpResourceServer {
	return &oauthdomain.McpResourceServer{
		TenantID: "t1", ID: "srv", Resource: docsResource, Scopes: scopes, State: oauthdomain.McpResourceServerActive,
	}
}

func narrowContext() context.Context { return tenantports.WithTenantID(context.Background(), "t1") }

//spec:covers REQ-OAUTH2-124: 利用者の現在の割当が許すスコープだけを残し、登録にないスコープを落とし、offline_access は変えない。
func TestScopeNarrowerKeepsTheUsersScopes(t *testing.T) {
	requested := []string{"docs.read", "docs.write", "removed", oauthdomain.OfflineAccessScope}
	for name, tc := range map[string]struct{ held, want []string }{
		"読み取りだけ": {[]string{"docs.read"}, []string{"docs.read", oauthdomain.OfflineAccessScope}},
		"すべて":    {[]string{everything}, []string{"docs.read", "docs.write", oauthdomain.OfflineAccessScope}},
		"割当がない":  {nil, nil},
		// 登録から消えたスコープだけの割当を「すべて」とみなさない。
		"消えたスコープだけ": {[]string{"removed"}, nil},
	} {
		relations := &assignedRelations{scopes: map[string][]string{"user:u1": tc.held}}
		narrower := ScopeNarrower{Applications: boundClients(true), Servers: newFakeMcpResourceServerRepo(docsServer("docs.read", "docs.write")), Relations: relations}
		got, err := narrower.Narrow(narrowContext(), []string{docsResource}, ScopePrincipal{Sub: "u1", ClientID: "app"}, requested)
		if tc.want == nil {
			if !errors.Is(err, ErrNotAssigned) {
				t.Errorf("%s: got %v, %v; want ErrNotAssigned", name, got, err)
			}
			continue
		}
		if err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, %v; want %v", name, got, err, tc.want)
		}
	}
}

//spec:covers REQ-OAUTH2-124: 本人の代理の Agent では、狭い側が本人でも Agent でも、両方が持つスコープに絞る。
func TestScopeNarrowerIntersectsUserAndAgent(t *testing.T) {
	for name, scopes := range map[string]map[string][]string{
		"本人が狭い":     {"user:u1": {"docs.read"}, "agent:a1": {everything}},
		"Agent が狭い": {"user:u1": {everything}, "agent:a1": {"docs.read"}},
	} {
		relations := &assignedRelations{scopes: scopes}
		narrower := ScopeNarrower{Applications: boundClients(true), Servers: newFakeMcpResourceServerRepo(docsServer("docs.read", "docs.write")), Relations: relations, RequestingAgentID: "a1"}
		got, err := narrower.Narrow(narrowContext(), []string{docsResource}, ScopePrincipal{Sub: "u1", ClientID: "agent-client"}, []string{"docs.read", "docs.write"})
		if err != nil || !slices.Equal(got, []string{"docs.read"}) {
			t.Fatalf("%s: got %v, %v; want only docs.read", name, got, err)
		}
		for _, check := range relations.checks {
			if check.Subject != (accessports.PrincipalRef{Type: "user", ID: "u1"}) || len(check.Actors) != 1 || check.Actors[0].ID != "a1" {
				t.Fatalf("%s: check did not pair the user with the agent: %+v", name, check)
			}
		}
	}
}

//spec:covers REQ-OAUTH2-124: Agent が主体のトークンは Agent の割当で絞り、主体のないクライアントには発行させない。
func TestScopeNarrowerResolvesThePrincipalLikeTheEvaluation(t *testing.T) {
	both := []string{"docs.read", "docs.write"}
	narrower := ScopeNarrower{Applications: boundClients(true), Servers: newFakeMcpResourceServerRepo(docsServer(both...)), Relations: &assignedRelations{scopes: map[string][]string{
		"agent:a1": {everything}, "agent:a2": {"docs.read"},
	}}}
	for name, tc := range map[string]struct {
		principal ScopePrincipal
		want      []string
		err       error
	}{
		"Agent":       {ScopePrincipal{Sub: "agent-client", ClientID: "agent-client", AgentID: "a1"}, both, nil},
		"WAG の Agent": {ScopePrincipal{Sub: "wag:opaque", AgentID: "a2", AgentChain: []string{"a2"}}, []string{"docs.read"}, nil},
		"主体のないクライアント": {ScopePrincipal{Sub: "machine", ClientID: "machine"}, nil, ErrNotAssigned},
	} {
		got, err := narrower.Narrow(narrowContext(), []string{docsResource}, tc.principal, both)
		if !errors.Is(err, tc.err) || !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, %v; want %v, %v", name, got, err, tc.want, tc.err)
		}
	}
}

//spec:covers REQ-OAUTH2-124: スコープを登録していない接続先は「すべて」の割当を持つ主体にだけ発行させる。
func TestScopeNarrowerRequiresAnAssignmentWithoutRegisteredScopes(t *testing.T) {
	narrower := ScopeNarrower{Applications: boundClients(true), Servers: newFakeMcpResourceServerRepo(docsServer()), Relations: &assignedRelations{scopes: map[string][]string{"user:u1": {everything}}}}
	if got, err := narrower.Narrow(narrowContext(), []string{docsResource}, ScopePrincipal{Sub: "u1"}, nil); err != nil || len(got) != 0 {
		t.Fatalf("assigned user: got %v, %v", got, err)
	}
	if _, err := narrower.Narrow(narrowContext(), []string{docsResource}, ScopePrincipal{Sub: "u2"}, nil); !errors.Is(err, ErrNotAssigned) {
		t.Fatalf("unassigned user: err = %v, want ErrNotAssigned", err)
	}
}

//spec:covers REQ-OAUTH2-124: 割当を読めないときと、接続先が登録にないか無効なときは発行させず、宛先のない発行は判定しない。
func TestScopeNarrowerFailsClosedAndSkipsTokensWithoutAudience(t *testing.T) {
	scopes := []string{"openid", "docs.read"}
	failing := &assignedRelations{err: errors.New("store down")}
	disabled := docsServer("docs.read")
	disabled.State = oauthdomain.McpResourceServerDisabled
	allowed := &assignedRelations{scopes: map[string][]string{"user:u1": {everything}}}
	for name, tc := range map[string]struct {
		narrower  ScopeNarrower
		audiences []string
		want      error
	}{
		"割当を読めない":  {ScopeNarrower{Applications: boundClients(true), Servers: newFakeMcpResourceServerRepo(docsServer("docs.read")), Relations: failing}, []string{docsResource}, ErrAssignmentsUnavailable},
		"判定が未配線":   {ScopeNarrower{Applications: boundClients(true), Servers: newFakeMcpResourceServerRepo(docsServer("docs.read"))}, []string{docsResource}, ErrAssignmentsUnavailable},
		"登録が未配線":   {ScopeNarrower{Applications: boundClients(true), Relations: allowed}, []string{docsResource}, ErrAssignmentsUnavailable},
		"登録にない宛先":  {ScopeNarrower{Applications: boundClients(true), Servers: newFakeMcpResourceServerRepo(docsServer("docs.read")), Relations: allowed}, []string{"https://other.example/"}, ErrNotAssigned},
		"無効な接続先":   {ScopeNarrower{Applications: boundClients(true), Servers: newFakeMcpResourceServerRepo(disabled), Relations: allowed}, []string{docsResource}, ErrNotAssigned},
		"片方が登録にない": {ScopeNarrower{Applications: boundClients(true), Servers: newFakeMcpResourceServerRepo(docsServer("docs.read")), Relations: allowed}, []string{docsResource, "https://other.example/"}, ErrNotAssigned},
	} {
		if got, err := tc.narrower.Narrow(narrowContext(), tc.audiences, ScopePrincipal{Sub: "u1"}, scopes); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, %v; want %v", name, got, err, tc.want)
		}
	}
	checked := len(failing.checks)
	got, err := ScopeNarrower{Applications: boundClients(true), Relations: failing}.Narrow(narrowContext(), nil, ScopePrincipal{Sub: "u1"}, scopes)
	if err != nil || !slices.Equal(got, scopes) || len(failing.checks) != checked {
		t.Fatalf("a token without audience was narrowed: %v, %v", got, err)
	}
}

//spec:covers REQ-OAUTH2-124, REQ-OAUTH2-125: 発行の入力を絞って印を付け、何も残らなければ指定の誤りで、割当を読めなければ temporarily_unavailable で拒む。
func TestNarrowIssuanceMarksTheInputAndMapsFailures(t *testing.T) {
	input := func(sub string) oauthports.AccessTokenInput {
		return oauthports.AccessTokenInput{
			Client: &oauthdomain.OAuth2Client{ClientID: "app"}, Sub: sub, Audiences: []string{docsResource},
			Scopes: []string{"docs.read", "docs.write", oauthdomain.OfflineAccessScope},
		}
	}
	servers := newFakeMcpResourceServerRepo(docsServer("docs.read", "docs.write"))
	narrower := ScopeNarrower{Applications: boundClients(true), Servers: servers, Relations: &assignedRelations{scopes: map[string][]string{"user:u1": {"docs.read"}}}}
	in := input("u1")
	if err := narrower.NarrowIssuance(narrowContext(), &in, "invalid_scope"); err != nil {
		t.Fatal(err)
	}
	if !in.ScopesNarrowed || !slices.Equal(in.Scopes, []string{"docs.read", oauthdomain.OfflineAccessScope}) {
		t.Fatalf("in = %+v", in)
	}
	failing := ScopeNarrower{Applications: boundClients(true), Servers: servers, Relations: &assignedRelations{err: errors.New("down")}}
	for name, tc := range map[string]struct {
		narrower  ScopeNarrower
		sub, want string
	}{
		"割当がない":   {narrower, "u2", "invalid_grant"},
		"割当を読めない": {failing, "u1", "temporarily_unavailable"},
	} {
		in := input(tc.sub)
		err := tc.narrower.NarrowIssuance(narrowContext(), &in, "invalid_grant")
		if oauthErr, ok := errors.AsType[*OAuthError](err); !ok || oauthErr.Code != tc.want {
			t.Errorf("%s: err = %v, want %s", name, err, tc.want)
		}
		if in.ScopesNarrowed {
			t.Errorf("%s: a failed narrowing marked the input", name)
		}
	}
}

//spec:covers REQ-OAUTH2-124: 宛先の決まらない要求は、クライアントの登録か Active な接続先の登録にあるスコープだけを受け付ける。
func TestRequestableScopesConsultsActiveServers(t *testing.T) {
	client := &oauthdomain.OAuth2Client{TenantID: "t1", ClientID: "app", Scope: "openid"}
	disabled := docsServer("docs.write")
	disabled.ID, disabled.Resource, disabled.State = "off", "https://off.example/", oauthdomain.McpResourceServerDisabled
	servers := newFakeMcpResourceServerRepo(docsServer("docs.read"), disabled)
	for scope, want := range map[string]bool{
		"openid": true, "docs.read": true, "docs.write": false, "unknown": false, oauthdomain.OfflineAccessScope: false,
	} {
		if got, err := RequestableScopes(narrowContext(), servers, client, []string{scope}); err != nil || got != want {
			t.Errorf("%s: got %v, %v; want %v", scope, got, err, want)
		}
	}
}

type failingApplications struct{}

func (failingApplications) HasApplication(context.Context, string, appdomain.ApplicationProtocolType, string) (bool, error) {
	return false, errors.New("down")
}

//spec:covers REQ-OAUTH2-147: 割当があっても、Agent にもアプリケーションにも結び付かないクライアントには発行せず、結び付きを読めなければ許可へ退避しない
func TestScopeNarrowerRequiresABoundClient(t *testing.T) {
	user := ScopePrincipal{Sub: "u1", ClientID: "app"}
	for name, tc := range map[string]struct {
		applications ClientApplications
		agentID      string
		principal    ScopePrincipal
		want         error
		code         string
	}{
		"アプリケーションに関連付く": {boundClients(true), "", user, nil, ""},
		"Agent に束縛":     {boundClients(false), "a1", user, nil, ""},
		"結び付きがない":       {boundClients(false), "", user, ErrClientNotBound, "invalid_target"},
		"結び付きを読めない":     {failingApplications{}, "", user, ErrAssignmentsUnavailable, "temporarily_unavailable"},
		"結び付きが未配線":      {nil, "", user, ErrAssignmentsUnavailable, "temporarily_unavailable"},
		"主体がクライアント自身":   {boundClients(false), "", ScopePrincipal{Sub: "app", ClientID: "app"}, ErrNotAssigned, "invalid_scope"},
	} {
		narrower := ScopeNarrower{
			Servers:           newFakeMcpResourceServerRepo(docsServer("docs.read")),
			Relations:         &assignedRelations{scopes: map[string][]string{"user:u1": {everything}, "agent:a1": {everything}}},
			RequestingAgentID: tc.agentID, Applications: tc.applications,
		}
		if _, err := narrower.Narrow(narrowContext(), []string{docsResource}, tc.principal, []string{"docs.read"}); !errors.Is(err, tc.want) {
			t.Errorf("%s: err=%v, want %v", name, err, tc.want)
		}
		in := oauthports.AccessTokenInput{Client: &oauthdomain.OAuth2Client{ClientID: tc.principal.ClientID}, Sub: tc.principal.Sub, Scopes: []string{"docs.read"}, Audiences: []string{docsResource}}
		err := narrower.NarrowIssuance(narrowContext(), &in, "invalid_scope")
		oe, _ := errors.AsType[*OAuthError](err)
		if (tc.code == "") != (err == nil) || oe != nil && oe.Code != tc.code || in.ScopesNarrowed != (tc.want == nil) {
			t.Errorf("%s: issuance err=%v narrowed=%v, want %q", name, err, in.ScopesNarrowed, tc.code)
		}
	}
	if _, err := (ScopeNarrower{}).Narrow(narrowContext(), nil, user, []string{"openid"}); err != nil {
		t.Errorf("接続先のない発行: %v", err)
	}
}
