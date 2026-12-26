package usecases

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"
)

// scopedRelations は allowed のスコープだけを割り当てた主体を表す。「すべて」の判定は空のスコープで受ける。
// fail のスコープの判定は失敗する。
type scopedRelations struct {
	allowed []string
	fail    string
	got     []string
}

func (r *scopedRelations) CheckRelation(_ context.Context, check accessports.RelationCheck) (accessports.RelationDecision, error) {
	r.got = append(r.got, check.Scope)
	if check.Scope == r.fail && r.fail != "" {
		return accessports.RelationDecision{}, errors.New("assignment storage unavailable")
	}
	return accessports.RelationDecision{Permitted: slices.Contains(r.allowed, check.Scope)}, nil
}

func preparationRequest(method string) ResourceAccessRequest {
	in := evalRequest()
	in.ResourceType, in.Relation, in.ResourceID = "idmagic_mcp_method", "access", method
	return in
}

func scopedDeps(t *testing.T, scope string, relations accessports.RelationChecker) ResourceAccessDeps {
	t.Helper()
	token := evalAgentToken()
	token.Scope = scope
	return ResourceAccessDeps{Servers: evalServer(t), Gateways: evalGateway(t, ""), Tokens: evalTokens{result: token}, Relations: relations}
}

//spec:covers REQ-OAUTH2-099: 一覧の評価は、トークンのスコープのうち、登録にあり現在の割当が許すものだけを返す。
func TestPreparationReturnsTheScopesTheAssignmentAllows(t *testing.T) {
	relations := &scopedRelations{allowed: []string{"docs:read"}}
	result, err := EvaluateResourceAccess(context.Background(), scopedDeps(t, "openid docs:read docs:write", relations), preparationRequest("tools/list"), time.Now())
	if err != nil || !result.Permitted || result.Scope != "docs:read" || result.ApprovedOperation != nil {
		t.Fatalf("result = %+v %v", result, err)
	}
}

//spec:covers REQ-OAUTH2-083: 接続の準備は登録のスコープのどれかを求め、なければ insufficient_scope、割当がなければ operation_assignment_required で拒否する。
func TestPreparationRequiresAScopeAndAnAssignment(t *testing.T) {
	for _, tc := range []struct {
		name, scope string
		allowed     []string
		reason      string
	}{
		{"登録のスコープがない", "openid", []string{""}, "insufficient_scope"},
		{"割当がない", "docs:read docs:write", nil, "operation_assignment_required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			deps := scopedDeps(t, tc.scope, &scopedRelations{allowed: tc.allowed})
			result, err := EvaluateResourceAccess(context.Background(), deps, preparationRequest("initialize"), time.Now())
			if err != nil || result.Permitted || !slices.Equal(result.Reasons, []string{tc.reason}) || result.Scope != "" {
				t.Fatalf("result = %+v %v", result, err)
			}
		})
	}
}

//spec:covers REQ-OAUTH2-099: 割当の確認を完了できなければ、部分的なスコープを返さず評価不能にする。
func TestPreparationFailsClosedOnAssignmentFailure(t *testing.T) {
	deps := scopedDeps(t, "docs:read docs:write", &scopedRelations{allowed: []string{"docs:read"}, fail: "docs:write"})
	if result, err := EvaluateResourceAccess(context.Background(), deps, preparationRequest("tools/list"), time.Now()); err == nil || result.Permitted {
		t.Fatalf("returned a partial scope after an assignment failure: %+v", result)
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
			in := evalRequest()
			in.RequiredScopes = tc.required
			result, err := EvaluateResourceAccess(context.Background(), scopedDeps(t, tc.scope, relations), in, time.Now())
			if err != nil || result.Permitted != (tc.reason == "") {
				t.Fatalf("result = %+v %v", result, err)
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
