package usecases

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	accessports "github.com/ambi/idmagic/idmagic/accesscontrol/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
)

// scopedRelations は allowed のスコープだけを割り当てた主体を表す。「すべて」の判定は空のスコープで受ける。
type scopedRelations struct {
	allowed []string
	got     []string
}

func (r *scopedRelations) CheckRelation(_ context.Context, check accessports.RelationCheck) (accessports.RelationDecision, error) {
	r.got = append(r.got, check.Scope)
	return accessports.RelationDecision{Permitted: slices.Contains(r.allowed, check.Scope)}, nil
}

// scopedApproval は、承認済みの操作を、scope を持つトークンと relations の割当で評価する。
func scopedApproval(t *testing.T, scope string, relations accessports.RelationChecker, change func(*ResourceAccessRequest)) ResourceAccessDecision {
	t.Helper()
	now := time.Now().UTC()
	token := approvedToken()
	token.Scope = scope
	in := approvedRequest("k", `{"amount":100}`)
	if change != nil {
		change(&in)
	}
	result, err := EvaluateResourceAccess(evalTenantContext(), ResourceAccessDeps{
		Servers: evalServer(t), Tokens: evalTokens{result: token}, Relations: relations, Approvals: approvedStore(t, now),
	}, in, now)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

//spec:covers REQ-OAUTH2-083: ツールは名前で評価し、接続先の利用割当だけを判定して引数の対象を読まない。名前のないツールと登録のない操作は拒否する。
func TestToolInvocationUsesTheServerAssignment(t *testing.T) {
	relations := &scopedRelations{allowed: []string{""}}
	if result := scopedApproval(t, "docs:read docs:write", relations, nil); !result.Permitted || !slices.Equal(relations.got, []string{""}) {
		t.Fatalf("tool: %+v checks=%v", result, relations.got)
	}
	for _, name := range []string{"", strings.Repeat("n", 129)} {
		relations.got = nil
		result := scopedApproval(t, "docs:read docs:write", relations, func(in *ResourceAccessRequest) { in.ResourceID = name })
		if result.Permitted || !slices.Equal(result.Reasons, []string{oauthdomain.ReasonOperationNotRegistered}) || len(relations.got) != 0 {
			t.Fatalf("tool=%q: %+v checks=%v", name, result, relations.got)
		}
	}
	relations.got = nil
	result := scopedApproval(t, "docs:read docs:write", relations, func(in *ResourceAccessRequest) { in.ResourceType, in.Relation = "document", "viewer" })
	if result.Permitted || len(relations.got) != 0 {
		t.Fatalf("an unregistered operation was evaluated: %+v", result)
	}
}

//spec:covers REQ-OAUTH2-083: ツールは申告したスコープを、申告がなければ登録のすべてのスコープを求める。トークンになければ割当を読まずに insufficient_scope で、割当になければ operation_assignment_required で拒否する。
func TestToolRequiresTheDeclaredOrEveryRegisteredScope(t *testing.T) {
	everything := []string{""}
	for _, tc := range []struct {
		name, scope string
		required    []string
		allowed     []string
		reason      string
	}{
		{"申告したスコープを持つ", "docs:read", []string{"docs:read"}, []string{"docs:read"}, ""},
		{"申告したスコープがない", "docs:read", []string{"docs:write"}, everything, "insufficient_scope"},
		{"申告がなく一部だけを持つ", "docs:read", nil, everything, "insufficient_scope"},
		{"申告がなくすべてを持つ", "docs:read docs:write", nil, everything, ""},
		{"割当を狭めた後のトークン", "docs:read docs:write", []string{"docs:write"}, []string{"docs:read"}, "operation_assignment_required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			relations := &scopedRelations{allowed: tc.allowed}
			result := scopedApproval(t, tc.scope, relations, func(in *ResourceAccessRequest) { in.RequiredScopes = tc.required })
			if result.Permitted != (tc.reason == "") {
				t.Fatalf("result = %+v", result)
			}
			if tc.reason != "" && !slices.Equal(result.Reasons, []string{tc.reason}) {
				t.Fatalf("reasons = %v, want %s", result.Reasons, tc.reason)
			}
			if tc.reason == "insufficient_scope" && len(relations.got) != 0 {
				t.Fatalf("read assignments %v before refusing the token", relations.got)
			}
		})
	}
}
