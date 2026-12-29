package usecases_test

// 主要ユースケース追跡: REQ-APPLICATION-007。

// 管理者向け Application 操作 (Update / Delete / Icon / Binding / Assignment) の
// 未カバー分岐 (エラーパス・冪等・検証失敗) を補う。

import (
	"context"
	"errors"
	"testing"
	"time"

	testapps "github.com/ambi/idmagic/idmagic/application/testing_applications"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appports "github.com/ambi/idmagic/idmagic/application/ports"
	appusecases "github.com/ambi/idmagic/idmagic/application/usecases"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

func fullAppDeps(t *testing.T) appusecases.ApplicationDeps {
	t.Helper()
	t.Helper()
	return appusecases.ApplicationDeps{
		Repo:           appRepo(t),
		IconStore:      testapps.Module(rows.Isolated(t)).IconStore,
		AssignmentRepo: assignmentRepo(t),
		PolicyRepo:     signInPolicies(t).ApplicationRepo,
		QuotaRepo:      tenancy.NewQuotaRepository(rows.Isolated(t)),
	}
}

func seedApp(ctx context.Context, t *testing.T, deps appusecases.ApplicationDeps, name string) *appdomain.Application {
	t.Helper()
	app, err := appusecases.CreateApplication(ctx, deps, appusecases.CreateApplicationInput{
		ActorUserID: rows.ID("admin"), Name: name, Kind: appdomain.ApplicationFederated, Protocol: &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: "test-client"},
	})
	if err != nil {
		t.Fatalf("seed app: %v", err)
	}
	return app
}

// TestCreateApplication_rejectsWhenHardQuotaExceeded is a
// test for the SCL scenario "Hard Quota を超過したリソース作成は拒否される"
// (docs/modules/tenancy/), applied to the applications resource.
func TestCreateApplication_rejectsWhenHardQuotaExceeded(t *testing.T) {
	ctx := tenantContext()
	deps := fullAppDeps(t)
	limit := 1
	if err := deps.QuotaRepo.SetQuota(ctx, rows.ID("acme"), &tenancydomain.TenantQuota{Applications: &limit}); err != nil {
		t.Fatalf("SetQuota: %v", err)
	}
	seedApp(ctx, t, deps, "app-one")
	_, err := appusecases.CreateApplication(ctx, deps, appusecases.CreateApplicationInput{
		ActorUserID: rows.ID("admin"), Name: "app-two", Kind: appdomain.ApplicationFederated, Protocol: &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: "test-client"},
	})
	var qErr *tenancydomain.QuotaExceededError
	if !errors.As(err, &qErr) {
		t.Fatalf("expected *domain.QuotaExceededError, got %v", err)
	}
	if qErr.Resource != tenancydomain.ResourceApplications {
		t.Fatalf("unexpected resource: %s", qErr.Resource)
	}
}

// TestDeleteApplication_decrementsQuotaUsage is a test:
// deleting an application must free its quota slot so a subsequent create at
// the same limit succeeds.
func TestDeleteApplication_decrementsQuotaUsage(t *testing.T) {
	ctx := tenantContext()
	deps := fullAppDeps(t)
	limit := 1
	if err := deps.QuotaRepo.SetQuota(ctx, rows.ID("acme"), &tenancydomain.TenantQuota{Applications: &limit}); err != nil {
		t.Fatalf("SetQuota: %v", err)
	}
	app := seedApp(ctx, t, deps, "app-one")
	if err := appusecases.DeleteApplication(ctx, deps, rows.ID("admin"), app.ID, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if _, err := appusecases.CreateApplication(ctx, deps, appusecases.CreateApplicationInput{
		ActorUserID: rows.ID("admin"), Name: "app-two", Kind: appdomain.ApplicationFederated, Protocol: &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: "test-client"},
	}); err != nil {
		t.Fatalf("expected create to succeed after delete freed quota, got %v", err)
	}
}

