package usecases

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
	"github.com/ambi/idmagic/backend/shared/spec"
)

// reasonInsufficientScope は、トークンがツールの変更度の求める段階のスコープを持たないことを表す (REQ-OAUTH2-083)。
const reasonInsufficientScope = "insufficient_scope"

// reasonOperationAssignmentRequired は、接続の準備に使える割当がないことを表す (REQ-OAUTH2-083)。
const reasonOperationAssignmentRequired = "operation_assignment_required"

// preparationMethods は接続の準備として評価する MCP の方法である (REQ-OAUTH2-083)。
var preparationMethods = []string{"server/discover", "initialize", "notifications/initialized", "ping", "tools/list"}

type resourceOperation struct {
	Rule        oauthdomain.ResourceAccessRule
	Registered  bool
	Preparation bool
	// Tool はツールの呼び出しでだけ真で、ResourceID がツール名である。
	Tool bool
}

func resolveResourceOperation(server *oauthdomain.McpResourceServer, in ResourceAccessRequest) resourceOperation {
	switch {
	case in.ResourceType == spec.ResourceTypeMcpMethod && in.Relation == "access":
		return resourceOperation{Registered: slices.Contains(preparationMethods, in.ResourceID), Preparation: true}
	case in.ResourceType == spec.ResourceTypeMcpOperation && in.Relation == spec.RelationMcpInvoke:
		// ツールの集合は Gateway の規則にあり、IdMagic は名前の形だけを確かめる (REQ-OAUTH2-083)。
		valid := in.ResourceID != "" && utf8.RuneCountInString(in.ResourceID) <= rules.MaxToolNameChars
		return resourceOperation{Registered: valid, Tool: true}
	}
	rule, ok := server.RuleFor(in.ResourceType, in.Relation)
	return resourceOperation{Rule: rule, Registered: ok}
}

func operationPermission(ctx context.Context, deps ResourceAccessDeps, server *oauthdomain.McpResourceServer, operation resourceOperation, in ResourceAccessRequest, subject accessports.PrincipalRef, actors []accessports.PrincipalRef, scopes []string) (accessports.RelationDecision, error) {
	if operation.Tool {
		return checkToolStage(ctx, deps.Relations, server, string(in.ToolImpact), subject, actors, scopes)
	}
	for _, required := range operation.Rule.Scopes {
		if !slices.Contains(scopes, required) {
			return accessports.RelationDecision{Reasons: []string{"scope_subset_of_client_scope"}}, nil
		}
	}
	return accessports.RelationDecision{Permitted: true}, nil
}

// checkToolStage は、ツールの変更度が求める段階のスコープをトークンが持つことと、その段階の現在の割当を判定する
// (REQ-OAUTH2-083)。スコープがなければ割当を読まない。
func checkToolStage(ctx context.Context, checker accessports.RelationChecker, server *oauthdomain.McpResourceServer, impact string, subject accessports.PrincipalRef, actors []accessports.PrincipalRef, scopes []string) (accessports.RelationDecision, error) {
	if !spec.McpScopeHolds(scopes, spec.McpRequiredScope(impact)) {
		return accessports.RelationDecision{Reasons: []string{reasonInsufficientScope}}, nil
	}
	return checkStageRelation(ctx, checker, server, spec.McpStageRelationForImpact(impact), subject, actors, scopes)
}

func checkStageRelation(ctx context.Context, checker accessports.RelationChecker, server *oauthdomain.McpResourceServer, relation string, subject accessports.PrincipalRef, actors []accessports.PrincipalRef, scopes []string) (accessports.RelationDecision, error) {
	if checker == nil {
		return accessports.RelationDecision{}, ErrResourceAccessNotConfigured
	}
	return checker.CheckRelation(ctx, accessports.RelationCheck{
		TenantID: server.TenantID, ResourceType: spec.ResourceTypeMcpOperation, ResourceID: server.ID, Relation: relation,
		Subject: subject, Actors: actors, GrantedScopes: scopes,
	})
}

// preparationScopes は、トークンの段階のスコープのうち現在の割当が満たすものを残したスコープを返す (REQ-OAUTH2-099)。
// 段階のスコープがなければ insufficient_scope、どの段階の割当もなければ operation_assignment_required を返す。
// 割当の確認を完了できなければ、部分的なスコープを返さず誤りを返す。
func preparationScopes(ctx context.Context, checker accessports.RelationChecker, server *oauthdomain.McpResourceServer, subject accessports.PrincipalRef, actors []accessports.PrincipalRef, scopes []string) (string, string, error) {
	held := slices.DeleteFunc(slices.Clone(scopes), func(scope string) bool { return !spec.IsMcpTierScope(scope) })
	if len(held) == 0 {
		return "", reasonInsufficientScope, nil
	}
	satisfied := map[string]bool{}
	for i, tier := range spec.McpTierScopes {
		if !slices.Contains(held, tier) {
			continue
		}
		decision, err := checkStageRelation(ctx, checker, server, spec.McpStageRelations[i], subject, actors, scopes)
		if err != nil {
			return "", "", err
		}
		satisfied[tier] = decision.Permitted
	}
	out := make([]string, 0, len(scopes))
	granted := false
	for _, scope := range scopes {
		if spec.IsMcpTierScope(scope) {
			if !satisfied[scope] {
				continue
			}
			granted = true
		}
		out = append(out, scope)
	}
	if !granted {
		return "", reasonOperationAssignmentRequired, nil
	}
	return strings.Join(out, " "), "", nil
}
