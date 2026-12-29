package usecases_test

import (
	"errors"
	"testing"
	"time"

	testapps "github.com/ambi/idmagic/idmagic/application/testing_applications"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appusecases "github.com/ambi/idmagic/idmagic/application/usecases"
)

func newCategoryDeps(t *testing.T) (appusecases.CategoryDeps, appusecases.ApplicationDeps) {
	t.Helper()
	t.Helper()
	apps := appRepo(t)
	assignments := assignmentRepo(t)
	categories := testapps.Module(rows.Isolated(t)).CategoryRepo
	return appusecases.CategoryDeps{Repo: categories, AppRepo: apps},
		appusecases.ApplicationDeps{Repo: apps, AssignmentRepo: assignments}
}

func TestCreateCategoryAssignsTrailingPosition(t *testing.T) {
	ctx := tenantContext()
	deps, _ := newCategoryDeps(t)

	first, err := appusecases.CreateCategory(ctx, deps, appusecases.CreateCategoryInput{ActorUserID: rows.ID("admin"), Name: "Work"})
	if err != nil {
		t.Fatalf("create first: %v", err)
	}
	if first.Position != 0 {
		t.Fatalf("first position want 0, got %d", first.Position)
	}
	second, err := appusecases.CreateCategory(ctx, deps, appusecases.CreateCategoryInput{ActorUserID: rows.ID("admin"), Name: "Personal"})
	if err != nil {
		t.Fatalf("create second: %v", err)
	}
	if second.Position != 1 {
		t.Fatalf("second position want 1, got %d", second.Position)
	}

	// 指定ポジション
	pos := 10
	third, err := appusecases.CreateCategory(ctx, deps, appusecases.CreateCategoryInput{ActorUserID: rows.ID("admin"), Name: "Others", Position: &pos})
	if err != nil {
		t.Fatalf("create third: %v", err)
	}
	if third.Position != 10 {
		t.Fatalf("third position want 10, got %d", third.Position)
	}
}

func TestCreateCategoryRejectsBlankName(t *testing.T) {
	ctx := tenantContext()
	deps, _ := newCategoryDeps(t)
	if _, err := appusecases.CreateCategory(ctx, deps, appusecases.CreateCategoryInput{ActorUserID: rows.ID("admin"), Name: "  "}); !errors.Is(err, appusecases.ErrCategoryNameRequired) {
		t.Fatalf("expected ErrCategoryNameRequired, got %v", err)
	}
}

