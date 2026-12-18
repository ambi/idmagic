package domain

// リソースサーバーが評価を求められる操作の規則 (REQ-OAUTH2-062、REQ-OAUTH2-064)。
// 認可モデルの型はテナント全体で共有されるので、登録にない操作を評価させないことで、
// あるリソースサーバーが別のリソースサーバーの資源の関係を探索する経路を閉じる。

import (
	"errors"
	"fmt"
	"regexp"
	"slices"

	"github.com/ambi/idmagic/backend/shared/spec"
)

// MaxResourceAccessRules は 1 つの登録が持てる規則の上限。
const MaxResourceAccessRules = 100

const maxResourceAccessNameLength = 64

var resourceAccessNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// 評価の不許可の理由。識別子を含めず、リソースサーバーへそのまま返す。
const (
	ReasonTokenRejected             = "token_rejected"
	ReasonOperationNotRegistered    = "operation_not_registered"
	ReasonPrincipalUnresolved       = "principal_unresolved"
	ReasonSenderProofInvalid        = "sender_proof_invalid"
	ReasonApprovalRequired          = "approval_required"
	ReasonApprovedOperationMismatch = "approved_operation_mismatch"
	ReasonApprovalExpired           = "approval_expired"
	ReasonApprovalAlreadyUsed       = "approval_already_used"
	// 評価が起票した承認の状態 (REQ-OAUTH2-093)。
	ReasonApprovalPending              = "approval_pending"
	ReasonApprovalDenied               = "approval_denied"
	ReasonApprovalRequestLimitExceeded = "approval_request_limit_exceeded"
	ReasonConditionDenied              = "condition_denied"
	ReasonConditionIndeterminate       = "condition_indeterminate"
	ReasonLimitExceeded                = "limit_exceeded"
	ReasonTokenExchangeNotPermitted    = "token_exchange_not_permitted"
)

// ApprovedOperationDetailType は、Gateway の規則が承認を求めた操作の承認の明細の組み込みの種類である (REQ-OAUTH2-065)。
const ApprovedOperationDetailType = spec.ApprovedOperationDetailType

// ResourceAccessRule は評価できる 1 つの操作と、その操作がトークンへ求めるスコープである。
// 引数による拒否、承認、回数の上限は Gateway の規則が持つ。
type ResourceAccessRule struct {
	Tool         *ResourceAccessTool `json:"tool,omitempty"`
	ResourceType string              `json:"resource_type"`
	Relation     string              `json:"relation"`
	Scopes       []string            `json:"scopes"`
}

// HoldsApprovedOperationDetail は、操作と一致する承認の明細をトークンが持つかを判定する。
// RFC 9396 は locations と actions の省略の意味を種類に委ねるので、省略を全許可と
// 読まず、明示して一致するものだけを受ける。
func HoldsApprovedOperationDetail(details []spec.AuthorizationDetail, resource, relation, resourceID string) bool {
	return slices.ContainsFunc(details, func(d spec.AuthorizationDetail) bool {
		return d.Type == ApprovedOperationDetailType &&
			slices.Contains(d.Locations, resource) &&
			slices.Contains(d.Actions, relation) &&
			d.Identifier == resourceID
	})
}

// RuleFor は型と関係の組に一致する規則を返す。
func (m McpResourceServer) RuleFor(resourceType, relation string) (ResourceAccessRule, bool) {
	for _, rule := range m.AccessRules {
		if rule.Tool == nil && rule.ResourceType == resourceType && rule.Relation == relation {
			return rule, true
		}
	}
	return ResourceAccessRule{}, false
}

func (m McpResourceServer) validateAccessRules() error {
	if len(m.AccessRules) > MaxResourceAccessRules {
		return fmt.Errorf("access_rules must not exceed %d", MaxResourceAccessRules)
	}
	seen := make(map[[3]string]struct{}, len(m.AccessRules))
	for _, rule := range m.AccessRules {
		if !validResourceAccessName(rule.ResourceType) || !validResourceAccessName(rule.Relation) {
			return errors.New("access_rules resource_type and relation must match ^[a-z][a-z0-9_]*$ within 64 characters")
		}
		key := [3]string{"legacy", rule.ResourceType, rule.Relation}
		switch {
		case rule.Tool != nil:
			if err := rule.validateTool(); err != nil {
				return err
			}
			key = [3]string{"tool", rule.Tool.Name, ""}
		case rule.ResourceType == spec.ResourceTypeMcpOperation:
			return errors.New("built-in operations require a tool")
		}
		if _, duplicate := seen[key]; duplicate {
			return errors.New("access_rules must not repeat a resource_type and relation pair")
		}
		seen[key] = struct{}{}
		if len(rule.Scopes) == 0 {
			return errors.New("access_rules scopes must not be empty")
		}
		for _, scope := range rule.Scopes {
			if !slices.Contains(m.Scopes, scope) {
				return errors.New("access_rules scopes must be a subset of the resource server scopes")
			}
		}
	}
	return nil
}

func validResourceAccessName(value string) bool {
	return len(value) <= maxResourceAccessNameLength && resourceAccessNamePattern.MatchString(value)
}
