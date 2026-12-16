package usecases_test

import (
	"context"
	"errors"
	"testing"

	accessdomain "github.com/ambi/idmagic/backend/accesscontrol/internal/domain"
	accessinternalports "github.com/ambi/idmagic/backend/accesscontrol/internal/ports"
	accesscontrolusecases "github.com/ambi/idmagic/backend/accesscontrol/internal/usecases"
	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"
)

// connection は組み込みの割当の対象である接続先の登録 ID を表す。
var connection = accessdomain.ObjectRef{Type: "idmagic_mcp_operation", ID: "server-a"}

//spec:covers REQ-AUTHORIZATION-016: モデルを発行せず、割当と全行為者、現在の状態、scopeを合成する
func TestMcpOperationWithoutPublishedModel(t *testing.T) {
	h := newBareHarness()
	h.deps.Principals = principalsByID{"agent:reader": true, "agent:parent": true}
	tuple := accessdomain.RelationTuple{Resource: connection, Relation: "use_all", Subject: accessdomain.SubjectRef{Type: "agent", ID: "reader"}}
	parent := tuple
	parent.Subject.ID = "parent"
	_, err := accesscontrolusecases.WriteRelationTuples(context.Background(), h.deps, tenantID, accessinternalports.TupleWrite{Writes: []accessdomain.RelationTuple{tuple, parent}}, now)
	if err != nil {
		t.Fatal(err)
	}
	check := accessports.RelationCheck{TenantID: tenantID, ResourceType: connection.Type, ResourceID: connection.ID, Relation: "use_all", Subject: accessports.PrincipalRef{Type: "agent", ID: "reader"}, Actors: []accessports.PrincipalRef{{Type: "agent", ID: "parent"}}, GrantedScopes: []string{"docs:read"}, RequiredScopes: []string{"docs:read"}}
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

//spec:covers REQ-AUTHORIZATION-001: 利用者のモデルから組み込み定義を上書きできない
func TestMcpOperationModelCannotBeOverridden(t *testing.T) {
	h := newBareHarness()
	_, err := accesscontrolusecases.PutAuthorizationModel(context.Background(), h.deps, tenantID, 0, []accessdomain.ResourceTypeDefinition{{Name: "idmagic_mcp_operation"}}, now)
	if err == nil {
		t.Fatal("reserved type was published")
	}
}

//spec:covers REQ-AUTHORIZATION-016, REQ-AUTHORIZATION-002: 段階は上の段階の割当も根拠にし、下の段階の割当は上の段階を許さない。旧い関係は書けず、読まれない。
func TestMcpOperationStagesAccumulate(t *testing.T) {
	h := newBareHarness()
	h.deps.Principals = principalsByID{"agent:reader": true, "agent:writer": true, "agent:admin": true, "agent:legacy": true}
	ctx := context.Background()
	assign := func(agentID, relation string) accessdomain.RelationTuple {
		return accessdomain.RelationTuple{Resource: connection, Relation: relation, Subject: accessdomain.SubjectRef{Type: "agent", ID: agentID}}
	}
	if _, err := accesscontrolusecases.WriteRelationTuples(ctx, h.deps, tenantID, accessinternalports.TupleWrite{Writes: []accessdomain.RelationTuple{
		assign("reader", "use_read"), assign("writer", "use_reversible"), assign("admin", "use_all"),
	}}, now); err != nil {
		t.Fatal(err)
	}
	decide := func(agentID, relation string) bool {
		t.Helper()
		got, err := (accesscontrolusecases.RelationChecker{Deps: h.deps}).CheckRelation(ctx, accessports.RelationCheck{TenantID: tenantID, ResourceType: connection.Type, ResourceID: connection.ID, Relation: relation, Subject: accessports.PrincipalRef{Type: "agent", ID: agentID}})
		if err != nil {
			t.Fatal(err)
		}
		return got.Permitted
	}
	want := map[string]map[string]bool{
		"reader": {"use_read": true, "use_reversible": false, "use_all": false},
		"writer": {"use_read": true, "use_reversible": true, "use_all": false},
		"admin":  {"use_read": true, "use_reversible": true, "use_all": true},
	}
	for agentID, relations := range want {
		for relation, permitted := range relations {
			if got := decide(agentID, relation); got != permitted {
				t.Errorf("%s %s = %v, want %v", agentID, relation, got, permitted)
			}
		}
	}
	for _, relation := range []string{"invoke", "invoke_any_target"} {
		if _, err := accesscontrolusecases.WriteRelationTuples(ctx, h.deps, tenantID, accessinternalports.TupleWrite{Writes: []accessdomain.RelationTuple{assign("legacy", relation)}}, now); err == nil {
			t.Fatalf("the retired relation %s was accepted", relation)
		}
	}
	// 移行しない旧い割当は、保存先に残っていても段階の根拠にならない。
	if _, err := h.deps.Tuples.Write(ctx, tenantID, accessinternalports.TupleWrite{Writes: []accessdomain.RelationTuple{assign("legacy", "invoke")}}); err != nil {
		t.Fatal(err)
	}
	if decide("legacy", "use_read") {
		t.Fatal("a retired invoke assignment was counted")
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
	h := newBareHarness()
	h.deps.Principals = principalsByID{"user:alice": true, "agent:reader": true}
	ctx := context.Background()
	groupAssignment := func(groupID string) accessdomain.RelationTuple {
		return accessdomain.RelationTuple{Resource: connection, Relation: "use_all", Subject: accessdomain.SubjectRef{Type: "group", ID: groupID, Relation: "member"}}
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
		got, err := (accesscontrolusecases.RelationChecker{Deps: h.deps}).CheckRelation(ctx, accessports.RelationCheck{TenantID: tenantID, ResourceType: connection.Type, ResourceID: connection.ID, Relation: "use_read", Subject: subject})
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
	if got, err := (accesscontrolusecases.RelationChecker{Deps: h.deps}).CheckRelation(ctx, accessports.RelationCheck{TenantID: tenantID, ResourceType: connection.Type, ResourceID: connection.ID, Relation: "use_read", Subject: alice}); err == nil || got.Permitted {
		t.Fatalf("a missing membership resolver did not fail closed: %+v err=%v", got, err)
	}
}
