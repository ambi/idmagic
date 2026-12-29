// ApplicationCategory の管理 API。RequireAdmin で保護し、テナント境界に閉じる。
package handlers_http

import (
	"errors"
	"time"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appusecases "github.com/ambi/idmagic/idmagic/application/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type categoryResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Position  int       `json:"position"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type categoryRequest struct {
	Name     string `json:"name"`
	Position *int   `json:"position"`
}

type applicationCategoriesRequest struct {
	CategoryIDs []string `json:"category_ids"`
}

func (d Deps) handleListCategories(c *echo.Context) error {
	r := contract.ListApplicationCategories{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	categories, err := appusecases.ListCategories(c.Request().Context(), d.categoryDeps())
	if err != nil {
		return err
	}
	out := make([]categoryResponse, len(categories))
	for i, category := range categories {
		out[i] = toCategoryResponse(category)
	}
	return r.Status200(c, contract.JSON(map[string]any{"categories": out}))
}

func (d Deps) handleCreateCategory(c *echo.Context) error {
	r := contract.CreateApplicationCategory{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	return support.WithIdempotency(c, d.Deps, actor.ID, func(c *echo.Context) error {
		var req categoryRequest
		if err := support.DecodeJSON(c.Request(), &req); err != nil {
			return r.Status400(c, problemInvalidJSONBody)
		}
		category, err := appusecases.CreateCategory(c.Request().Context(), d.categoryDeps(), appusecases.CreateCategoryInput{
			ActorUserID: actor.ID, Name: req.Name, Position: req.Position, Now: clock.Now(),
		})
		if body, ok := invalidCategory(err); ok {
			return r.Status422(c, body)
		}
		if err != nil {
			return err
		}
		return r.Status201(c, contract.JSON(map[string]any{"category": toCategoryResponse(category)}))
	})
}

func (d Deps) handleUpdateCategory(c *echo.Context) error {
	r := contract.UpdateApplicationCategory{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req categoryRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	name := &req.Name
	if req.Name == "" {
		name = nil
	}
	category, err := appusecases.UpdateCategory(c.Request().Context(), d.categoryDeps(), appusecases.UpdateCategoryInput{
		ActorUserID: actor.ID, CategoryID: c.Param("id"), Name: name, Position: req.Position, Now: clock.Now(),
	})
	if body, ok := categoryMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := invalidCategory(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]any{"category": toCategoryResponse(category)}))
}

func (d Deps) handleDeleteCategory(c *echo.Context) error {
	r := contract.DeleteApplicationCategory{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	err = appusecases.DeleteCategory(c.Request().Context(), d.categoryDeps(), actor.ID, c.Param("id"), clock.Now())
	if body, ok := categoryMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

func (d Deps) handleSetApplicationCategories(c *echo.Context) error {
	r := contract.SetApplicationCategories{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req applicationCategoriesRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	app, err := appusecases.SetApplicationCategories(c.Request().Context(), d.categoryDeps(), appusecases.SetApplicationCategoriesInput{
		ActorUserID: actor.ID, ApplicationID: c.Param("id"), CategoryIDs: req.CategoryIDs, Now: clock.Now(),
	})
	if body, ok := categoryMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := invalidCategory(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(d.buildApplicationResponse(c.Request().Context(), support.RequestTenantID(c), app)))
}

func (d Deps) categoryDeps() appusecases.CategoryDeps {
	return appusecases.CategoryDeps{Repo: d.ApplicationCategoryRepo, AppRepo: d.ApplicationRepo, Emit: d.Emit}
}

var problemInvalidJSONBody = contract.Problem("invalid_request", "The JSON request body is invalid.")

// categoryMissing は、対象のカテゴリーかアプリケーションがなければ、その本文を返す。
func categoryMissing(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, appusecases.ErrCategoryNotFound):
		return contract.Problem("category_not_found", "The category does not exist."), true
	case errors.Is(err, appusecases.ErrApplicationNotFound):
		return contract.Problem("application_not_found", "The application does not exist."), true
	}
	return contract.Body{}, false
}

// invalidCategory は、カテゴリーの名前がないか、ないカテゴリーを割り当てようとしていれば、その本文を返す。
func invalidCategory(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, appusecases.ErrCategoryNameRequired):
		return contract.Problem("category_name_required", "The category name is required."), true
	case errors.Is(err, appusecases.ErrUnknownCategory):
		return contract.Problem("unknown_category", "A nonexistent category cannot be assigned."), true
	}
	return contract.Body{}, false
}

func toCategoryResponse(category *appdomain.ApplicationCategory) categoryResponse {
	return categoryResponse{
		ID: category.ID, Name: category.Name, Position: category.Position,
		CreatedAt: category.CreatedAt, UpdatedAt: category.UpdatedAt,
	}
}
