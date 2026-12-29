package usecases_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	accessdomain "github.com/ambi/idmagic/idmagic/accesscontrol/internal/domain"
	accessinternalports "github.com/ambi/idmagic/idmagic/accesscontrol/internal/ports"
	accesscontrolusecases "github.com/ambi/idmagic/idmagic/accesscontrol/internal/usecases"
	accessports "github.com/ambi/idmagic/idmagic/accesscontrol/ports"
)

// connection は組み込みの割当の対象である接続先の登録 ID を表す。
var connection = accessdomain.ObjectRef{Type: "idmagic_mcp_operation", ID: "server-a"}

//spec:covers REQ-AUTHORIZATION-016: モデルを発行せず、割当と全行為者、現在の状態、scopeを合成する
func TestMcpOperationWithoutPublishedModel(t *testing.T) {
	h := newBareHarness(t)
	h.deps.Principals = principalsByID{"agent:reader": true, "agent:parent": true}
	tuple := accessdomain.RelationTuple{Resource: connection, Relation: "use", Subject: accessdomain.SubjectRef{Type: "agent", ID: "reader"}}
	parent := tuple
	parent.Subject.ID = "parent"
	_, err := accesscontrolusecases.WriteRelationTuples(context.Background(), h.deps, tenantID, accessinternalports.TupleWrite{Writes: []accessdomain.RelationTuple{tuple, parent}}, now)
	if err != nil {
		t.Fatal(err)
	}
	check := accessports.RelationCheck{TenantID: tenantID, ResourceType: connection.Type, ResourceID: connection.ID, Relation: "use", Subject: accessports.PrincipalRef{Type: "agent", ID: "reader"}, Actors: []accessports.PrincipalRef{{Type: "agent", ID: "parent"}}, GrantedScopes: []string{"docs:read"}, RequiredScopes: []string{"docs:read"}}
	assertDecision := func(want bool) {
		t.Helper()
		got, err := (accesscontrolusecases.RelationChecker{Deps: h.deps}).CheckRelation(context.Background(), check)
		if err != nil || got.Permitted != want {
			t.Fatalf("decision=%+v err=%v want=%v", got, err, want)
		}
	}
	assertDecision(true)
	check.ResourceID = "server-b"
	assertDecision(false)
	check.ResourceID = connection.ID
	check.GrantedScopes = nil
	assertDecision(false)
	check.GrantedScopes = []string{"docs:read"}
	h.deps.Principals = principalsByID{"agent:reader": true}
	assertDecision(false)
	h.deps.Principals = principalsByID{"agent:reader": true, "agent:parent": true}
	_, err = accesscontrolusecases.WriteRelationTuples(context.Background(), h.deps, tenantID, accessinternalports.TupleWrite{Deletes: []accessdomain.RelationTuple{parent}}, now)
	if err != nil {
		t.Fatal(err)
	}
	assertDecision(false)
}

