package usecases

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
)

//spec:covers REQ-OAUTH2-083: ツールは名前で評価し、接続先の段階の割当だけを判定して引数の対象を読まない。名前のないツールと規則のない操作は拒否する。
func TestToolInvocationUsesTheConnectorStage(t *testing.T) {
	relations := &stageRelations{allowed: []string{"use_all"}}
	deps := ResourceAccessDeps{Servers: evalServer(t), Gateways: evalGateway(t, ""), Tokens: evalTokens{result: evalAgentToken()}, Relations: relations}
	in := evalRequest()
	in.ResourceID = "read_document"
	in.OperationParameters = `{"document_id":"salary"}`
	result, err := EvaluateResourceAccess(context.Background(), deps, in, time.Now())
	if err != nil || !result.Permitted || !slices.Equal(relations.got, []string{"use_all"}) {
		t.Fatalf("tool: %+v %v checks=%v", result, err, relations.got)
	}
	for _, name := range []string{"", strings.Repeat("n", 129)} {
		in.ResourceID = name
		relations.got = nil
		result, err = EvaluateResourceAccess(context.Background(), deps, in, time.Now())
		if err != nil || result.Permitted || !slices.Equal(result.Reasons, []string{oauthdomain.ReasonOperationNotRegistered}) || len(relations.got) != 0 {
			t.Fatalf("tool=%q: %+v %v checks=%v", name, result, err, relations.got)
		}
	}
	in = evalRequest()
	in.ResourceType, in.Relation = "document", "viewer"
	relations.got = nil
	result, err = EvaluateResourceAccess(context.Background(), deps, in, time.Now())
	if err != nil || result.Permitted || len(relations.got) != 0 {
		t.Fatalf("an unregistered operation was evaluated: %+v %v", result, err)
	}
}
