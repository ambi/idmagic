package usecases

import (
	"context"
	"slices"
	"unicode/utf8"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthusecases "github.com/ambi/idmagic/backend/oauth2/internal/usecases"
	"github.com/ambi/idmagic/backend/shared/spec"
)

// reasonInsufficientScope は、トークンがツールの求めるスコープを持たないことを表す (REQ-OAUTH2-083)。
const reasonInsufficientScope = "insufficient_scope"

// reasonOperationAssignmentRequired は、操作に使える割当がないことを表す (REQ-OAUTH2-083)。
const reasonOperationAssignmentRequired = "operation_assignment_required"

// MaxRequiredScopes は、承認の API が一つの操作に受け付ける必要なスコープの数である。
const MaxRequiredScopes = 100

// maxToolNameChars は、操作として受け付けるツール名のコードポイント数の上限である。
const maxToolNameChars = 128

// registeredOperation は評価できる操作かを返す。組み込みの型のほかは、あるリソースサーバーから別の資源の関係を
// 探索させないために、登録のない操作として扱う (REQ-OAUTH2-062)。
func registeredOperation(in ResourceAccessRequest) bool {
	// ツールの集合は MCP サーバーの側にあり、IdMagic は名前の形だけを確かめる (REQ-OAUTH2-083)。
	return in.ResourceType == spec.ResourceTypeMcpOperation && in.Relation == spec.RelationMcpInvoke &&
		in.ResourceID != "" && utf8.RuneCountInString(in.ResourceID) <= maxToolNameChars
}

// checkToolScopes は、server に求めるスコープをトークンがすべて持つことと、その現在の割当を判定し、不許可の理由を
// 返す。空文字列は許可を表す (REQ-OAUTH2-083)。required が空なら、登録のすべてのスコープを求める。
func checkToolScopes(ctx context.Context, checker accessports.RelationChecker, server *oauthdomain.McpResourceServer, required []string, subject accessports.PrincipalRef, actors []accessports.PrincipalRef, granted []string) (string, error) {
	if len(required) == 0 {
		required = server.Scopes
	}
	if !holdsAll(granted, required) {
		return reasonInsufficientScope, nil
	}
	held, assigned, err := oauthusecases.AssignedScopes(ctx, checker, server, subject, actors, required)
	if err != nil {
		return "", err
	}
	if !assigned || !holdsAll(held, required) {
		return reasonOperationAssignmentRequired, nil
	}
	return "", nil
}

func holdsAll(granted, required []string) bool {
	return !slices.ContainsFunc(required, func(scope string) bool { return !slices.Contains(granted, scope) })
}