//spec:covers REQ-AUTHORIZATION-016: 「すべて」の割当はどのスコープも許し、選んだスコープの割当はそのスコープだけを許す。スコープを指定しない判定は「すべて」だけを根拠にし、廃止した関係は書けず、読まれない。
func TestMcpOperationScopesLimitTheAssignment(t *testing.T) {
	h := newBareHarness(t)
	h.deps.Principals = principalsByID{"agent:reader": true, "agent:all": true, "agent:mixed": true, "agent:legacy": true}
	h.deps.Groups = groupsByPrincipal{groups: map[string][]string{"agent:mixed": {"writers"}}}
	ctx := context.Background()
	assign := func(agentID, relation string, scopes ...string) accessdomain.RelationTuple {
		return accessdomain.RelationTuple{Resource: connection, Relation: relation, Subject: accessdomain.SubjectRef{Type: "agent", ID: agentID}, Scopes: scopes}
	}
	writers := assign("writers", "use", "docs.write")
	writers.Subject = accessdomain.SubjectRef{Type: "group", ID: "writers", Relation: "member"}
	if _, err := accesscontrolusecases.WriteRelationTuples(ctx, h.deps, tenantID, accessinternalports.TupleWrite{Writes: []accessdomain.RelationTuple{
		assign("reader", "use", "docs.read"), assign("all", "use"), assign("mixed", "use", "docs.read"), writers,
	}}, now); err != nil {
		t.Fatal(err)
	}
	decide := func(agentID, scope string) bool {
		t.Helper()
		got, err := (accesscontrolusecases.RelationChecker{Deps: h.deps}).CheckRelation(ctx, accessports.RelationCheck{TenantID: tenantID, ResourceType: connection.Type, ResourceID: connection.ID, Relation: "use", Scope: scope, Subject: accessports.PrincipalRef{Type: "agent", ID: agentID}})
		if err != nil {
			t.Fatal(err)
		}
		return got.Permitted
	}
	want := map[string]map[string]bool{
		"reader": {"docs.read": true, "docs.write": false, "": false},
		"all":    {"docs.read": true, "docs.write": true, "": true},
		"mixed":  {"docs.read": true, "docs.write": true, "docs.delete": false, "": false},
	}
	for agentID, scopes := range want {
		for scope, permitted := range scopes {
			if got := decide(agentID, scope); got != permitted {
				t.Errorf("%s %q = %v, want %v", agentID, scope, got, permitted)
			}
		}
	}
	if _, err := accesscontrolusecases.WriteRelationTuples(ctx, h.deps, tenantID, accessinternalports.TupleWrite{Writes: []accessdomain.RelationTuple{assign("other", "invoke")}}, now); err == nil {
		t.Fatal("a relation other than use was accepted")
	}
}

//spec:covers REQ-AUTHORIZATION-002: 既にある組の追加はスコープの範囲を置き換え、広げも狭めもその後の判定に効く。
func TestRewritingAnAssignmentReplacesItsScopes(t *testing.T) {
	h := newBareHarness(t)
	h.assign(t, tenantID, assignment("user", "alice"))
	narrowed := assignment("user", "alice")
	narrowed.Scopes = []string{"docs.write", "docs.read"}
	outcome, err := accesscontrolusecases.WriteRelationTuples(context.Background(), h.deps, tenantID, accessinternalports.TupleWrite{Writes: []accessdomain.RelationTuple{narrowed}}, now)
	if err != nil || outcome.WrittenCount != 1 {
		t.Fatalf("outcome=%+v err=%v, want the scope change counted", outcome, err)
	}
	listed, err := accesscontrolusecases.ListRelationTuples(context.Background(), h.deps, tenantID, accessinternalports.RelationTupleFilter{}, accessinternalports.RelationTuplePage{Limit: 10})
	if err != nil || len(listed.Tuples) != 1 || !slices.Equal(listed.Tuples[0].Scopes, []string{"docs.read", "docs.write"}) {
		t.Fatalf("tuples=%+v err=%v, want one assignment with both scopes", listed.Tuples, err)
	}
	// 順序だけが違う再書き込みは変更ではない。
	narrowed.Scopes = []string{"docs.read", "docs.write"}
	if outcome, err := accesscontrolusecases.WriteRelationTuples(context.Background(), h.deps, tenantID, accessinternalports.TupleWrite{Writes: []accessdomain.RelationTuple{narrowed}}, now); err != nil || outcome.WrittenCount != 0 {
		t.Fatalf("outcome=%+v err=%v, want no change", outcome, err)
	}
}

// groupsByPrincipal は IdManagement の所属の解決のダブルである。キーは "<型>:<ID>"。
type groupsByPrincipal struct {
	groups map[string][]string
	err    error
}

func (g groupsByPrincipal) GroupIDs(_ context.Context, _, principalType, principalID string) ([]string, error) {
	return g.groups[principalType+":"+principalID], g.err
}

