package usecases

import (
	"context"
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

//spec:covers REQ-OAUTH2-083: 接続先の割当から対象別の拒否を迂回せず、対応のない操作や引数を拒否する。変更度のないツールは最も広い段階を求める。
func TestAssignedOperationAccess(t *testing.T) {
	rule := evalRule
	rule.Tool = &oauthdomain.ResourceAccessTool{ID: "operation-" + "read_document", Name: "read_document", DisplayName: "閲覧", ResourceIDArgument: "document_id"}
	deps := ResourceAccessDeps{Servers: evalServer(t, rule), Tokens: evalTokens{result: evalAgentToken()}}
	check := &operationRelations{}
	deps.Relations = check
	in := evalRequest()
	in.ResourceType = "idmagic_mcp_operation"
	in.Relation = "invoke"
	in.ResourceID = "read_document"
	in.OperationParameters = `{"document_id":"d1"}`
	result, err := EvaluateResourceAccess(context.Background(), deps, in, time.Now())
	if err != nil || result.Permitted || len(check.got) != 2 {
		t.Fatalf("target denied: %+v %v checks=%v", result, err, check.got)
	}
	if check.got[0].ResourceID != "rs-1" || check.got[0].Relation != "use_all" || check.got[1].ResourceID != "d1" {
		t.Fatalf("binding=%v", check.got)
	}
	check.targetPermitted = true
	result, err = EvaluateResourceAccess(context.Background(), deps, in, time.Now())
	if err != nil || !result.Permitted {
		t.Fatalf("permit: %+v %v", result, err)
	}
	for _, args := range []string{`{}`, `{"document_id":2}`, `{"document_id":"d1","document_id":"d2"}`} {
		in.OperationParameters = args
		check.got = nil
		result, err = EvaluateResourceAccess(context.Background(), deps, in, time.Now())
		if err != nil || result.Permitted || len(check.got) != 0 {
			t.Fatalf("arguments=%s: %+v %v checks=%v", args, result, err, check.got)
		}
	}
	in = evalRequest()
	check.got = nil
	result, err = EvaluateResourceAccess(context.Background(), deps, in, time.Now())
	if err != nil || result.Permitted || len(check.got) != 0 {
		t.Fatalf("legacy bypass: %+v %v", result, err)
	}
}

//spec:covers REQ-OAUTH2-083: 業務対象の型名から接続準備へ誤分類しない。
func TestToolTargetCannotBecomeProtocolPreparation(t *testing.T) {
	rule := evalRule
	rule.ResourceType = "idmagic_mcp_method"
	rule.Tool = &oauthdomain.ResourceAccessTool{ID: "operation-read", Name: "read_document", DisplayName: "閲覧", ResourceIDArgument: "id"}
	check := &operationRelations{}
	deps := ResourceAccessDeps{Servers: evalServer(t, rule), Tokens: evalTokens{result: evalAgentToken()}, Relations: check}
	in := evalRequest()
	in.ResourceType = "idmagic_mcp_operation"
	in.Relation = "invoke"
	in.ResourceID = "read_document"
	in.OperationParameters = `{"id":"tools/list"}`
	result, err := EvaluateResourceAccess(context.Background(), deps, in, time.Now())
	if err != nil || result.Permitted || len(check.got) != 2 || check.got[1].ResourceType != "idmagic_mcp_method" {
		t.Fatalf("decision=%+v err=%v checks=%v", result, err, check.got)
	}
}

//spec:covers REQ-OAUTH2-083: 組み込みの型のツールは、変更度から選んだ段階の関係で接続先の割当だけを判定し、引数の対象を読まない。
func TestBuiltInToolUsesStageOfImpact(t *testing.T) {
	personal := false
	for changes, relation := range map[string]string{"none": "use_read", "reversible": "use_reversible", "irreversible": "use_all", "": "use_all"} {
		rule := oauthdomain.ResourceAccessRule{ResourceType: "idmagic_mcp_operation", Relation: "invoke", Scopes: []string{"docs:read"}}
		rule.Tool = &oauthdomain.ResourceAccessTool{ID: "op-read", Name: "read_document", DisplayName: "閲覧", ResourceIDArgument: "document_id"}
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
