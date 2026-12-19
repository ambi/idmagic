package usecases

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
)

// stageRelations は allowed の段階の関係だけを割り当てた主体を表す。fail の関係の判定は失敗する。
type stageRelations struct {
	allowed []string
	fail    string
	got     []string
}

func (r *stageRelations) CheckRelation(_ context.Context, check accessports.RelationCheck) (accessports.RelationDecision, error) {
	r.got = append(r.got, check.Relation)
	if check.Relation == r.fail && r.fail != "" {
		return accessports.RelationDecision{}, errors.New("assignment storage unavailable")
	}
	return accessports.RelationDecision{Permitted: slices.Contains(r.allowed, check.Relation)}, nil
}

func preparationRequest(method string) ResourceAccessRequest {
	in := evalRequest()
	in.ResourceType, in.Relation, in.ResourceID = "idmagic_mcp_method", "access", method
	return in
}

//spec:covers REQ-OAUTH2-099: 一覧の評価は、トークンの段階のスコープのうち現在の割当が満たすものだけを、ほかのスコープとともに返す。
func TestPreparationReturnsTheTiersTheAssignmentSatisfies(t *testing.T) {
	token := evalAgentToken()
	token.Scope = "docs:read mcp.read mcp.write"
	relations := &stageRelations{allowed: []string{"use_read"}}
	deps := ResourceAccessDeps{Servers: evalServer(t), Gateways: evalGateway(t, ""), Tokens: evalTokens{result: token}, Relations: relations}
	result, err := EvaluateResourceAccess(context.Background(), deps, preparationRequest("tools/list"), time.Now())
	if err != nil || !result.Permitted || result.Scope != "docs:read mcp.read" || result.ApprovedOperation != nil || result.TokenExchangeGrant != "" {
		t.Fatalf("result = %+v %v", result, err)
	}
	if !slices.Equal(relations.got, []string{"use_read", "use_reversible"}) {
		t.Fatalf("checked relations = %v", relations.got)
	}
}

//spec:covers REQ-OAUTH2-083: 接続の準備は段階のスコープを求め、なければ insufficient_scope、割当がなければ operation_assignment_required で拒否する。
func TestPreparationRequiresATierAndAnAssignment(t *testing.T) {
	for _, tc := range []struct {
		name, scope string
		allowed     []string
		reason      string
	}{
		{"段階のスコープがない", "docs:read", []string{"use_read"}, "insufficient_scope"},
		{"割当がない", "docs:read mcp.destructive", nil, "operation_assignment_required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token := evalAgentToken()
			token.Scope = tc.scope
			relations := &stageRelations{allowed: tc.allowed}
			deps := ResourceAccessDeps{Servers: evalServer(t), Gateways: evalGateway(t, ""), Tokens: evalTokens{result: token}, Relations: relations}
			result, err := EvaluateResourceAccess(context.Background(), deps, preparationRequest("initialize"), time.Now())
			if err != nil || result.Permitted || !slices.Equal(result.Reasons, []string{tc.reason}) || result.Scope != "" {
				t.Fatalf("result = %+v %v", result, err)
			}
		})
	}
}

//spec:covers REQ-OAUTH2-099: 割当の確認を完了できなければ、部分的なスコープを返さず評価不能にする。
func TestPreparationFailsClosedOnAssignmentFailure(t *testing.T) {
	token := evalAgentToken()
	token.Scope = "mcp.read mcp.write"
	deps := ResourceAccessDeps{Servers: evalServer(t), Gateways: evalGateway(t, ""), Tokens: evalTokens{result: token}, Relations: &stageRelations{allowed: []string{"use_read"}, fail: "use_reversible"}}
	if result, err := EvaluateResourceAccess(context.Background(), deps, preparationRequest("tools/list"), time.Now()); err == nil || result.Permitted {
		t.Fatalf("returned a partial scope after an assignment failure: %+v", result)
	}
}

//spec:covers REQ-OAUTH2-083: ツールは申告した変更度の段階のスコープを求め、なければ割当を読まずに insufficient_scope で拒否する。上位の段階は下位を満たす。
func TestToolRequiresTheTierOfTheDeclaredImpact(t *testing.T) {
	for _, tc := range []struct {
		name, scope, impact, relation string
		permitted                     bool
	}{
		{"読み取りのツールを読み取りで", "mcp.read", "none", "use_read", true},
		{"読み取りのツールを上位の段階で", "mcp.destructive", "none", "use_read", true},
		{"取り消せる変更を読み取りで", "mcp.read", "reversible", "", false},
		{"申告のないツールを書き込みで", "mcp.write", "", "", false},
		{"申告のないツールをすべての段階で", "mcp.destructive", "", "use_all", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token := evalAgentToken()
			token.Scope = tc.scope
			relations := &stageRelations{allowed: []string{"use_read", "use_reversible", "use_all"}}
			deps := ResourceAccessDeps{Servers: evalServer(t), Gateways: evalGateway(t, ""), Tokens: evalTokens{result: token}, Relations: relations}
			in := evalRequest()
			in.ToolImpact = rules.Impact(tc.impact)
			result, err := EvaluateResourceAccess(context.Background(), deps, in, time.Now())
			if err != nil || result.Permitted != tc.permitted {
				t.Fatalf("result = %+v %v", result, err)
			}
			if !tc.permitted && (!slices.Equal(result.Reasons, []string{"insufficient_scope"}) || len(relations.got) != 0) {
				t.Fatalf("reasons=%v checked=%v, want insufficient_scope without reading assignments", result.Reasons, relations.got)
			}
			if tc.permitted && !slices.Equal(relations.got, []string{tc.relation}) {
				t.Fatalf("checked %v, want %s", relations.got, tc.relation)
			}
		})
	}
}

//spec:covers REQ-OAUTH2-083: tool_impact が三つの値のどれでもないか、ツールの呼び出し以外に添えられた場合、評価しない。
func TestToolImpactMustBeValidAndOnInvoke(t *testing.T) {
	deps := ResourceAccessDeps{Servers: evalServer(t), Gateways: evalGateway(t, ""), Tokens: evalTokens{result: evalAgentToken()}, Relations: &stageRelations{}}
	invalid := evalRequest()
	invalid.ToolImpact = "destructive"
	misplaced := preparationRequest("tools/list")
	misplaced.ToolImpact = "none"
	for name, in := range map[string]ResourceAccessRequest{"未知の値": invalid, "準備に添えた": misplaced} {
		if _, err := EvaluateResourceAccess(context.Background(), deps, in, time.Now()); !errors.Is(err, ErrInvalidToolImpact) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
