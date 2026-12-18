package usecases

import (
	"context"
	"slices"

	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	"github.com/ambi/idmagic/backend/shared/spec"
)

const mcpMethodResourceType = "idmagic_mcp_method"

type resourceOperation struct {
	Rule        oauthdomain.ResourceAccessRule
	Registered  bool
	Preparation bool
}

func resolveResourceOperation(server *oauthdomain.McpResourceServer, in ResourceAccessRequest) resourceOperation {
	if in.ResourceType == mcpMethodResourceType && in.Relation == "access" {
		registered := slices.Contains([]string{"server/discover", "initialize", "notifications/initialized", "ping", "tools/list"}, in.ResourceID) && slices.ContainsFunc(server.AccessRules, func(r oauthdomain.ResourceAccessRule) bool { return r.Tool != nil })
		return resourceOperation{Registered: registered, Preparation: true}
	}
	if in.ResourceType != spec.ResourceTypeMcpOperation || in.Relation != spec.RelationMcpInvoke {
		rule, ok := server.RuleFor(in.ResourceType, in.Relation)
		return resourceOperation{Rule: rule, Registered: ok}
	}
	rule, ok := server.ToolRuleFor(in.ResourceID)
	if !ok {
		return resourceOperation{}
	}
	// ツールは接続先の割当の段階だけで判定し、引数の対象を読まない (REQ-OAUTH2-083)。
	return resourceOperation{Rule: rule, Registered: rule.Tool.ID != ""}
}

func operationPermission(ctx context.Context, deps ResourceAccessDeps, server *oauthdomain.McpResourceServer, operation resourceOperation, subject accessports.PrincipalRef, actors []accessports.PrincipalRef, scopes []string) (accessports.RelationDecision, error) {
	rule := operation.Rule
	if rule.Tool != nil {
		return checkToolAssignment(ctx, deps.Relations, server, rule, subject, actors, scopes)
	}
	for _, required := range rule.Scopes {
		if !slices.Contains(scopes, required) {
			return accessports.RelationDecision{Reasons: []string{"scope_subset_of_client_scope"}}, nil
		}
	}
	return accessports.RelationDecision{Permitted: true}, nil
}

// assignedToolNames は一覧と接続準備に使う候補を求める。業務操作の条件、承認と回数は評価しない。
func assignedToolNames(ctx context.Context, deps ResourceAccessDeps, server *oauthdomain.McpResourceServer, subject accessports.PrincipalRef, actors []accessports.PrincipalRef, scopes []string) ([]string, error) {
	names := []string{}
	for _, rule := range server.AccessRules {
		if rule.Tool == nil {
			continue
		}
		decision, err := checkToolAssignment(ctx, deps.Relations, server, rule, subject, actors, scopes)
		if err != nil {
			return nil, err
		}
		if decision.Permitted && !slices.Contains(names, rule.Tool.Name) {
			names = append(names, rule.Tool.Name)
		}
	}
	slices.Sort(names)
	return names, nil
}

func checkToolAssignment(ctx context.Context, checker accessports.RelationChecker, server *oauthdomain.McpResourceServer, rule oauthdomain.ResourceAccessRule, subject accessports.PrincipalRef, actors []accessports.PrincipalRef, scopes []string) (accessports.RelationDecision, error) {
	if rule.Tool == nil || rule.Tool.ID == "" {
		return accessports.RelationDecision{Reasons: []string{oauthdomain.ReasonOperationNotRegistered}}, nil
	}
	if checker == nil {
		return accessports.RelationDecision{}, ErrResourceAccessNotConfigured
	}
	return checker.CheckRelation(ctx, accessports.RelationCheck{TenantID: server.TenantID, ResourceType: spec.ResourceTypeMcpOperation, ResourceID: server.ID, Relation: rule.Tool.StageRelation(), Subject: subject, Actors: actors, GrantedScopes: scopes, RequiredScopes: rule.Scopes})
}

// AssignedToolScopes は発行時も現在の割当を読み、資格情報の上限から権限を増やさない。
func AssignedToolScopes(ctx context.Context, checker accessports.RelationChecker, server *oauthdomain.McpResourceServer, agentID string, ceiling []string) ([]string, error) {
	allowed := []string{}
	for _, rule := range server.AccessRules {
		if rule.Tool == nil {
			continue
		}
		decision, err := checkToolAssignment(ctx, checker, server, rule, accessports.PrincipalRef{Type: "agent", ID: agentID}, nil, ceiling)
		if err != nil {
			return nil, err
		}
		if !decision.Permitted {
			continue
		}
		for _, scope := range rule.Scopes {
			if !slices.Contains(allowed, scope) {
				allowed = append(allowed, scope)
			}
		}
	}
	return allowed, nil
}
