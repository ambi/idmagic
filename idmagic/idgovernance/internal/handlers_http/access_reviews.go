package handlers_http

import (
	"errors"
	"time"

	igdomain "github.com/ambi/idmagic/idmagic/idgovernance/internal/domain"
	igusecases "github.com/ambi/idmagic/idmagic/idgovernance/internal/usecases"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/labstack/echo/v5"
)

func (d Deps) accessReviewDeps() igusecases.AccessReviewDeps {
	return igusecases.AccessReviewDeps{Plans: d.AccessReviewPlans, Reviews: d.AccessReviews, UserRepo: d.UserRepo, GroupRepo: d.GroupRepo, AgentRepo: d.AgentRepo, ApplicationRepo: d.ApplicationRepo, AssignmentRepo: d.AssignmentRepo, Emit: d.Emit}
}

var problemInvalidReviewBody = contract.Problem("invalid_request", "A valid JSON body is required.")

// reviewInvalid は、レビューの入力か参照が誤っていれば、その本文を返す。
func reviewInvalid(err error) (contract.Body, bool) {
	if errors.Is(err, igdomain.ErrAccessReviewInvalid) {
		return contract.Problem("invalid_request", "The access review input or reference is invalid."), true
	}
	return contract.Body{}, false
}

// reviewConflict は、レビューの期限切れ、決定済み、計画のバージョンの変化で操作できなければ、その本文を返す。
func reviewConflict(err error) (contract.Body, bool) {
	if errors.Is(err, igdomain.ErrAccessReviewConflict) {
		return contract.Problem("access_review_conflict", "The access review has expired, a decision is final, or the plan revision changed."), true
	}
	return contract.Body{}, false
}

// reviewDenied は、レビューの項目がほかの利用者に割り当てられていれば、その本文を返す。
func reviewDenied(err error) (contract.Body, bool) {
	if errors.Is(err, igdomain.ErrAccessReviewDenied) {
		return contract.Problem("access_denied", "This review item is assigned to another user."), true
	}
	return contract.Body{}, false
}

func (d Deps) handleListAccessReviewPlans(c *echo.Context) error {
	r := contract.ListAccessReviewPlans{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	plans, err := d.AccessReviewPlans.ListPlans(c.Request().Context(), tenantports.TenantID(c.Request().Context()))
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]any{"plans": toAccessReviewPlanResponses(plans)}))
}

func (d Deps) handleCreateAccessReviewPlan(c *echo.Context) error {
	r := contract.CreateAccessReviewPlan{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input igdomain.AccessReviewPlanInput
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, problemInvalidReviewBody)
	}
	p, err := igusecases.CreateAccessReviewPlan(c.Request().Context(), d.accessReviewDeps(), tenantports.TenantID(c.Request().Context()), actor.ID, input, time.Now().UTC())
	if body, ok := reviewInvalid(err); ok {
		return r.Status400(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status201(c, contract.JSON(toAccessReviewPlanResponse(p)))
}

func (d Deps) handleUpdateAccessReviewPlan(c *echo.Context) error {
	r := contract.UpdateAccessReviewPlan{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input struct {
		igdomain.AccessReviewPlanInput
		ExpectedRevision int64 `json:"expected_revision"`
	}
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, problemInvalidReviewBody)
	}
	p, err := igusecases.UpdateAccessReviewPlan(c.Request().Context(), d.accessReviewDeps(), tenantports.TenantID(c.Request().Context()), actor.ID, c.Param("plan_id"), input.ExpectedRevision, input.AccessReviewPlanInput, time.Now().UTC())
	if body, ok := reviewInvalid(err); ok {
		return r.Status400(c, body)
	}
	if body, ok := reviewConflict(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toAccessReviewPlanResponse(p)))
}

func (d Deps) handleDeleteAccessReviewPlan(c *echo.Context) error {
	r := contract.DeleteAccessReviewPlan{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input struct {
		ExpectedRevision int64 `json:"expected_revision"`
	}
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, problemInvalidReviewBody)
	}
	ctx := c.Request().Context()
	err = igusecases.DeleteAccessReviewPlan(ctx, d.accessReviewDeps(), tenantports.TenantID(ctx), actor.ID, c.Param("plan_id"), input.ExpectedRevision, time.Now().UTC())
	if body, ok := reviewInvalid(err); ok {
		return r.Status400(c, body)
	}
	if body, ok := reviewConflict(err); ok {
		return r.Status409(c, body)
	}
	if errors.Is(err, igdomain.ErrAccessReviewPlanStarted) {
		return r.Status409(c, contract.Problem("access_review_plan_started", "This plan has started. Disable it to prevent future reviews."))
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

func (d Deps) handleListAccessReviews(c *echo.Context) error {
	r := contract.ListAccessReviews{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	ctx := c.Request().Context()
	tenant := tenantports.TenantID(ctx)
	p, err := d.AccessReviewPlans.FindPlan(ctx, tenant, c.Param("plan_id"))
	if err != nil {
		return err
	}
	if p == nil {
		return r.Status400(c, contract.Problem("invalid_request", "The access review input or reference is invalid."))
	}
	reviews, err := d.AccessReviews.ListByPlan(ctx, tenant, p.ID)
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]any{"reviews": toAccessReviewResponses(reviews)}))
}

func (d Deps) handleListMyAccessReviews(c *echo.Context) error {
	r := contract.ListMyAccessReviews{}
	actor, err := d.Authenticate(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	reviews, err := d.AccessReviews.ListForReviewer(c.Request().Context(), tenantports.TenantID(c.Request().Context()), actor.Subject())
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]any{"reviews": toAccessReviewResponses(reviews)}))
}

func (d Deps) handleDecideAccessReview(c *echo.Context) error {
	r := contract.DecideAccessReview{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.Authenticate(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input struct {
		Decision string `json:"decision"`
	}
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, problemInvalidReviewBody)
	}
	review, err := igusecases.DecideAccessReview(c.Request().Context(), d.accessReviewDeps(), tenantports.TenantID(c.Request().Context()), c.Param("review_id"), c.Param("item_id"), actor.Subject(), input.Decision, time.Now().UTC())
	if body, ok := reviewInvalid(err); ok {
		return r.Status400(c, body)
	}
	if body, ok := reviewDenied(err); ok {
		return r.Status403(c, body)
	}
	if body, ok := reviewConflict(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toAccessReviewResponse(review)))
}