func TestUpdateApplicationChangesAndNoop(t *testing.T) {
	ctx := tenantContext()
	deps := fullAppDeps(t)
	app := seedApp(ctx, t, deps, "Payroll")

	// name を変更すると changed が立ち保存される。
	newName := "Payroll v2"
	updated, err := appusecases.UpdateApplication(ctx, deps, appusecases.UpdateApplicationInput{
		ActorUserID: rows.ID("admin"), ApplicationID: app.ID, Name: &newName,
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Name != "Payroll v2" {
		t.Fatalf("name not updated: %q", updated.Name)
	}

	// 同じ値なら no-op (changed 無し) で updatedAt は据え置き。
	same := "Payroll v2"
	noop, err := appusecases.UpdateApplication(ctx, deps, appusecases.UpdateApplicationInput{
		ActorUserID: rows.ID("admin"), ApplicationID: app.ID, Name: &same,
	})
	if err != nil {
		t.Fatalf("noop update: %v", err)
	}
	if !noop.UpdatedAt.Equal(updated.UpdatedAt) {
		t.Fatalf("noop update should not bump updatedAt")
	}

	// status も更新できる。
	disabled := appdomain.ApplicationDisabled
	got, err := appusecases.UpdateApplication(ctx, deps, appusecases.UpdateApplicationInput{
		ActorUserID: rows.ID("admin"), ApplicationID: app.ID, Status: &disabled,
	})
	if err != nil {
		t.Fatalf("update status: %v", err)
	}
	if got.Status != appdomain.ApplicationDisabled {
		t.Fatalf("status not updated: %v", got.Status)
	}

	// 戻り値だけでは保存されたかどうかが分からない。保存済みの Application を
	// 読み直し、変更と選択済み protocol の両方が残っていることを確かめる。
	stored, err := deps.Repo.FindByID(ctx, rows.ID("acme"), app.ID)
	if err != nil || stored == nil {
		t.Fatalf("FindByID after update: app=%v err=%v", stored, err)
	}
	if stored.Name != "Payroll v2" || stored.Status != appdomain.ApplicationDisabled {
		t.Fatalf("stored application = %+v", stored)
	}
	if stored.Protocol == nil || stored.Protocol.Type != appdomain.ApplicationProtocolOIDC || stored.Protocol.ClientID != "test-client" {
		t.Fatalf("stored protocol = %+v", stored.Protocol)
	}
}

func TestUpdateApplicationNotFound(t *testing.T) {
	ctx := tenantContext()
	deps := fullAppDeps(t)
	name := "x"
	if _, err := appusecases.UpdateApplication(ctx, deps, appusecases.UpdateApplicationInput{
		ActorUserID: rows.ID("admin"), ApplicationID: rows.ID("ghost"), Name: &name,
	}); !errors.Is(err, appusecases.ErrApplicationNotFound) {
		t.Fatalf("expected ErrApplicationNotFound, got %v", err)
	}
	applications, err := deps.Repo.ListAll(ctx, rows.ID("acme"))
	if err != nil {
		t.Fatal(err)
	}
	if len(applications) != 0 {
		t.Fatalf("missing-application refusal changed state: %+v", applications)
	}
}

func TestDeleteApplicationRemovesAssignmentsAndPolicy(t *testing.T) {
	ctx := tenantContext()
	deps := fullAppDeps(t)
	app := seedApp(ctx, t, deps, "Payroll")

	assignDeps := appusecases.AssignmentDeps{
		Repo: deps.Repo, AssignmentRepo: deps.AssignmentRepo, SubjectDirectory: existingSubjectDirectoryFake{},
	}
	if _, err := appusecases.AssignApplication(ctx, assignDeps, appusecases.AssignApplicationInput{
		ActorUserID: rows.ID("admin"), ApplicationID: app.ID,
		SubjectType: appdomain.AssignmentSubjectUser, SubjectID: rows.ID("alice"),
	}); err != nil {
		t.Fatalf("assign: %v", err)
	}

	if err := appusecases.DeleteApplication(ctx, deps, rows.ID("admin"), app.ID, time.Time{}); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if got, _ := deps.Repo.FindByID(ctx, rows.ID("acme"), app.ID); got != nil {
		t.Fatalf("app not deleted: %+v", got)
	}
	remaining, _ := deps.AssignmentRepo.ListByApplication(ctx, rows.ID("acme"), app.ID)
	if len(remaining) != 0 {
		t.Fatalf("assignments not cascaded: %+v", remaining)
	}

	// 二重削除は not found。
	if err := appusecases.DeleteApplication(ctx, deps, rows.ID("admin"), app.ID, time.Time{}); !errors.Is(err, appusecases.ErrApplicationNotFound) {
		t.Fatalf("expected ErrApplicationNotFound on re-delete, got %v", err)
	}
}

func TestUploadAndDeleteApplicationIcon(t *testing.T) {
	ctx := tenantContext()
	deps := fullAppDeps(t)
	app := seedApp(ctx, t, deps, "Payroll")

	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	updated, err := appusecases.UploadApplicationIcon(ctx, deps, appusecases.UploadApplicationIconInput{
		ActorUserID: rows.ID("admin"), ApplicationID: app.ID, Data: png, IconURL: "/icons/x.png",
	})
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if updated.IconObjectKey == "" || updated.IconURL != "/icons/x.png" {
		t.Fatalf("icon fields not set: %+v", updated)
	}

	// フォーマット不正は拒否する。
	if _, err := appusecases.UploadApplicationIcon(ctx, deps, appusecases.UploadApplicationIconInput{
		ActorUserID: rows.ID("admin"), ApplicationID: app.ID, Data: []byte("not-an-image"),
	}); !errors.Is(err, appusecases.ErrApplicationIconFormat) {
		t.Fatalf("expected ErrApplicationIconFormat, got %v", err)
	}

	// 存在しないアプリへのアップロードは not found。
	if _, err := appusecases.UploadApplicationIcon(ctx, deps, appusecases.UploadApplicationIconInput{
		ActorUserID: rows.ID("admin"), ApplicationID: rows.ID("ghost"), Data: png,
	}); !errors.Is(err, appusecases.ErrApplicationNotFound) {
		t.Fatalf("expected ErrApplicationNotFound, got %v", err)
	}
	afterRefusals, err := deps.Repo.FindByID(ctx, rows.ID("acme"), app.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterRefusals == nil || afterRefusals.IconObjectKey != updated.IconObjectKey || afterRefusals.IconURL != updated.IconURL {
		t.Fatalf("rejected icon uploads changed the application: %+v", afterRefusals)
	}

	cleared, err := appusecases.DeleteApplicationIcon(ctx, deps, rows.ID("admin"), app.ID, time.Time{})
	if err != nil {
		t.Fatalf("delete icon: %v", err)
	}
	if cleared.IconObjectKey != "" || cleared.IconURL != "" {
		t.Fatalf("icon not cleared: %+v", cleared)
	}
	if _, err := appusecases.DeleteApplicationIcon(ctx, deps, rows.ID("admin"), rows.ID("ghost"), time.Time{}); !errors.Is(err, appusecases.ErrApplicationNotFound) {
		t.Fatalf("expected ErrApplicationNotFound on delete icon, got %v", err)
	}
}

func TestIconStoreNotConfigured(t *testing.T) {
	ctx := tenantContext()
	deps := appusecases.ApplicationDeps{Repo: appRepo(t)}
	if _, err := appusecases.UploadApplicationIcon(ctx, deps, appusecases.UploadApplicationIconInput{
		ApplicationID: rows.ID("x"), Data: []byte{0x89},
	}); err == nil {
		t.Fatal("expected error when icon store is nil (upload)")
	}
	if _, err := appusecases.DeleteApplicationIcon(ctx, deps, rows.ID("admin"), "x", time.Time{}); err == nil {
		t.Fatal("expected error when icon store is nil (delete)")
	}
}

func TestDetectApplicationIconContentType(t *testing.T) {
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	jpeg := []byte{0xff, 0xd8, 0xff, 0, 0, 0}
	webp := append([]byte("RIFF0000WEBP"), 0, 0)
	gif := []byte("GIF89a\x00\x00")
	cases := []struct {
		name string
		data []byte
		want string
	}{
		{"png", png, "image/png"},
		{"jpeg", jpeg, "image/jpeg"},
		{"webp", webp, "image/webp"},
		{"gif", gif, "image/gif"},
	}
	for _, tc := range cases {
		got, err := appusecases.DetectApplicationIconContentType(tc.data)
		if err != nil || got != tc.want {
			t.Fatalf("%s: got %q err=%v, want %q", tc.name, got, err, tc.want)
		}
	}

	if _, err := appusecases.DetectApplicationIconContentType(nil); !errors.Is(err, appusecases.ErrApplicationIconRequired) {
		t.Fatalf("empty data want ErrApplicationIconRequired, got %v", err)
	}
	big := make([]byte, appusecases.MaxApplicationIconBytes+1)
	if _, err := appusecases.DetectApplicationIconContentType(big); !errors.Is(err, appusecases.ErrApplicationIconTooLarge) {
		t.Fatalf("oversize want ErrApplicationIconTooLarge, got %v", err)
	}
	if _, err := appusecases.DetectApplicationIconContentType([]byte("plain text data")); !errors.Is(err, appusecases.ErrApplicationIconFormat) {
		t.Fatalf("unknown format want ErrApplicationIconFormat, got %v", err)
	}
}

func TestAssignmentErrorPathsAndListing(t *testing.T) {
	ctx := tenantContext()
	deps := fullAppDeps(t)
	app := seedApp(ctx, t, deps, "Payroll")
	assignDeps := appusecases.AssignmentDeps{
		Repo: deps.Repo, AssignmentRepo: deps.AssignmentRepo, SubjectDirectory: existingSubjectDirectoryFake{},
	}

	// 不明なアプリ。
	if _, err := appusecases.AssignApplication(ctx, assignDeps, appusecases.AssignApplicationInput{
		ActorUserID: rows.ID("admin"), ApplicationID: rows.ID("ghost"), SubjectType: appdomain.AssignmentSubjectUser, SubjectID: rows.ID("alice"),
	}); !errors.Is(err, appusecases.ErrApplicationNotFound) {
		t.Fatalf("expected ErrApplicationNotFound, got %v", err)
	}
	// 不正な subject type。
	if _, err := appusecases.AssignApplication(ctx, assignDeps, appusecases.AssignApplicationInput{
		ActorUserID: rows.ID("admin"), ApplicationID: app.ID, SubjectType: "nope", SubjectID: rows.ID("alice"),
	}); !errors.Is(err, appusecases.ErrInvalidSubjectType) {
		t.Fatalf("expected ErrInvalidSubjectType, got %v", err)
	}
	// 空 subject id。
	if _, err := appusecases.AssignApplication(ctx, assignDeps, appusecases.AssignApplicationInput{
		ActorUserID: rows.ID("admin"), ApplicationID: app.ID, SubjectType: appdomain.AssignmentSubjectUser, SubjectID: "  ",
	}); !errors.Is(err, appusecases.ErrSubjectRequired) {
		t.Fatalf("expected ErrSubjectRequired, got %v", err)
	}
	// 不正な visibility。
	if _, err := appusecases.AssignApplication(ctx, assignDeps, appusecases.AssignApplicationInput{
		ActorUserID: rows.ID("admin"), ApplicationID: app.ID, SubjectType: appdomain.AssignmentSubjectUser,
		SubjectID: rows.ID("alice"), Visibility: "weird",
	}); !errors.Is(err, appusecases.ErrInvalidVisibility) {
		t.Fatalf("expected ErrInvalidVisibility, got %v", err)
	}

	// 正常割当のあと ListAssignments で確認。
	if _, err := appusecases.AssignApplication(ctx, assignDeps, appusecases.AssignApplicationInput{
		ActorUserID: rows.ID("admin"), ApplicationID: app.ID, SubjectType: appdomain.AssignmentSubjectUser, SubjectID: rows.ID("alice"),
	}); err != nil {
		t.Fatalf("assign: %v", err)
	}
	list, err := appusecases.ListAssignments(ctx, assignDeps, app.ID, "", "", 100)
	if err != nil || len(list) != 1 {
		t.Fatalf("list assignments = %d err=%v", len(list), err)
	}
	if _, err := appusecases.ListAssignments(ctx, assignDeps, rows.ID("ghost"), "", "", 100); !errors.Is(err, appusecases.ErrApplicationNotFound) {
		t.Fatalf("expected ErrApplicationNotFound, got %v", err)
	}

	// Unassign。
	if err := appusecases.UnassignApplication(ctx, assignDeps, rows.ID("admin"), app.ID,
		appdomain.AssignmentSubjectUser, rows.ID("alice"), time.Time{}); err != nil {
		t.Fatalf("unassign: %v", err)
	}
	list, _ = appusecases.ListAssignments(ctx, assignDeps, app.ID, "", "", 100)
	if len(list) != 0 {
		t.Fatalf("unassign left %d assignments", len(list))
	}
}

func TestDeleteApplicationErrors(t *testing.T) {
	ctx := tenantContext()
	deps := fullAppDeps(t)

	// Delete non-existent app
	err := appusecases.DeleteApplication(ctx, deps, rows.ID("admin"), rows.ID("ghost"), time.Time{})
	if !errors.Is(err, appusecases.ErrApplicationNotFound) {
		t.Fatalf("expected ErrApplicationNotFound, got %v", err)
	}
	applications, listErr := deps.Repo.ListAll(ctx, rows.ID("acme"))
	if listErr != nil {
		t.Fatal(listErr)
	}
	if len(applications) != 0 {
		t.Fatalf("missing-application delete changed state: %+v", applications)
	}
}

func TestCreateApplicationWithNilEmit(t *testing.T) {
	ctx := tenantContext()
	deps := appusecases.ApplicationDeps{
		Repo: appRepo(t),
		Emit: nil,
	}
	_, err := appusecases.CreateApplication(ctx, deps, appusecases.CreateApplicationInput{
		ActorUserID: rows.ID("admin"), Name: "No Emit App", Kind: appdomain.ApplicationWeblink, LaunchURL: "https://example.com",
	})
	if err != nil {
		t.Fatalf("failed: %v", err)
	}
}

func TestCreateApplicationWithEmit(t *testing.T) {
	ctx := tenantContext()
	var emitted bool
	deps := appusecases.ApplicationDeps{
		Repo: appRepo(t),
		Emit: func(event spec.DomainEvent) {
			emitted = true
		},
	}
	_, err := appusecases.CreateApplication(ctx, deps, appusecases.CreateApplicationInput{
		ActorUserID: rows.ID("admin"), Name: "Emit App", Kind: appdomain.ApplicationWeblink, LaunchURL: "https://example.com",
	})
	if err != nil {
		t.Fatalf("failed: %v", err)
	}
	if !emitted {
		t.Fatalf("expected event to be emitted")
	}
}

func TestUpdateApplicationValidationErrors(t *testing.T) {
	ctx := tenantContext()
	deps := fullAppDeps(t)
	app := seedApp(ctx, t, deps, "CRM")

	// Update to empty name (validation error)
	emptyName := "  "
	_, err := appusecases.UpdateApplication(ctx, deps, appusecases.UpdateApplicationInput{
		ActorUserID: rows.ID("admin"), ApplicationID: app.ID, Name: &emptyName,
	})
	if err == nil {
		t.Fatalf("expected validation error for empty name")
	}
}

func TestUploadApplicationIconWithEmptyObjectKey(t *testing.T) {
	ctx := tenantContext()
	deps := fullAppDeps(t)
	app := seedApp(ctx, t, deps, "CRM")

	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	updated, err := appusecases.UploadApplicationIcon(ctx, deps, appusecases.UploadApplicationIconInput{
		ActorUserID: rows.ID("admin"), ApplicationID: app.ID, ObjectKey: "", Data: png, IconURL: "https://example.com/icon.png",
	})
	if err != nil {
		t.Fatalf("failed to upload icon: %v", err)
	}
	if updated.IconObjectKey == "" {
		t.Fatalf("expected generated UUID for empty ObjectKey")
	}
}

func TestApplicationIconUsecasesNilStoreErrors(t *testing.T) {
	ctx := tenantContext()
	deps := fullAppDeps(t)
	deps.IconStore = nil // Set to nil to test the error paths
	app := seedApp(ctx, t, deps, "CRM")

	// Upload icon with nil store
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	_, err := appusecases.UploadApplicationIcon(ctx, deps, appusecases.UploadApplicationIconInput{
		ActorUserID: rows.ID("admin"), ApplicationID: app.ID, Data: png,
	})
	if err == nil || err.Error() != "application icon store is not configured" {
		t.Fatalf("expected store not configured error, got %v", err)
	}

	// Delete icon with nil store
	_, err = appusecases.DeleteApplicationIcon(ctx, deps, rows.ID("admin"), app.ID, time.Time{})
	if err == nil || err.Error() != "application icon store is not configured" {
		t.Fatalf("expected store not configured error, got %v", err)
	}
}

func TestListMyApplicationsFiltering(t *testing.T) {
	ctx := tenantContext()
	deps := fullAppDeps(t)

	// 1. Service App (should be excluded)
	serviceApp, _ := appusecases.CreateApplication(ctx, deps, appusecases.CreateApplicationInput{
		ActorUserID: rows.ID("admin"), Name: "Service App", Kind: appdomain.ApplicationService,
		Protocol: &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: "service-client"},
	})
	_, _ = appusecases.AssignApplication(ctx, appusecases.AssignmentDeps{Repo: deps.Repo, AssignmentRepo: deps.AssignmentRepo, SubjectDirectory: existingSubjectDirectoryFake{}}, appusecases.AssignApplicationInput{
		ActorUserID: rows.ID("admin"), ApplicationID: serviceApp.ID, SubjectType: appdomain.AssignmentSubjectUser, SubjectID: rows.ID("alice"),
	})

	// 2. Disabled App (should be excluded)
	disabledApp, _ := appusecases.CreateApplication(ctx, deps, appusecases.CreateApplicationInput{
		ActorUserID: rows.ID("admin"), Name: "Disabled App", Kind: appdomain.ApplicationFederated, Protocol: &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: "disabled-client"},
	})
	disabled := appdomain.ApplicationDisabled
	_, _ = appusecases.UpdateApplication(ctx, deps, appusecases.UpdateApplicationInput{
		ActorUserID: rows.ID("admin"), ApplicationID: disabledApp.ID, Status: &disabled,
	})
	_, _ = appusecases.AssignApplication(ctx, appusecases.AssignmentDeps{Repo: deps.Repo, AssignmentRepo: deps.AssignmentRepo, SubjectDirectory: existingSubjectDirectoryFake{}}, appusecases.AssignApplicationInput{
		ActorUserID: rows.ID("admin"), ApplicationID: disabledApp.ID, SubjectType: appdomain.AssignmentSubjectUser, SubjectID: rows.ID("alice"),
	})

	// 3. Normal App with multiple assignments (should be deduped)
	normalApp, _ := appusecases.CreateApplication(ctx, deps, appusecases.CreateApplicationInput{
		ActorUserID: rows.ID("admin"), Name: "Normal App", Kind: appdomain.ApplicationFederated, Protocol: &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: "normal-client"},
	})
	// assign to user "alice"
	_, _ = appusecases.AssignApplication(ctx, appusecases.AssignmentDeps{Repo: deps.Repo, AssignmentRepo: deps.AssignmentRepo, SubjectDirectory: existingSubjectDirectoryFake{}}, appusecases.AssignApplicationInput{
		ActorUserID: rows.ID("admin"), ApplicationID: normalApp.ID, SubjectType: appdomain.AssignmentSubjectUser, SubjectID: rows.ID("alice"),
	})
	// assign to group "alice-group"
	_, _ = appusecases.AssignApplication(ctx, appusecases.AssignmentDeps{Repo: deps.Repo, AssignmentRepo: deps.AssignmentRepo, SubjectDirectory: existingSubjectDirectoryFake{}}, appusecases.AssignApplicationInput{
		ActorUserID: rows.ID("admin"), ApplicationID: normalApp.ID, SubjectType: appdomain.AssignmentSubjectGroup, SubjectID: rows.ID("alice-group"),
	})
	subjectsWithGroup := []appports.SubjectRef{
		{Type: appdomain.AssignmentSubjectUser, ID: rows.ID("alice")},
		{Type: appdomain.AssignmentSubjectGroup, ID: rows.ID("alice-group")},
	}

	apps, err := appusecases.ListMyApplications(ctx, appusecases.AssignmentDeps{Repo: deps.Repo, AssignmentRepo: deps.AssignmentRepo}, subjectsWithGroup)
	if err != nil {
		t.Fatalf("ListMyApplications: %v", err)
	}

	// Should only contain normalApp (1 item)
	if len(apps) != 1 || apps[0].ID != normalApp.ID {
		t.Fatalf("expected only 1 normal app, got: %d apps", len(apps))
	}
}

