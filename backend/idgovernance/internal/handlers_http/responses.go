package handlers_http

import (
	"time"

	igdomain "github.com/ambi/idmagic/backend/idgovernance/internal/domain"
	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
)

// accessReviewPlanResponse はアクセスレビューの計画の外部形である。テナントは応答に含めない。
type accessReviewPlanResponse struct {
	Name               string     `json:"name"`
	TargetKind         string     `json:"target_kind"`
	ResourceIDs        []string   `json:"resource_ids"`
	ReviewerID         string     `json:"reviewer_id,omitempty"`
	FallbackReviewerID string     `json:"fallback_reviewer_id"`
	DefaultDecision    string     `json:"default_decision"`
	StartsAt           time.Time  `json:"starts_at"`
	DurationDays       int        `json:"duration_days"`
	RecurrenceDays     int        `json:"recurrence_days"`
	Enabled            bool       `json:"enabled"`
	ID                 string     `json:"id"`
	Revision           int64      `json:"revision"`
	NextStartAt        *time.Time `json:"next_start_at,omitempty"`
	LastError          string     `json:"last_error"`
}

// accessReviewResponse はアクセスレビューの外部形である。通知と作業の内部状態は含めない。
type accessReviewResponse struct {
	ID                 string                     `json:"id"`
	PlanID             string                     `json:"plan_id"`
	Name               string                     `json:"name"`
	TargetKind         string                     `json:"target_kind"`
	DefaultDecision    string                     `json:"default_decision"`
	Status             string                     `json:"status"`
	StartedAt          time.Time                  `json:"started_at"`
	DueAt              time.Time                  `json:"due_at"`
	NotificationFailed bool                       `json:"notification_failed"`
	Items              []accessReviewItemResponse `json:"items"`
}

type accessReviewItemResponse struct {
	ID           string     `json:"id"`
	ResourceID   string     `json:"resource_id"`
	ResourceName string     `json:"resource_name"`
	SubjectType  string     `json:"subject_type"`
	SubjectID    string     `json:"subject_id"`
	SubjectName  string     `json:"subject_name"`
	ReviewerID   string     `json:"reviewer_id"`
	Decision     string     `json:"decision"`
	DecidedBy    string     `json:"decided_by"`
	DecidedAt    *time.Time `json:"decided_at,omitempty"`
	Defaulted    bool       `json:"defaulted"`
	Outcome      string     `json:"outcome"`
	ErrorCode    string     `json:"error_code"`
}

type workflowTriggerResponse struct {
	Kind              igdomain.WorkflowTriggerKind `json:"kind"`
	WatchedAttributes []string                     `json:"watched_attributes,omitempty"`
	FromStatus        *idmdomain.UserStatus        `json:"from_status,omitempty"`
	ToStatus          *idmdomain.UserStatus        `json:"to_status,omitempty"`
	Filters           []workflowFilterResponse     `json:"filters,omitempty"`
}

type workflowFilterResponse struct {
	Field    string                          `json:"field"`
	Operator igdomain.WorkflowFilterOperator `json:"operator"`
	Value    any                             `json:"value,omitempty"`
}

type workflowActionResponse struct {
	Kind           igdomain.WorkflowActionKind `json:"kind"`
	GroupID        string                      `json:"group_id,omitempty"`
	ApplicationID  string                      `json:"application_id,omitempty"`
	Visibility     string                      `json:"visibility,omitempty"`
	RequiredAction idmdomain.RequiredAction    `json:"required_action,omitempty"`
	Reason         string                      `json:"reason,omitempty"`
	TemplateKey    string                      `json:"template_key,omitempty"`
}

func toAccessReviewPlanResponse(p *igdomain.AccessReviewPlan) *accessReviewPlanResponse {
	if p == nil {
		return nil
	}
	return &accessReviewPlanResponse{
		Name:               p.Name,
		TargetKind:         p.TargetKind,
		ResourceIDs:        p.ResourceIDs,
		ReviewerID:         p.ReviewerID,
		FallbackReviewerID: p.FallbackReviewerID,
		DefaultDecision:    p.DefaultDecision,
		StartsAt:           p.StartsAt,
		DurationDays:       p.DurationDays,
		RecurrenceDays:     p.RecurrenceDays,
		Enabled:            p.Enabled,
		ID:                 p.ID,
		Revision:           p.Revision,
		NextStartAt:        p.NextStartAt,
		LastError:          p.LastError,
	}
}

func toAccessReviewPlanResponses(plans []*igdomain.AccessReviewPlan) []*accessReviewPlanResponse {
	if plans == nil {
		return nil
	}
	out := make([]*accessReviewPlanResponse, len(plans))
	for i, p := range plans {
		out[i] = toAccessReviewPlanResponse(p)
	}
	return out
}

func toAccessReviewResponse(r *igdomain.AccessReview) *accessReviewResponse {
	if r == nil {
		return nil
	}
	out := &accessReviewResponse{
		ID:                 r.ID,
		PlanID:             r.PlanID,
		Name:               r.Name,
		TargetKind:         r.TargetKind,
		DefaultDecision:    r.DefaultDecision,
		Status:             r.Status,
		StartedAt:          r.StartedAt,
		DueAt:              r.DueAt,
		NotificationFailed: r.NotificationFailed,
	}
	if r.Items != nil {
		out.Items = make([]accessReviewItemResponse, len(r.Items))
		for i, item := range r.Items {
			out.Items[i] = accessReviewItemResponse{
				ID:           item.ID,
				ResourceID:   item.ResourceID,
				ResourceName: item.ResourceName,
				SubjectType:  item.SubjectType,
				SubjectID:    item.SubjectID,
				SubjectName:  item.SubjectName,
				ReviewerID:   item.ReviewerID,
				Decision:     item.Decision,
				DecidedBy:    item.DecidedBy,
				DecidedAt:    item.DecidedAt,
				Defaulted:    item.Defaulted,
				Outcome:      item.Outcome,
				ErrorCode:    item.ErrorCode,
			}
		}
	}
	return out
}

func toAccessReviewResponses(reviews []*igdomain.AccessReview) []*accessReviewResponse {
	if reviews == nil {
		return nil
	}
	out := make([]*accessReviewResponse, len(reviews))
	for i, r := range reviews {
		out[i] = toAccessReviewResponse(r)
	}
	return out
}

func toWorkflowTriggerResponse(t igdomain.WorkflowTrigger) workflowTriggerResponse {
	out := workflowTriggerResponse{
		Kind: t.Kind, WatchedAttributes: t.WatchedAttributes, FromStatus: t.FromStatus, ToStatus: t.ToStatus,
	}
	if t.Filters != nil {
		out.Filters = make([]workflowFilterResponse, len(t.Filters))
		for i, f := range t.Filters {
			out.Filters[i] = workflowFilterResponse{Field: f.Field, Operator: f.Operator, Value: f.Value}
		}
	}
	return out
}

func toWorkflowActionResponses(actions []igdomain.WorkflowAction) []workflowActionResponse {
	if actions == nil {
		return nil
	}
	out := make([]workflowActionResponse, len(actions))
	for i, a := range actions {
		out[i] = workflowActionResponse{
			Kind:           a.Kind,
			GroupID:        a.GroupID,
			ApplicationID:  a.ApplicationID,
			Visibility:     a.Visibility,
			RequiredAction: a.RequiredAction,
			Reason:         a.Reason,
			TemplateKey:    a.TemplateKey,
		}
	}
	return out
}