func TestListCategories(t *testing.T) {
	ctx := tenantContext()
	deps, _ := newCategoryDeps(t)

	_, _ = appusecases.CreateCategory(ctx, deps, appusecases.CreateCategoryInput{ActorUserID: rows.ID("admin"), Name: "Work"})
	_, _ = appusecases.CreateCategory(ctx, deps, appusecases.CreateCategoryInput{ActorUserID: rows.ID("admin"), Name: "Personal"})

	list, err := appusecases.ListCategories(ctx, deps)
	if err != nil {
		t.Fatalf("list categories: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("list len want 2, got %d", len(list))
	}
}

func TestUpdateCategory(t *testing.T) {
	ctx := tenantContext()
	deps, _ := newCategoryDeps(t)

	cat, err := appusecases.CreateCategory(ctx, deps, appusecases.CreateCategoryInput{ActorUserID: rows.ID("admin"), Name: "Work"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	// 正常系更新
	newName := "Work Updated"
	pos := 5
	updated, err := appusecases.UpdateCategory(ctx, deps, appusecases.UpdateCategoryInput{
		ActorUserID: rows.ID("admin"), CategoryID: cat.ID, Name: &newName, Position: &pos,
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Name != "Work Updated" || updated.Position != 5 {
		t.Fatalf("update failed: %+v", updated)
	}

	// 名前の変更なし
	updated2, err := appusecases.UpdateCategory(ctx, deps, appusecases.UpdateCategoryInput{
		ActorUserID: rows.ID("admin"), CategoryID: cat.ID, Name: nil, Position: nil,
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated2.Name != "Work Updated" {
		t.Fatalf("name should not change: %+v", updated2)
	}

	// 存在しないカテゴリID
	if _, err := appusecases.UpdateCategory(ctx, deps, appusecases.UpdateCategoryInput{
		ActorUserID: rows.ID("admin"), CategoryID: rows.ID("ghost"), Name: &newName,
	}); !errors.Is(err, appusecases.ErrCategoryNotFound) {
		t.Fatalf("expected ErrCategoryNotFound, got %v", err)
	}

	// カテゴリ名を空にする
	emptyName := "  "
	if _, err := appusecases.UpdateCategory(ctx, deps, appusecases.UpdateCategoryInput{
		ActorUserID: rows.ID("admin"), CategoryID: cat.ID, Name: &emptyName,
	}); !errors.Is(err, appusecases.ErrCategoryNameRequired) {
		t.Fatalf("expected ErrCategoryNameRequired, got %v", err)
	}
	afterRefusals, err := deps.Repo.FindByID(ctx, rows.ID("acme"), cat.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterRefusals == nil || afterRefusals.Name != "Work Updated" || afterRefusals.Position != 5 {
		t.Fatalf("rejected updates changed the category: %+v", afterRefusals)
	}
}

func TestSetApplicationCategoriesValidatesAndDedups(t *testing.T) {
	ctx := tenantContext()
	deps, appDeps := newCategoryDeps(t)

	work, err := appusecases.CreateCategory(ctx, deps, appusecases.CreateCategoryInput{ActorUserID: rows.ID("admin"), Name: "Work"})
	if err != nil {
		t.Fatalf("create category: %v", err)
	}
	app, err := appusecases.CreateApplication(ctx, appDeps, appusecases.CreateApplicationInput{
		ActorUserID: rows.ID("admin"), Name: "Payroll", Kind: appdomain.ApplicationFederated, Protocol: &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: "test-client"},
	})
	if err != nil {
		t.Fatalf("create app: %v", err)
	}

	// 重複を含めても 1 件に正規化される。
	updated, err := appusecases.SetApplicationCategories(ctx, deps, appusecases.SetApplicationCategoriesInput{
		ActorUserID: rows.ID("admin"), ApplicationID: app.ID, CategoryIDs: []string{work.ID, work.ID},
	})
	if err != nil {
		t.Fatalf("set categories: %v", err)
	}
	if len(updated.CategoryIDs) != 1 || updated.CategoryIDs[0] != work.ID {
		t.Fatalf("category_ids should dedup to one: %v", updated.CategoryIDs)
	}

	// 未知のカテゴリは拒否する。
	if _, err := appusecases.SetApplicationCategories(ctx, deps, appusecases.SetApplicationCategoriesInput{
		ActorUserID: rows.ID("admin"), ApplicationID: app.ID, CategoryIDs: []string{"nope"},
	}); !errors.Is(err, appusecases.ErrUnknownCategory) {
		t.Fatalf("expected ErrUnknownCategory, got %v", err)
	}

	// 存在しないアプリ
	if _, err := appusecases.SetApplicationCategories(ctx, deps, appusecases.SetApplicationCategoriesInput{
		ActorUserID: rows.ID("admin"), ApplicationID: rows.ID("ghost"), CategoryIDs: []string{work.ID},
	}); !errors.Is(err, appusecases.ErrApplicationNotFound) {
		t.Fatalf("expected ErrApplicationNotFound, got %v", err)
	}
	afterRefusals, err := appDeps.Repo.FindByID(ctx, rows.ID("acme"), app.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterRefusals == nil || len(afterRefusals.CategoryIDs) != 1 || afterRefusals.CategoryIDs[0] != work.ID {
		t.Fatalf("rejected category assignments changed the application: %+v", afterRefusals)
	}
}

func TestDeleteCategoryScrubsFromApplications(t *testing.T) {
	ctx := tenantContext()
	deps, appDeps := newCategoryDeps(t)

	work, err := appusecases.CreateCategory(ctx, deps, appusecases.CreateCategoryInput{ActorUserID: rows.ID("admin"), Name: "Work"})
	if err != nil {
		t.Fatalf("create category: %v", err)
	}
	app, err := appusecases.CreateApplication(ctx, appDeps, appusecases.CreateApplicationInput{
		ActorUserID: rows.ID("admin"), Name: "Payroll", Kind: appdomain.ApplicationFederated, Protocol: &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: "test-client"},
	})
	if err != nil {
		t.Fatalf("create app: %v", err)
	}
	if _, err := appusecases.SetApplicationCategories(ctx, deps, appusecases.SetApplicationCategoriesInput{
		ActorUserID: rows.ID("admin"), ApplicationID: app.ID, CategoryIDs: []string{work.ID},
	}); err != nil {
		t.Fatalf("set categories: %v", err)
	}

	if err := appusecases.DeleteCategory(ctx, deps, rows.ID("admin"), work.ID, time.Time{}); err != nil {
		t.Fatalf("delete category: %v", err)
	}
	got, err := appDeps.Repo.FindByID(ctx, rows.ID("acme"), app.ID)
	if err != nil {
		t.Fatalf("find app: %v", err)
	}
	if len(got.CategoryIDs) != 0 {
		t.Fatalf("deleted category must be scrubbed from app, got %v", got.CategoryIDs)
	}

	// 存在しないカテゴリ
	if err := appusecases.DeleteCategory(ctx, deps, rows.ID("admin"), rows.ID("ghost"), time.Time{}); !errors.Is(err, appusecases.ErrCategoryNotFound) {
		t.Fatalf("expected ErrCategoryNotFound, got %v", err)
	}
}
