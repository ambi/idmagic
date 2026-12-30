package usecases_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appports "github.com/ambi/idmagic/idmagic/application/ports"
	testapps "github.com/ambi/idmagic/idmagic/application/testing_applications"
	appusecases "github.com/ambi/idmagic/idmagic/application/usecases"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// once は、割り込ませる操作を一度だけ実行する。
type once struct{ commit func() }

func (o *once) fire() {
	if commit := o.commit; commit != nil {
		o.commit = nil
		commit()
	}
}

// appChangedAfterLoad は、操作がアプリケーションを読んだ直後に、別の操作を一度だけ確定させる。
// Update は行を固定して読むので、割り込む操作は固定の前に確定させる。
type appChangedAfterLoad struct {
	appports.ApplicationRepository
	*once
}

func (r appChangedAfterLoad) FindByID(ctx context.Context, tenantID, id string) (*appdomain.Application, error) {
	app, err := r.ApplicationRepository.FindByID(ctx, tenantID, id)
	r.fire()
	return app, err
}

func (r appChangedAfterLoad) Update(ctx context.Context, tenantID, id string, change func(*appdomain.Application) (*appdomain.Application, error)) (*appdomain.Application, error) {
	r.fire()
	return r.ApplicationRepository.Update(ctx, tenantID, id, change)
}

// アイコンの操作とカテゴリの割り当ては、読んでから保存するまでに確定した別の操作の結果を保つ。
//
//spec:covers REQ-APPLICATION-022: アイコンの変更とカテゴリの割り当てが、同時に確定したアプリケーションの無効化、名前の変更、削除を取り消さないこと。
func TestApplicationOperationsKeepAConcurrentChange(t *testing.T) {
	type operation = func(context.Context, appusecases.ApplicationDeps, appusecases.CategoryDeps, string) error
	upload := func(ctx context.Context, deps appusecases.ApplicationDeps, _ appusecases.CategoryDeps, id string) error {
		_, err := appusecases.UploadApplicationIcon(ctx, deps, appusecases.UploadApplicationIconInput{
			ActorUserID: rows.ID("admin"), ApplicationID: id, Data: []byte("\x89PNG\r\n\x1a\n"), IconURL: "https://idp.example/new.png",
		})
		return err
	}
	removeIcon := func(ctx context.Context, deps appusecases.ApplicationDeps, _ appusecases.CategoryDeps, id string) error {
		_, err := appusecases.DeleteApplicationIcon(ctx, deps, rows.ID("admin"), id, pgtest.Now())
		return err
	}
	categorize := func(ctx context.Context, _ appusecases.ApplicationDeps, deps appusecases.CategoryDeps, id string) error {
		_, err := appusecases.SetApplicationCategories(ctx, deps, appusecases.SetApplicationCategoriesInput{ActorUserID: rows.ID("admin"), ApplicationID: id, CategoryIDs: []string{}})
		return err
	}
	disable := func(ctx context.Context, deps appusecases.ApplicationDeps, _ appusecases.CategoryDeps, id string) error {
		status, name := appdomain.ApplicationDisabled, "Renamed"
		_, err := appusecases.UpdateApplication(ctx, deps, appusecases.UpdateApplicationInput{ActorUserID: rows.ID("admin"), ApplicationID: id, Status: &status, Name: &name})
		return err
	}
	remove := func(ctx context.Context, deps appusecases.ApplicationDeps, _ appusecases.CategoryDeps, id string) error {
		return deps.Repo.Delete(ctx, tenantports.TenantID(ctx), id)
	}
	for name, tc := range map[string]struct {
		operation, concurrent operation
		wantIcon              string
		wantCategories        int
	}{
		"アイコンの登録と無効化": {upload, disable, "https://idp.example/new.png", 1},
		"アイコンの削除と無効化": {removeIcon, disable, "", 1},
		"カテゴリの変更と無効化": {categorize, disable, "https://idp.example/old.png", 0},
		"カテゴリの変更と登録":  {categorize, upload, "https://idp.example/new.png", 0},
		"アイコンの登録と削除":  {upload, remove, "", -1},
		"アイコンの削除と削除":  {removeIcon, remove, "", -1},
		"カテゴリの変更と削除":  {categorize, remove, "", -1},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := tenantContext()
			categories, apps := newCategoryDeps(t)
			apps.IconStore = testapps.Module(rows.Isolated(t)).IconStore
			category, err := appusecases.CreateCategory(ctx, categories, appusecases.CreateCategoryInput{ActorUserID: rows.ID("admin"), Name: "Work"})
			if err != nil {
				t.Fatal(err)
			}
			app := &appdomain.Application{
				TenantID: tenantports.TenantID(ctx), ID: rows.ID("racing-app"), Name: "Original", Kind: appdomain.ApplicationWeblink,
				Status: appdomain.ApplicationActive, LaunchURL: "https://app.example", IconURL: "https://idp.example/old.png",
				CategoryIDs: []string{category.ID}, CreatedAt: pgtest.Now(), UpdatedAt: pgtest.Now(),
			}
			if err := apps.Repo.Create(ctx, app); err != nil {
				t.Fatal(err)
			}
			racing := appChangedAfterLoad{apps.Repo, &once{func() {
				if err := tc.concurrent(ctx, apps, categories, app.ID); err != nil {
					t.Fatal(err)
				}
			}}}
			racingApps, racingCategories := apps, categories
			racingApps.Repo, racingCategories.AppRepo = racing, racing
			err = tc.operation(ctx, racingApps, racingCategories, app.ID)
			got, findErr := apps.Repo.FindByID(ctx, app.TenantID, app.ID)
			if findErr != nil {
				t.Fatal(findErr)
			}
			if tc.wantCategories < 0 {
				if err == nil || got != nil {
					t.Fatalf("削除したアプリケーションの操作 = %v, stored = %+v", err, got)
				}
				return
			}
			if err != nil || got == nil {
				t.Fatalf("operation = %v, stored = %+v", err, got)
			}
			if got.IconURL != tc.wantIcon || len(got.CategoryIDs) != tc.wantCategories {
				t.Fatalf("stored = %+v, want icon=%q categories=%d", got, tc.wantIcon, tc.wantCategories)
			}
			disabled := slices.Contains([]string{"アイコンの登録と無効化", "アイコンの削除と無効化", "カテゴリの変更と無効化"}, name)
			if disabled && (got.Status != appdomain.ApplicationDisabled || got.Name != "Renamed") {
				t.Fatalf("無効化と名前の変更が取り消された: %+v", got)
			}
		})
	}
}

