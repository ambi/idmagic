package usecases_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	accessdomain "github.com/ambi/idmagic/backend/accesscontrol/internal/domain"
	accessinternalports "github.com/ambi/idmagic/backend/accesscontrol/internal/ports"
	accesscontrolusecases "github.com/ambi/idmagic/backend/accesscontrol/internal/usecases"
	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"
)

type principalsByID map[string]bool

func (p principalsByID) IsPrincipalActive(_ context.Context, _, principalType, principalID string) (bool, error) {
	return p[principalType+":"+principalID], nil
}

func relationCheck() accessports.RelationCheck {
	return accessports.RelationCheck{
		TenantID: tenantID, ResourceType: connection.Type, ResourceID: connection.ID, Relation: "use_all",
		Subject:       accessports.PrincipalRef{Type: "user", ID: "alice"},
		Actors:        []accessports.PrincipalRef{{Type: "agent", ID: "researcher"}},
		GrantedScopes: []string{"docs:read"}, RequiredScopes: []string{"docs:read"},
	}
}

func relationHarness(t *testing.T) *harness {
	t.Helper()
	h := newBareHarness()
	h.deps.Principals = principalsByID{"user:alice": true, "agent:researcher": true}
	_, err := accesscontrolusecases.WriteRelationTuples(t.Context(), h.deps, tenantID, accessinternalports.TupleWrite{Writes: []accessdomain.RelationTuple{
		{Resource: connection, Relation: "use_all", Subject: accessdomain.SubjectRef{Type: "user", ID: "alice"}},
		{Resource: connection, Relation: "use_all", Subject: accessdomain.SubjectRef{Type: "agent", ID: "researcher"}},
	}}, now)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

//spec:covers REQ-AUTHORIZATION-004: 主体と行為者の論理積、主体の有効性、スコープ
func TestRelationCheckerComposesTheSameRules(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*accessports.RelationCheck)
		active  principalsByID
		permits bool
		reason  string
	}{
		{name: "双方が関係を持つ", permits: true},
		{name: "無効な主体", active: principalsByID{"agent:researcher": true}, reason: "subject_principal_inactive"},
		{name: "無効な行為者", active: principalsByID{"user:alice": true}},
		{name: "関係のない行為者", mutate: func(c *accessports.RelationCheck) {
			c.Actors = []accessports.PrincipalRef{{Type: "agent", ID: "stranger"}}
		}, active: principalsByID{"user:alice": true, "agent:stranger": true}},
		{name: "スコープの不足", mutate: func(c *accessports.RelationCheck) { c.GrantedScopes = nil }},
		{name: "別の資源", mutate: func(c *accessports.RelationCheck) { c.ResourceID = "d2" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := relationHarness(t)
			if tc.active != nil {
				h.deps.Principals = tc.active
			}
			check := relationCheck()
			if tc.mutate != nil {
				tc.mutate(&check)
			}
			decision, err := accesscontrolusecases.RelationChecker{Deps: h.deps}.CheckRelation(context.Background(), check)
			if err != nil {
				t.Fatal(err)
			}
			if decision.Permitted != tc.permits {
				t.Fatalf("decision=%+v, want permitted=%v", decision, tc.permits)
			}
			if tc.reason != "" && !slices.Contains(decision.Reasons, tc.reason) {
				t.Fatalf("reasons=%v, want %s", decision.Reasons, tc.reason)
			}
		})
	}
}

//spec:covers REQ-AUTHORIZATION-005: 組み込みの型でない判定は不許可、ストアの障害はエラー
func TestRelationCheckerFailsClosed(t *testing.T) {
	unsupported := relationCheck()
	unsupported.ResourceType = "document"
	decision, err := accesscontrolusecases.RelationChecker{Deps: relationHarness(t).deps}.CheckRelation(context.Background(), unsupported)
	if err != nil || decision.Permitted || !slices.Contains(decision.Reasons, "operation_assignment_not_supported") {
		t.Fatalf("組み込みの型でない判定: decision=%+v err=%v", decision, err)
	}

	h := relationHarness(t)
	h.deps.Tuples = failingTuples{h.deps.Tuples}
	decision, err = accesscontrolusecases.RelationChecker{Deps: h.deps}.CheckRelation(context.Background(), relationCheck())
	if !errors.Is(err, errStoreDown) || decision.Permitted {
		t.Fatalf("ストアの障害: decision=%+v err=%v", decision, err)
	}
}