type errorAppRepo struct {
	appports.ApplicationRepository
}

func (e errorAppRepo) FindByID(ctx context.Context, tenantID, id string) (*appdomain.Application, error) {
	return nil, errors.New("database error")
}

func (e errorAppRepo) Save(ctx context.Context, app *appdomain.Application) error {
	return errors.New("database error")
}

func (e errorAppRepo) Create(ctx context.Context, app *appdomain.Application) error {
	return errors.New("database error")
}

func (e errorAppRepo) Update(context.Context, string, string, func(*appdomain.Application) (*appdomain.Application, error)) (*appdomain.Application, error) {
	return nil, errors.New("database error")
}

func (e errorAppRepo) Delete(ctx context.Context, tenantID, id string) error {
	return errors.New("database error")
}

type errorAssignmentRepo struct {
	appports.AssignmentRepository
}

func (e errorAssignmentRepo) ListBySubjects(ctx context.Context, tenantID string, subjects []appports.SubjectRef) ([]*appdomain.ApplicationAssignment, error) {
	return nil, errors.New("database error")
}

func (e errorAssignmentRepo) ListByApplication(ctx context.Context, tenantID, appID string) ([]*appdomain.ApplicationAssignment, error) {
	return nil, errors.New("database error")
}

func (e errorAssignmentRepo) DeleteByApplication(ctx context.Context, tenantID, appID string) error {
	return errors.New("database error")
}

