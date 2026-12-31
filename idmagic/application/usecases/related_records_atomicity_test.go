package usecases_test

import (
	"slices"
	"testing"
	"time"

	appusecases "github.com/ambi/idmagic/idmagic/application/usecases"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
)

//spec:covers REQ-APPLICATION-015: カテゴリの削除とアプリケーションの参照の除去のどちらかを保存できなければ両方を元のまま残し、イベントも発行せず、やり直しで両方が消えること。
func TestCategoryIsDeletedTogetherWithItsReferences(t *testing.T) {
	for name, refused := range map[string]struct{ operation, table string }{
		"カテゴリを消せない": {"DELETE", "application_categories"},
		"参照を外せない":   {"UPDATE", "applications"},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := tenantContext()
			deps, _ := newCategoryDeps(t)
			app := seedApp(ctx, t, fullAppDeps(t), "Payroll")
			category, err := appusecases.CreateCategory(ctx, deps, appusecases.CreateCategoryInput{ActorUserID: rows.ID("admin"), Name: "Work"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := appusecases.SetApplicationCategories(ctx, deps, appusecases.SetApplicationCategoriesInput{
				ActorUserID: rows.ID("admin"), ApplicationID: app.ID, CategoryIDs: []string{category.ID},
			}); err != nil {
				t.Fatal(err)
			}
			events := 0
			deps.Emit = func(spec.DomainEvent) { events++ }
			assertPresent := func(want bool) {
				t.Helper()
				kept, err := deps.Repo.FindByID(ctx, rows.ID("acme"), category.ID)
				if err != nil {
					t.Fatal(err)
				}
				current, err := deps.AppRepo.FindByID(ctx, rows.ID("acme"), app.ID)
				if err != nil {
					t.Fatal(err)
				}
				referenced := slices.Contains(current.CategoryIDs, category.ID)
				if (kept != nil) != want || referenced != want || (events == 0) != want {
					t.Fatalf("category=%v referenced=%v events=%d、残っているべきか=%v", kept != nil, referenced, events, want)
				}
			}

			restore := rows.RefuseWrites(t, rows.Isolated(t), refused.operation, refused.table)
			if err := appusecases.DeleteCategory(ctx, deps, rows.ID("admin"), category.ID, time.Time{}); err == nil {
				t.Fatal("保存を拒んだのに削除が成功した")
			}
			assertPresent(true)

			restore()
			if err := appusecases.DeleteCategory(ctx, deps, rows.ID("admin"), category.ID, time.Time{}); err != nil {
				t.Fatalf("やり直した削除: %v", err)
			}
			assertPresent(false)
		})
	}
}

//spec:covers REQ-APPLICATION-008: アプリケーションの参照を変えられなければ、登録では画像を残さず、削除では画像を消さず、参照のない画像も画像のない参照も作らないこと。
func TestIconChangesTogetherWithItsReference(t *testing.T) {
	ctx := tenantContext()
	deps := fullAppDeps(t)
	app := seedApp(ctx, t, deps, "Payroll")
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	upload := func(key string) error {
		_, err := appusecases.UploadApplicationIcon(ctx, deps, appusecases.UploadApplicationIconInput{
			ActorUserID: rows.ID("admin"), ApplicationID: app.ID, ObjectKey: key, Data: png, IconURL: "/icons/" + key,
		})
		return err
	}
	assertIcon := func(key string, stored bool, reference string) {
		t.Helper()
		icon, err := deps.IconStore.Find(ctx, rows.ID("acme"), app.ID, key)
		if err != nil {
			t.Fatal(err)
		}
		current, err := deps.Repo.FindByID(ctx, rows.ID("acme"), app.ID)
		if err != nil {
			t.Fatal(err)
		}
		if (icon != nil) != stored || current.IconObjectKey != reference {
			t.Fatalf("画像 %s=%v 参照=%q、%v と %q のはず", key, icon != nil, current.IconObjectKey, stored, reference)
		}
	}
	key := rows.ID("icon")

	restore := rows.RefuseWrites(t, rows.Isolated(t), "UPDATE", "applications")
	if err := upload(key); err == nil {
		t.Fatal("参照を変えられないのに登録が成功した")
	}
	assertIcon(key, false, "")
	restore()
	if err := upload(key); err != nil {
		t.Fatalf("やり直した登録: %v", err)
	}
	assertIcon(key, true, key)

	restore = rows.RefuseWrites(t, rows.Isolated(t), "UPDATE", "applications")
	if _, err := appusecases.DeleteApplicationIcon(ctx, deps, rows.ID("admin"), app.ID, time.Time{}); err == nil {
		t.Fatal("参照を変えられないのに削除が成功した")
	}
	assertIcon(key, true, key)
	restore()
	if _, err := appusecases.DeleteApplicationIcon(ctx, deps, rows.ID("admin"), app.ID, time.Time{}); err != nil {
		t.Fatalf("やり直した削除: %v", err)
	}
	assertIcon(key, false, "")
}
