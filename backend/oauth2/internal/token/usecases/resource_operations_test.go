package usecases

import (
	"context"
	"slices"
	"testing"
	"time"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
)

type operationRelations struct {
	targetPermitted bool
	got             []accessports.RelationCheck
}

func (r *operationRelations) CheckRelation(_ context.Context, check accessports.RelationCheck) (accessports.RelationDecision, error) {
	r.got = append(r.got, check)
	return accessports.RelationDecision{Permitted: check.ResourceType == "idmagic_mcp_operation" || r.targetPermitted}, nil
}

//spec:covers REQ-OAUTH2-083: ツールの操作は接続先の割当だけで判定し、引数の対象を読まず、対応のない操作を拒否する。
func TestAssignedOperationAccess(t *testing.T) {
	rule := oauthdomain.ResourceAccessRule{ResourceType: "idmagic_mcp_operation", Relation: "invoke", Scopes: []string{"docs:read"}}
	rule.Tool = &oauthdomain.ResourceAccessTool{ID: "operation-" + "read_document", Name: "read_document", DisplayName: "閲覧"}
	deps := ResourceAccessDeps{Servers: evalServer(t, rule), Tokens: evalTokens{result: evalAgentToken()}}
	check := &operationRelations{}
	deps.Relations = check
	in := evalRequest()
	in.ResourceType, in.Relation, in.ResourceID = "idmagic_mcp_operation", "invoke", "read_document"
	in.OperationParameters = `{"document_id":"d1"}`
	result, err := EvaluateResourceAccess(context.Background(), deps, in, time.Now())
	if err != nil || !result.Permitted || len(check.got) != 1 {
		t.Fatalf("assignment: %+v %v checks=%v", result, err, check.got)
	}
	if check.got[0].ResourceID != "rs-1" || check.got[0].Relation != "use_all" {
		t.Fatalf("binding=%v", check.got)
	}
	for _, name := range []string{"delete_document", ""} {
		in.ResourceID = name
		check.got = nil
		result, err = EvaluateResourceAccess(context.Background(), deps, in, time.Now())
		if err != nil || result.Permitted || !slices.Equal(result.Reasons, []string{oauthdomain.ReasonOperationNotRegistered}) || len(check.got) != 0 {
			t.Fatalf("tool=%q: %+v %v checks=%v", name, result, err, check.got)
		}
	}
	in = evalRequest()
	in.ResourceType, in.Relation = "document", "viewer"
	check.got = nil
	result, err = EvaluateResourceAccess(context.Background(), deps, in, time.Now())
	if err != nil || result.Permitted || len(check.got) != 0 {
		t.Fatalf("legacy bypass: %+v %v", result, err)
	}
}

//spec:covers REQ-OAUTH2-083: 組み込みの型のツールは、変更度から選んだ段階の関係で接続先の割当だけを判定し、引数の対象を読まない。
func TestBuiltInToolUsesStageOfImpact(t *testing.T) {
	personal := false
	for changes, relation := range map[string]string{"none": "use_read", "reversible": "use_reversible", "irreversible": "use_all", "": "use_all"} {
		rule := oauthdomain.ResourceAccessRule{ResourceType: "idmagic_mcp_operation", Relation: "invoke", Scopes: []string{"docs:read"}}
		rule.Tool = &oauthdomain.ResourceAccessTool{ID: "op-read", Name: "read_document", DisplayName: "閲覧"}
		if changes != "" {
			rule.Tool.Impact = &oauthdomain.PermissionImpact{Changes: changes, PersonalData: &personal}
		}
		check := &operationRelations{}
		deps := ResourceAccessDeps{Servers: evalServer(t, rule), Tokens: evalTokens{result: evalAgentToken()}, Relations: check}
		in := evalRequest()
		in.ResourceType, in.Relation, in.ResourceID = "idmagic_mcp_operation", "invoke", "read_document"
		in.OperationParameters = `{"document_id":"salary"}`
		result, err := EvaluateResourceAccess(context.Background(), deps, in, time.Now())
		if err != nil || !result.Permitted || len(check.got) != 1 {
			t.Fatalf("changes=%q: %+v %v checks=%v", changes, result, err, check.got)
		}
		if got := check.got[0]; got.ResourceID != "rs-1" || got.Relation != relation {
			t.Fatalf("changes=%q checked %s#%s, want rs-1#%s", changes, got.ResourceID, got.Relation, relation)
		}
	}
}