// categoryChangedAfterLoad は、操作がカテゴリを読んだ直後に、別の操作を一度だけ確定させる。
type categoryChangedAfterLoad struct {
	appports.ApplicationCategoryRepository
	*once
}

func (r categoryChangedAfterLoad) FindByID(ctx context.Context, tenantID, id string) (*appdomain.ApplicationCategory, error) {
	category, err := r.ApplicationCategoryRepository.FindByID(ctx, tenantID, id)
	r.fire()
	return category, err
}

// Update は行を固定して読むので、割り込む操作は固定の前に確定させる。
func (r categoryChangedAfterLoad) Update(ctx context.Context, tenantID, id string, change func(*appdomain.ApplicationCategory) (bool, error)) (*appdomain.ApplicationCategory, error) {
	r.fire()
	return r.ApplicationCategoryRepository.Update(ctx, tenantID, id, change)
}

//spec:covers REQ-APPLICATION-015: カテゴリの更新が、同時に確定した別の項目の更新と削除を取り消さないこと。
func TestUpdateCategoryKeepsAConcurrentChange(t *testing.T) {
	ctx := tenantContext()
	for _, deleted := range []bool{false, true} {
		deps, _ := newCategoryDeps(t)
		category, err := appusecases.CreateCategory(ctx, deps, appusecases.CreateCategoryInput{ActorUserID: rows.ID("admin"), Name: "Work"})
		if err != nil {
			t.Fatal(err)
		}
		racing := deps
		racing.Repo = categoryChangedAfterLoad{deps.Repo, &once{func() {
			position := 7
			var err error
			if deleted {
				err = appusecases.DeleteCategory(ctx, deps, rows.ID("admin"), category.ID, pgtest.Now())
			} else {
				_, err = appusecases.UpdateCategory(ctx, deps, appusecases.UpdateCategoryInput{ActorUserID: rows.ID("admin"), CategoryID: category.ID, Position: &position})
			}
			if err != nil {
				t.Fatal(err)
			}
		}}}
		name := "Renamed"
		_, err = appusecases.UpdateCategory(ctx, racing, appusecases.UpdateCategoryInput{ActorUserID: rows.ID("admin"), CategoryID: category.ID, Name: &name})
		got, findErr := deps.Repo.FindByID(ctx, category.TenantID, category.ID)
		if findErr != nil {
			t.Fatal(findErr)
		}
		if deleted {
			if !errors.Is(err, appusecases.ErrCategoryNotFound) || got != nil {
				t.Errorf("削除したカテゴリの更新 = %v, stored = %+v", err, got)
			}
			continue
		}
		if err != nil || got == nil || got.Name != "Renamed" || got.Position != 7 {
			t.Errorf("UpdateCategory = %v, stored = %+v, want Renamed at 7", err, got)
		}
	}
}
