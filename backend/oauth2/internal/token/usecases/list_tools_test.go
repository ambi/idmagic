package usecases

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
)

// listedToolRelations は読み取りの段階だけを割り当てた主体を表す。fail の関係の判定は失敗する。
type listedToolRelations struct {
	fail string
}

func (r listedToolRelations) CheckRelation(_ context.Context, check accessports.RelationCheck) (accessports.RelationDecision, error) {
	if check.Relation == r.fail && r.fail != "" {
		return accessports.RelationDecision{}, errors.New("assignment storage unavailable")
	}
	allowed := check.Relation == "use_read"
	for _, scope := range check.RequiredScopes {
		allowed = allowed && slices.Contains(check.GrantedScopes, scope)
	}
	return accessports.RelationDecision{Permitted: allowed}, nil
}

//spec:covers REQ-OAUTH2-099: 一覧は割当とスコープだけを使い、引数の必要な承認、条件と回数の依存を呼ばない。
func TestListedToolsUseAssignmentsWithoutExecutingRules(t *testing.T) {
	rules := []oauthdomain.ResourceAccessRule{}
	changes := map[string]string{"write": "irreversible", "read": "none", "other_scope": "none"}
	for _, name := range []string{"write", "read", "other_scope"} {
		rule := evalRule
		personal := false
		rule.Tool = &oauthdomain.ResourceAccessTool{ID: name, Name: name, DisplayName: name, ResourceIDArgument: "document_id", Impact: &oauthdomain.PermissionImpact{Changes: changes[name], PersonalData: &personal}}
		rule.RequiresApprovedOperation = true
		rule.AuthorizationDetailType = "approval"
		if name == "other_scope" {
			rule.Scopes = []string{"other"}
		}
		rules = append(rules, rule)
	}
	deps := ResourceAccessDeps{Servers: evalServer(t, rules...), Tokens: evalTokens{result: evalAgentToken()}, Relations: listedToolRelations{}}
	in := evalRequest()
	in.ResourceType, in.Relation, in.ResourceID = "idmagic_mcp_method", "access", "tools/list"
	result, err := EvaluateResourceAccess(context.Background(), deps, in, time.Now())
	if err != nil || !result.Permitted || !slices.Equal(result.AllowedTools, []string{"read"}) || result.ApprovedOperation != nil || result.TokenExchangeGrant != "" {
		t.Fatalf("list executed rules or returned unassigned tools: %+v %v", result, err)
	}
	deps.Relations = listedToolRelations{fail: "use_read"}
	if _, err := EvaluateResourceAccess(context.Background(), deps, in, time.Now()); err == nil {
		t.Fatal("returned a partial list after an assignment failure")
	}
}