func (e errorAssignmentRepo) Save(ctx context.Context, a *appdomain.ApplicationAssignment) error {
	return errors.New("database error")
}

func TestUsecaseDatabaseErrors(t *testing.T) {
	ctx := tenantContext()
	errRepo := errorAppRepo{}
	errAssignRepo := errorAssignmentRepo{}

	// 1. CreateApplication save error
	_, err := appusecases.CreateApplication(ctx, appusecases.ApplicationDeps{Repo: errRepo}, appusecases.CreateApplicationInput{
		Name: "Test App", Kind: appdomain.ApplicationWeblink, LaunchURL: "https://example.com",
	})
	if err == nil || err.Error() != "database error" {
		t.Fatalf("expected database error, got %v", err)
	}

	// 2. UpdateApplication find error
	name := "New Name"
	_, err = appusecases.UpdateApplication(ctx, appusecases.ApplicationDeps{Repo: errRepo}, appusecases.UpdateApplicationInput{
		ApplicationID: rows.ID("app-1"), Name: &name,
	})
	if err == nil || err.Error() != "database error" {
		t.Fatalf("expected database error, got %v", err)
	}

	// 3. DeleteApplication find error
	err = appusecases.DeleteApplication(ctx, appusecases.ApplicationDeps{Repo: errRepo}, rows.ID("admin"), "app-1", time.Time{})
	if err == nil || err.Error() != "database error" {
		t.Fatalf("expected database error, got %v", err)
	}

	// 4. AssignApplication find error
	_, err = appusecases.AssignApplication(ctx, appusecases.AssignmentDeps{Repo: errRepo, AssignmentRepo: errAssignRepo}, appusecases.AssignApplicationInput{
		ApplicationID: rows.ID("app-1"), SubjectType: appdomain.AssignmentSubjectUser, SubjectID: rows.ID("alice"),
	})
	if err == nil || err.Error() != "database error" {
		t.Fatalf("expected database error, got %v", err)
	}

	// 5. ListAssignments find error
	_, err = appusecases.ListAssignments(ctx, appusecases.AssignmentDeps{Repo: errRepo, AssignmentRepo: errAssignRepo}, "app-1", "", "", 100)
	if err == nil || err.Error() != "database error" {
		t.Fatalf("expected database error, got %v", err)
	}

	// 8. ListMyApplications list error
	_, err = appusecases.ListMyApplications(ctx, appusecases.AssignmentDeps{Repo: errRepo, AssignmentRepo: errAssignRepo}, []appports.SubjectRef{{Type: appdomain.AssignmentSubjectUser, ID: rows.ID("alice")}})
	if err == nil || err.Error() != "database error" {
		t.Fatalf("expected database error, got %v", err)
	}
}
