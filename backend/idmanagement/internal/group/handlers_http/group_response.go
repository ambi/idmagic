package handlers_http

import (
	"time"

	groupdomain "github.com/ambi/idmagic/backend/idmanagement/group/domain"
	groupusecases "github.com/ambi/idmagic/backend/idmanagement/internal/group/usecases"
)

// dynamicGroupRuleResponse は動的 Group の規則の外部形である。
type dynamicGroupRuleResponse struct {
	GroupID              string    `json:"group_id"`
	TenantID             string    `json:"tenant_id"`
	Expression           string    `json:"expression"`
	Enabled              bool      `json:"enabled"`
	Version              int64     `json:"version"`
	ReferencedAttributes []string  `json:"referenced_attributes"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

// groupRoleDelegationResponse は Group のロールの委譲の外部形である。
type groupRoleDelegationResponse struct {
	Roles      []string  `json:"roles"`
	Expression string    `json:"expression"`
	ApprovedBy string    `json:"approved_by"`
	ApprovedAt time.Time `json:"approved_at"`
}

type dynamicGroupPreviewResponse struct {
	UserID    string  `json:"user_id"`
	Matched   bool    `json:"matched"`
	Change    string  `json:"change"`
	ErrorCode *string `json:"error_code,omitempty"`
}

func toDynamicGroupRuleResponse(r *groupdomain.DynamicGroupRule) *dynamicGroupRuleResponse {
	if r == nil {
		return nil
	}
	return &dynamicGroupRuleResponse{
		GroupID: r.GroupID, TenantID: r.TenantID, Expression: r.Expression, Enabled: r.Enabled, Version: r.Version,
		ReferencedAttributes: r.ReferencedAttributes, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func toGroupRoleDelegationResponse(d *groupdomain.GroupRoleDelegation) *groupRoleDelegationResponse {
	if d == nil {
		return nil
	}
	return &groupRoleDelegationResponse{
		Roles: d.Roles, Expression: d.Expression, ApprovedBy: d.ApprovedBy, ApprovedAt: d.ApprovedAt,
	}
}

func toDynamicGroupPreviewResponses(preview []groupusecases.DynamicGroupPreview) []dynamicGroupPreviewResponse {
	if preview == nil {
		return nil
	}
	out := make([]dynamicGroupPreviewResponse, len(preview))
	for i, p := range preview {
		out[i] = dynamicGroupPreviewResponse{UserID: p.UserID, Matched: p.Matched, Change: p.Change, ErrorCode: p.ErrorCode}
	}
	return out
}
