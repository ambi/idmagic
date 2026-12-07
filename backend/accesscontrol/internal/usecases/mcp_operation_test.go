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

//spec:covers REQ-AUTHORIZATION-016: モデルを発行せず、割当と全行為者、現在の状態、scopeを合成する
func TestMcpOperationWithoutPublishedModel(t *testing.T) {
	h := newBareHarness()
	h.deps.Principals = principalsByID{"agent:reader": true, "agent:parent": true}
	tuple := accessdomain.RelationTuple{Resource: accessdomain.ObjectRef{Type: "idmagic_mcp_operation", ID: "server-a/read_document"}, Relation: "invoke", Subject: accessdomain.SubjectRef{Type: "agent", ID: "reader"}}
	parent := tuple
	parent.Subject.ID = "parent"
	_, err := accesscontrolusecases.WriteRelationTuples(context.Background(), h.deps, tenantID, accessinternalports.TupleWrite{Writes: []accessdomain.RelationTuple{tuple, parent}}, now)
	if err != nil {
		t.Fatal(err)
	}
	check := accessports.RelationCheck{TenantID: tenantID, ResourceType: "idmagic_mcp_operation", ResourceID: "server-a/read_document", Relation: "invoke", Subject: accessports.PrincipalRef{Type: "agent", ID: "reader"}, Actors: []accessports.PrincipalRef{{Type: "agent", ID: "parent"}}, GrantedScopes: []string{"docs:read"}, RequiredScopes: []string{"docs:read"}}
	assertDecision := func(want bool) {
		t.Helper()
		got, err := (accesscontrolusecases.RelationChecker{Deps: h.deps}).CheckRelation(context.Background(), check)
		if err != nil || got.Permitted != want {
			t.Fatalf("decision=%+v err=%v want=%v", got, err, want)
		}
	}
	assertDecision(true)
	check.ResourceID = "server-b/read_document"
	assertDecision(false)
	check.ResourceID = "server-a/read_document"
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

//spec:covers REQ-AUTHORIZATION-017: 対象の範囲は利用者のモデルなしに組み込みの型へ書け、全対象と指定した対象を区別して判定する。
func TestMcpOperationTargetRangeWithoutPublishedModel(t *testing.T) {
	h := newBareHarness()
	h.deps.Principals = principalsByID{"agent:reader": true}
	subject := accessdomain.SubjectRef{Type: "agent", ID: "reader"}
	anyTarget := accessdomain.RelationTuple{Resource: accessdomain.ObjectRef{Type: "idmagic_mcp_operation", ID: "server-a/op-read"}, Relation: "invoke_any_target", Subject: subject}
	oneTarget := accessdomain.RelationTuple{Resource: accessdomain.ObjectRef{Type: "idmagic_mcp_operation", ID: "server-a/op-read/handbook"}, Relation: "invoke", Subject: subject}
	if _, err := accesscontrolusecases.WriteRelationTuples(context.Background(), h.deps, tenantID, accessinternalports.TupleWrite{Writes: []accessdomain.RelationTuple{anyTarget, oneTarget}}, now); err != nil {
		t.Fatal(err)
	}
	decide := func(resourceID, relation string) bool {
		t.Helper()
		got, err := (accesscontrolusecases.RelationChecker{Deps: h.deps}).CheckRelation(context.Background(), accessports.RelationCheck{TenantID: tenantID, ResourceType: "idmagic_mcp_operation", ResourceID: resourceID, Relation: relation, Subject: accessports.PrincipalRef{Type: "agent", ID: "reader"}})
		if err != nil {
			t.Fatal(err)
		}
		return got.Permitted
	}
	if !decide("server-a/op-read", "invoke_any_target") || !decide("server-a/op-read/handbook", "invoke") {
		t.Fatal("written ranges were not permitted")
	}
	if decide("server-a/op-read/salary", "invoke") || decide("server-a/op-read", "invoke") {
		t.Fatal("a range permitted an unassigned target or the operation itself")
	}
	if _, err := accesscontrolusecases.WriteRelationTuples(context.Background(), h.deps, tenantID, accessinternalports.TupleWrite{Writes: []accessdomain.RelationTuple{{Resource: anyTarget.Resource, Relation: "owner", Subject: subject}}}, now); err == nil {
		t.Fatal("an undeclared relation on the reserved type was accepted")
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

//spec:covers REQ-AUTHORIZATION-016: Group への割当は判定のたびに IdManagement の現在の所属で解決し、タプルの成員と Agent を数えず、解決の失敗を拒否にする。
func TestMcpOperationGroupAssignmentUsesCurrentMembership(t *testing.T) {
	h := newBareHarness()
	h.deps.Principals = principalsByID{"user:alice": true, "agent:reader": true}
	ctx := context.Background()
	operation := accessdomain.ObjectRef{Type: "idmagic_mcp_operation", ID: "server-a/op-read"}
	groupAssignment := func(groupID string) accessdomain.RelationTuple {
		return accessdomain.RelationTuple{Resource: operation, Relation: "invoke", Subject: accessdomain.SubjectRef{Type: "group", ID: groupID, Relation: "member"}}
	}
	if _, err := accesscontrolusecases.WriteRelationTuples(ctx, h.deps, tenantID, accessinternalports.TupleWrite{Writes: []accessdomain.RelationTuple{groupAssignment("eng")}}, now); err != nil {
		t.Fatalf("group#member was not accepted on the reserved type: %v", err)
	}
	// 管理者が汎用の書き込みで作れる成員のタプルは、IdManagement の所属の代わりにならない。
	if _, err := h.deps.Tuples.Write(ctx, tenantID, accessinternalports.TupleWrite{Writes: []accessdomain.RelationTuple{
		groupAssignment("sales"),
		{Resource: accessdomain.ObjectRef{Type: "group", ID: "sales"}, Relation: "member", Subject: accessdomain.SubjectRef{Type: "user", ID: "alice"}},
	}}); err != nil {
		t.Fatal(err)
	}
	decide := func(subject accessports.PrincipalRef, groups groupsByPrincipal) (bool, error) {
		t.Helper()
		h.deps.Groups = groups
		got, err := (accesscontrolusecases.RelationChecker{Deps: h.deps}).CheckRelation(ctx, accessports.RelationCheck{TenantID: tenantID, ResourceType: operation.Type, ResourceID: operation.ID, Relation: "invoke", Subject: subject})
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
	if permitted, err := decide(agent, groupsByPrincipal{groups: map[string][]string{"agent:reader": {"eng"}}}); err != nil || permitted {
		t.Fatalf("an agent was treated as a group member: permitted=%v err=%v", permitted, err)
	}
	if permitted, err := decide(alice, groupsByPrincipal{err: errors.New("directory unavailable")}); err == nil || permitted {
		t.Fatalf("an unresolved membership did not fail closed: permitted=%v err=%v", permitted, err)
	}
	h.deps.Groups = nil
	if got, err := (accesscontrolusecases.RelationChecker{Deps: h.deps}).CheckRelation(ctx, accessports.RelationCheck{TenantID: tenantID, ResourceType: operation.Type, ResourceID: operation.ID, Relation: "invoke", Subject: alice}); err == nil || got.Permitted {
		t.Fatalf("a missing membership resolver did not fail closed: %+v err=%v", got, err)
	}
}
