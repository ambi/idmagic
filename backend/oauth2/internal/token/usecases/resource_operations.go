package usecases

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	oauthusecases "github.com/ambi/idmagic/backend/oauth2/internal/usecases"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
	"github.com/ambi/idmagic/backend/shared/spec"
)

// reasonInsufficientScope は、トークンがツールの求めるスコープを持たないことを表す (REQ-OAUTH2-083)。
const reasonInsufficientScope = "insufficient_scope"

// reasonOperationAssignmentRequired は、接続の準備に使える割当がないことを表す (REQ-OAUTH2-083)。
const reasonOperationAssignmentRequired = "operation_assignment_required"

// preparationMethods は接続の準備として評価する MCP の方法である (REQ-OAUTH2-083)。
var preparationMethods = []string{"server/discover", "initialize", "notifications/initialized", "ping", "tools/list"}

type resourceOperation struct {
	Registered  bool
	Preparation bool
	// Tool はツールの呼び出しでだけ真で、ResourceID がツール名である。
	Tool bool
}

// resolveResourceOperation は評価する操作を決める。組み込みの型のほかは、あるリソースサーバーから別の資源の関係を
// 探索させないために、登録のない操作として扱う (REQ-OAUTH2-062)。
func resolveResourceOperation(in ResourceAccessRequest) resourceOperation {
	switch {
	case in.ResourceType == spec.ResourceTypeMcpMethod && in.Relation == "access":
		return resourceOperation{Registered: slices.Contains(preparationMethods, in.ResourceID), Preparation: true}
	case in.ResourceType == spec.ResourceTypeMcpOperation && in.Relation == spec.RelationMcpInvoke:
		// ツールの集合は Gateway の規則にあり、IdMagic は名前の形だけを確かめる (REQ-OAUTH2-083)。
		valid := in.ResourceID != "" && utf8.RuneCountInString(in.ResourceID) <= rules.MaxToolNameChars
		return resourceOperation{Registered: valid, Tool: true}
	}
	return resourceOperation{}
}

// checkToolScopes は、server に求めるスコープをトークンがすべて持つことと、その現在の割当を判定し、不許可の理由を
// 返す。空文字列は許可を表す (REQ-OAUTH2-083)。required が空なら、ツールの必要なスコープが決まっていない。
func checkToolScopes(ctx context.Context, checker accessports.RelationChecker, server *oauthdomain.McpResourceServer, required []string, subject accessports.PrincipalRef, actors []accessports.PrincipalRef, granted []string) (string, error) {
	if len(required) == 0 {
		_, reason, err := preparationScopes(ctx, checker, server, subject, actors, granted)
		return reason, err
	}
	if !holdsAll(granted, required) {
		return reasonInsufficientScope, nil
	}
	held, _, err := oauthusecases.AssignedScopes(ctx, checker, server, subject, actors, required)
	if err != nil {
		return "", err
	}
	if !holdsAll(held, required) {
		return reasonOperationAssignmentRequired, nil
	}
	return "", nil
}

func holdsAll(granted, required []string) bool {
	return !slices.ContainsFunc(required, func(scope string) bool { return !slices.Contains(granted, scope) })
}

// preparationScopes は、トークンのスコープのうち server に登録され、現在の割当が許すものを返す (REQ-OAUTH2-099)。
// トークンが登録のスコープを一つも持たなければ insufficient_scope、割当が一つも許さなければ
// operation_assignment_required を返す。割当の確認を完了できなければ、部分的なスコープを返さず誤りを返す。
func preparationScopes(ctx context.Context, checker accessports.RelationChecker, server *oauthdomain.McpResourceServer, subject accessports.PrincipalRef, actors []accessports.PrincipalRef, granted []string) (string, string, error) {
	if !server.HoldsAnyScope(granted) {
		return "", reasonInsufficientScope, nil
	}
	held, assigned, err := oauthusecases.AssignedScopes(ctx, checker, server, subject, actors, granted)
	if err != nil {
		return "", "", err
	}
	if !assigned {
		return "", reasonOperationAssignmentRequired, nil
	}
	return strings.Join(held, " "), "", nil
}