//spec:covers REQ-AUTHORIZATION-016: Group への割当は判定のたびに IdManagement の現在の所属で解決し、タプルの成員を数えず、Agent はエージェントの Group の所属で解き、解決の失敗を拒否にする。
func TestMcpOperationGroupAssignmentUsesCurrentMembership(t *testing.T) {
	h := newBareHarness(t)
	h.deps.Principals = principalsByID{"user:alice": true, "agent:reader": true}
	ctx := context.Background()
	groupAssignment := func(groupID string) accessdomain.RelationTuple {
		return accessdomain.RelationTuple{Resource: connection, Relation: "use", Subject: accessdomain.SubjectRef{Type: "group", ID: groupID, Relation: "member"}}
	}
	if _, err := accesscontrolusecases.WriteRelationTuples(ctx, h.deps, tenantID, accessinternalports.TupleWrite{Writes: []accessdomain.RelationTuple{groupAssignment("eng"), groupAssignment("bots")}}, now); err != nil {
		t.Fatalf("group#member was not accepted on the reserved type: %v", err)
	}
	// 管理者が汎用の書き込みで作れる成員のタプルは、IdManagement の所属の代わりにならない。
	if _, err := h.deps.Tuples.Write(ctx, tenantID, accessinternalports.TupleWrite{Writes: []accessdomain.RelationTuple{
		groupAssignment("sales"),
		{Resource: accessdomain.ObjectRef{Type: "group", ID: "sales"}, Relation: "member", Subject: accessdomain.SubjectRef{Type: "user", ID: "alice"}},
		{Resource: accessdomain.ObjectRef{Type: "group", ID: "sales"}, Relation: "member", Subject: accessdomain.SubjectRef{Type: "agent", ID: "reader"}},
	}}); err != nil {
		t.Fatal(err)
	}
	decide := func(subject accessports.PrincipalRef, groups groupsByPrincipal) (bool, error) {
		t.Helper()
		h.deps.Groups = groups
		got, err := (accesscontrolusecases.RelationChecker{Deps: h.deps}).CheckRelation(ctx, accessports.RelationCheck{TenantID: tenantID, ResourceType: connection.Type, ResourceID: connection.ID, Relation: "use", Subject: subject})
		return got.Permitted, err
	}
	alice := accessports.PrincipalRef{Type: "user", ID: "alice"}
	if permitted, err := decide(alice, groupsByPrincipal{groups: map[string][]string{"user:alice": {"eng"}}}); err != nil || !permitted {
		t.Fatalf("a member of the assigned group was denied: permitted=%v err=%v", permitted, err)
	}
	if permitted, err := decide(alice, groupsByPrincipal{groups: map[string][]string{"user:alice": {"other"}}}); err != nil || permitted {
		t.Fatalf("a stored member tuple or a removed membership was counted: permitted=%v err=%v", permitted, err)
	}
	agent := accessports.PrincipalRef{Type: "agent", ID: "reader"}
	if permitted, err := decide(agent, groupsByPrincipal{groups: map[string][]string{"agent:reader": {"bots"}}}); err != nil || !permitted {
		t.Fatalf("a member of the assigned agent group was denied: permitted=%v err=%v", permitted, err)
	}
	if permitted, err := decide(agent, groupsByPrincipal{groups: map[string][]string{"user:alice": {"bots"}}}); err != nil || permitted {
		t.Fatalf("an agent outside the group or a stored member tuple was counted: permitted=%v err=%v", permitted, err)
	}
	if permitted, err := decide(alice, groupsByPrincipal{err: errors.New("directory unavailable")}); err == nil || permitted {
		t.Fatalf("an unresolved membership did not fail closed: permitted=%v err=%v", permitted, err)
	}
	h.deps.Groups = nil
	if got, err := (accesscontrolusecases.RelationChecker{Deps: h.deps}).CheckRelation(ctx, accessports.RelationCheck{TenantID: tenantID, ResourceType: connection.Type, ResourceID: connection.ID, Relation: "use", Subject: alice}); err == nil || got.Permitted {
		t.Fatalf("a missing membership resolver did not fail closed: %+v err=%v", got, err)
	}
}
