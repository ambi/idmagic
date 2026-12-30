package usecases

// 管理者向け ApplicationCategory の CRUD と Application への付与。
// カテゴリは ApplicationCatalog が tenant 単位で所有し、ポータルのセクション分類に使う。
// 付与は Application.CategoryIDs に持ち、カテゴリ削除時はアプリ側からも除く。

import (
	"context"
	"errors"
	"strings"
	"time"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appports "github.com/ambi/idmagic/idmagic/application/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

var (
	// ErrCategoryNotFound は対象カテゴリが存在しない。
	ErrCategoryNotFound = errors.New("application category not found")
	// ErrCategoryNameRequired はカテゴリ名が空。
	ErrCategoryNameRequired = errors.New("application category name is required")
	// ErrUnknownCategory は付与しようとしたカテゴリが所属テナントに存在しない。
	ErrUnknownCategory = errors.New("application categories contain an unknown category")
)

type CategoryDeps struct {
	Repo    appports.ApplicationCategoryRepository
	AppRepo appports.ApplicationRepository
	Emit    func(spec.DomainEvent)
}

func ListCategories(ctx context.Context, deps CategoryDeps) ([]*appdomain.ApplicationCategory, error) {
	return deps.Repo.ListAll(ctx, tenantports.TenantID(ctx))
}

type CreateCategoryInput struct {
	ActorUserID string
	Name        string
	Position    *int
	Now         time.Time
}

func CreateCategory(ctx context.Context, deps CategoryDeps, in CreateCategoryInput) (*appdomain.ApplicationCategory, error) {
	tenantID := tenantports.TenantID(ctx)
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, ErrCategoryNameRequired
	}
	position, err := resolvePosition(ctx, deps, tenantID, in.Position)
	if err != nil {
		return nil, err
	}
	id, err := spec.NewUUIDv4()
	if err != nil {
		return nil, err
	}
	now := adminNow(in.Now)
	category := &appdomain.ApplicationCategory{
		TenantID: tenantID, ID: id, Name: name, Position: position,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := deps.Repo.Create(ctx, category); err != nil {
		return nil, err
	}
	emit(deps.Emit, &appdomain.ApplicationCategoryCreated{At: now, TenantID: tenantID, ActorUserID: in.ActorUserID, CategoryID: id})
	return category, nil
}

// resolvePosition は position 省略時に末尾 (既存数) を採用する。
func resolvePosition(ctx context.Context, deps CategoryDeps, tenantID string, requested *int) (int, error) {
	if requested != nil {
		return *requested, nil
	}
	existing, err := deps.Repo.ListAll(ctx, tenantID)
	if err != nil {
		return 0, err
	}
	return len(existing), nil
}

type UpdateCategoryInput struct {
	ActorUserID string
	CategoryID  string
	Name        *string
	Position    *int
	Now         time.Time
}

func UpdateCategory(ctx context.Context, deps CategoryDeps, in UpdateCategoryInput) (*appdomain.ApplicationCategory, error) {
	tenantID := tenantports.TenantID(ctx)
	var name *string
	if in.Name != nil {
		trimmed := strings.TrimSpace(*in.Name)
		name = &trimmed
	}
	changed := false
	updated, err := deps.Repo.Update(ctx, tenantID, in.CategoryID, func(category *appdomain.ApplicationCategory) (bool, error) {
		if name != nil && *name == "" {
			return false, ErrCategoryNameRequired
		}
		if name != nil && *name != category.Name {
			category.Name, changed = *name, true
		}
		if in.Position != nil && *in.Position != category.Position {
			category.Position, changed = *in.Position, true
		}
		if changed {
			category.UpdatedAt = adminNow(in.Now)
		}
		return changed, nil
	})
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, ErrCategoryNotFound
	}
	if changed {
		emit(deps.Emit, &appdomain.ApplicationCategoryUpdated{
			At: updated.UpdatedAt, TenantID: tenantID, ActorUserID: in.ActorUserID, CategoryID: updated.ID,
		})
	}
	return updated, nil
}

func DeleteCategory(ctx context.Context, deps CategoryDeps, actorUserID, categoryID string, now time.Time) error {
	tenantID := tenantports.TenantID(ctx)
	category, err := deps.Repo.FindByID(ctx, tenantID, categoryID)
	if err != nil {
		return err
	}
	if category == nil {
		return ErrCategoryNotFound
	}
	if err := deps.Repo.Delete(ctx, tenantID, categoryID); err != nil {
		return err
	}
	if err := deps.AppRepo.RemoveCategory(ctx, tenantID, categoryID); err != nil {
		return err
	}
	emit(deps.Emit, &appdomain.ApplicationCategoryDeleted{At: adminNow(now), TenantID: tenantID, ActorUserID: actorUserID, CategoryID: categoryID})
	return nil
}

type SetApplicationCategoriesInput struct {
	ActorUserID   string
	ApplicationID string
	CategoryIDs   []string
	Now           time.Time
}

// SetApplicationCategories は Application に付与するカテゴリ集合を置き換える。
// category_ids は所属テナントの既存カテゴリのみを許し、重複は除去する。
func SetApplicationCategories(ctx context.Context, deps CategoryDeps, in SetApplicationCategoriesInput) (*appdomain.Application, error) {
	tenantID := tenantports.TenantID(ctx)
	app, err := deps.AppRepo.FindByID(ctx, tenantID, in.ApplicationID)
	if err != nil {
		return nil, err
	}
	if app == nil {
		return nil, ErrApplicationNotFound
	}
	categories, err := deps.Repo.ListAll(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	known := make(map[string]struct{}, len(categories))
	for _, category := range categories {
		known[category.ID] = struct{}{}
	}
	cleaned := make([]string, 0, len(in.CategoryIDs))
	seen := make(map[string]struct{}, len(in.CategoryIDs))
	for _, id := range in.CategoryIDs {
		if _, ok := known[id]; !ok {
			return nil, ErrUnknownCategory
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		cleaned = append(cleaned, id)
	}
	updated, err := deps.AppRepo.Update(ctx, tenantID, in.ApplicationID, func(app *appdomain.Application) (*appdomain.Application, error) {
		app.CategoryIDs, app.UpdatedAt = cleaned, adminNow(in.Now)
		return app, nil
	})
	if err != nil {
		return nil, err
	}
	emit(deps.Emit, &appdomain.ApplicationUpdated{
		At: updated.UpdatedAt, TenantID: tenantID, ActorUserID: in.ActorUserID,
		ApplicationID: app.ID, ChangedFields: []string{"category_ids"},
	})
	return updated, nil
}
