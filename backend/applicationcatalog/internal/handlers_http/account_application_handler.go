// 利用者ポータル向けの割当済みアプリ一覧と手動並び順 (wi-69, wi-70)。
// 認証済み利用者本人と所属グループに visible 割当された active アプリだけを返す。
package handlers_http

import (
	"context"
	"errors"
	"time"

	appdomain "github.com/ambi/idmagic/backend/application/domain"
	appports "github.com/ambi/idmagic/backend/application/ports"
	appusecases "github.com/ambi/idmagic/backend/application/usecases"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	contract "github.com/ambi/idmagic/backend/shared/http/contract_http"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type myApplicationResponse struct {
	ID          string                    `json:"id"`
	Name        string                    `json:"name"`
	Kind        appdomain.ApplicationKind `json:"kind"`
	IconURL     string                    `json:"icon_url,omitempty"`
	LaunchURL   string                    `json:"launch_url,omitempty"`
	CategoryIDs []string                  `json:"category_ids"`
}

type portalCategoryResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type reorderMyApplicationsRequest struct {
	ApplicationIDs []string `json:"application_ids"`
}

// errPortalUnauthorized は認証済み active 利用者が解決できなかったことを表す内部 sentinel。
var errPortalUnauthorized = errors.New("portal unauthorized")

func (d Deps) handleListMyApplications(c *echo.Context) error {
	r := contract.ListMyApplications{}
	user, err := d.resolvePortalUser(c)
	if err != nil {
		return refusePortalUser(c, err, r)
	}
	ctx := c.Request().Context()
	subjects := d.subjectsForUser(ctx, user)
	apps, err := appusecases.ListMyApplications(ctx, d.assignmentDeps(), subjects)
	if err != nil {
		return err
	}
	order, err := appusecases.GetMyApplicationOrder(ctx, d.ApplicationOrderingRepo, user.ID)
	if err != nil {
		return err
	}
	apps = appusecases.ApplyManualOrder(apps, order)
	out := make([]myApplicationResponse, len(apps))
	for i, app := range apps {
		categoryIDs := app.CategoryIDs
		if categoryIDs == nil {
			categoryIDs = []string{}
		}
		out[i] = myApplicationResponse{
			ID: app.ID, Name: app.Name, Kind: app.Kind,
			IconURL: app.IconURL, LaunchURL: app.LaunchURL, CategoryIDs: categoryIDs,
		}
	}
	categories, err := d.portalCategories(ctx)
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]any{"applications": out, "categories": categories}))
}

// portalCategories は tenant のカテゴリ定義を position 昇順でポータル用に整形する (wi-70)。
func (d Deps) portalCategories(ctx context.Context) ([]portalCategoryResponse, error) {
	if d.ApplicationCategoryRepo == nil {
		return []portalCategoryResponse{}, nil
	}
	categories, err := appusecases.ListCategories(ctx, d.categoryDeps())
	if err != nil {
		return nil, err
	}
	out := make([]portalCategoryResponse, len(categories))
	for i, category := range categories {
		out[i] = portalCategoryResponse{ID: category.ID, Name: category.Name}
	}
	return out, nil
}

// subjectsForUser は割当解決に使う subject 群 (本人 + 所属グループ) を組み立てる (wi-69)。
func (d Deps) subjectsForUser(ctx context.Context, user *userdomain.User) []appports.SubjectRef {
	subjects := []appports.SubjectRef{{Type: appdomain.AssignmentSubjectUser, ID: user.ID}}
	if d.GroupRepo == nil {
		return subjects
	}
	groups, err := d.GroupRepo.ListGroupsByUser(ctx, user.TenantID, user.ID)
	if err != nil {
		return subjects
	}
	for _, g := range groups {
		subjects = append(subjects, appports.SubjectRef{Type: appdomain.AssignmentSubjectGroup, ID: g.ID})
	}
	return subjects
}

// handleGetMyApplicationOrder は利用者の保存済み手動並び順を返す (wi-70)。
func (d Deps) handleGetMyApplicationOrder(c *echo.Context) error {
	r := contract.GetMyApplicationOrder{}
	user, err := d.resolvePortalUser(c)
	if err != nil {
		return refusePortalUser(c, err, r)
	}
	order, err := appusecases.GetMyApplicationOrder(c.Request().Context(), d.ApplicationOrderingRepo, user.ID)
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]any{"application_ids": order}))
}

// handleReorderMyApplications は利用者の手動並び順を検証して保存する (wi-70)。
func (d Deps) handleReorderMyApplications(c *echo.Context) error {
	r := contract.ReorderMyApplications{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	user, err := d.resolvePortalUser(c)
	if err != nil {
		return refusePortalUser(c, err, r)
	}
	var req reorderMyApplicationsRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	ctx := c.Request().Context()
	subjects := d.subjectsForUser(ctx, user)
	saved, err := appusecases.SaveMyApplicationOrder(ctx, d.assignmentDeps(), user.ID, subjects, req.ApplicationIDs, time.Now().UTC())
	if errors.Is(err, appusecases.ErrUnassignedInOrder) {
		return r.Status400(c, contract.Problem("invalid_request", "Unassigned applications cannot be included in the ordering."))
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]any{"application_ids": saved}))
}

// resolvePortalUser は認証済み (pending でない) active な利用者本人を解決する。
// 解決できなければ errPortalUnauthorized を返す。
func (d Deps) resolvePortalUser(c *echo.Context) (*userdomain.User, error) {
	authn, err := d.Authenticate(c)
	if err != nil {
		return nil, err
	}
	if authn == nil || authn.Pending() {
		return nil, errPortalUnauthorized
	}
	user, err := d.UserRepo.FindBySub(c.Request().Context(), authn.Subject())
	if err != nil {
		return nil, err
	}
	if user == nil || user.TenantID != support.RequestTenantID(c) || !user.IsActive() {
		return nil, errPortalUnauthorized
	}
	return user, nil
}

// refusePortalUser は、本人を解決できない要求を 401 にする。ほかのエラーはそのまま返す。
func refusePortalUser(c *echo.Context, err error, r contract.Unauthorized) error {
	if errors.Is(err, errPortalUnauthorized) {
		return r.Status401(c, contract.Problem("authentication_required", "An authenticated session is required."))
	}
	return err
}
