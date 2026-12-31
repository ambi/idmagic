package server_http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	"github.com/ambi/idmagic/idmagic/audit"

	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/jobs"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"

	"github.com/ambi/idmagic/idmagic/tenancy"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	"github.com/labstack/echo/v5"
)

// controlPlaneBoundaryServer は、Jobs と Audit を結線し、両方に 2 テナント分の記録を置いたサーバーである。
type controlPlaneBoundaryServer struct {
	e              *echo.Echo
	jobs           jobsports.JobRepository
	otherJob       *jobsdomain.Job
	otherAuditID   string
	controlAuditID string
}

func newControlPlaneBoundaryServer(t *testing.T, actor *userdomain.User) *controlPlaneBoundaryServer {
	t.Helper()
	now := time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC)
	tenants := tenancy.NewPostgresModule(rows.Isolated(t)).TenantRepo
	for _, tenant := range []*tenancydomain.Tenant{
		{ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm, DisplayName: "Default", Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now},
		{ID: rows.ID("acme"), Realm: "acme", DisplayName: "Acme", Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now},
	} {
		if err := testing_tenant.Put(t.Context(), tenants, tenant); err != nil {
			t.Fatal(err)
		}
	}

	users := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	mustSave(t, testing_put.User(context.Background(), users, actor))

	jobStore := jobs.NewPostgresModule(rows.Isolated(t)).Repo
	lane, ok := jobsdomain.LaneFor(jobsdomain.KindNoopEcho)
	if !ok {
		t.Fatal("noop_echo の実行レーンが登録されていない")
	}
	otherJob, _, err := jobStore.Enqueue(t.Context(), jobsports.EnqueueInput{
		TenantID: rows.ID("acme"), Kind: jobsdomain.KindNoopEcho, Lane: lane,
		Params: json.RawMessage(`{"message":"other tenant"}`), MaxAttempts: 3, RunAt: now, Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := jobStore.Enqueue(t.Context(), jobsports.EnqueueInput{
		TenantID: tenancydomain.DefaultTenantID, Kind: jobsdomain.KindNoopEcho, Lane: lane,
		Params: json.RawMessage(`{"message":"control plane"}`), MaxAttempts: 3, RunAt: now.Add(time.Minute), Now: now,
	}); err != nil {
		t.Fatal(err)
	}

	// 監査イベントは 2 テナント分置く。横断参照が「全件返っているか」ではなく
	// 「他テナントの記録が現に混じるか」で判定できるようにするためである。
	auditStore := audit.NewPostgresModule(rows.Isolated(t)).AuditEventRepo
	for _, rec := range []*auditports.AuditEventRecord{
		{ID: rows.ID("audit-acme"), TenantID: rows.ID("acme"), Type: "UserCreated", OccurredAt: now},
		{ID: rows.ID("audit-control"), TenantID: tenancydomain.DefaultTenantID, Type: "UserCreated", OccurredAt: now.Add(time.Minute)},
	} {
		if err := auditStore.Append(t.Context(), rec); err != nil {
			t.Fatal(err)
		}
	}

	emit := func(spec.DomainEvent) {}
	e := echo.New()
	Register(e, Deps{
		Issuer: "http://idp.test", Contract: spec.CurrentRuntimeContract(),
		TenantRepo: tenants, UserRepo: users, Authentication: authentication.Module{AuthnResolver: &fixedAuthnResolver{sub: actor.ID}},
		Emit:  emit,
		Jobs:  jobs.Module{Repo: jobStore, Canceler: jobs.NewCanceler(jobStore, tenancy.NewPostgresModule(rows.Isolated(t)).QuotaRepo, emit)},
		Audit: audit.Module{AuditEventRepo: auditStore},
	})
	return &controlPlaneBoundaryServer{
		e: e, jobs: jobStore, otherJob: otherJob, otherAuditID: rows.ID("audit-acme"), controlAuditID: rows.ID("audit-control"),
	}
}

// systemConsoleOrigin は、システムコンソールの要求が提示する Origin である。
const systemConsoleOrigin = "http://idp.test"

// withSystemConsoleCSRF は、システムコンソールの要求に Origin と double-submit の CSRF
// トークンを揃える。
func withSystemConsoleCSRF(token string) func(*http.Request) {
	return func(req *http.Request) {
		req.Header.Set("Origin", systemConsoleOrigin)
		req.AddCookie(&http.Cookie{Name: support.CSRFCookie, Value: token})
		req.Header.Set(support.CSRFHeader, token)
	}
}

func controlPlaneTestUser(id, tenantID string, roles ...string) *userdomain.User {
	now := time.Date(2026, 9, 3, 0, 0, 0, 0, time.UTC)
	return &userdomain.User{
		ID: id, TenantID: tenantID, PreferredUsername: id, PasswordHash: "unused", Roles: roles,
		CreatedAt: now, UpdatedAt: now,
	}
}

func getControlPlaneBoundary(e *echo.Echo, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, http.NoBody))
	return rec
}

// browserPost はブラウザー経路の変更操作を、CSRF トークンと Origin を揃えて送る。
func browserPost(t *testing.T, e *echo.Echo, path string) *httptest.ResponseRecorder {
	t.Helper()
	realmPrefix, _, _ := strings.Cut(path, "/api/")
	account := getControlPlaneBoundary(e, realmPrefix+"/api/auth/account")
	if account.Code != http.StatusOK {
		t.Fatalf("account status = %d, body = %s", account.Code, account.Body.String())
	}
	var accountBody struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.Unmarshal(account.Body.Bytes(), &accountBody); err != nil {
		t.Fatal(err)
	}
	cookies := account.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("CSRF cookie が返らなかった")
	}
	req := httptest.NewRequest(http.MethodPost, path, http.NoBody)
	req.Header.Set("Origin", "http://idp.test")
	req.Header.Set("X-Csrf-Token", accountBody.CSRFToken)
	req.AddCookie(cookies[0])
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

// どのテナントの記録も観測できない。
//
//spec:covers EX-AUDIT-007-02, EX-JOBS-015-02, EX-SYSTEM-020-03: 制御面主体でない実行者はシステム経路から
func TestSystemRoutesRefuseNonControlPlaneActor(t *testing.T) {
	t.Parallel()
	srv := newControlPlaneBoundaryServer(t, controlPlaneTestUser(rows.ID("acme-operator"), rows.ID("acme"), "system_admin", "admin"))

	for _, path := range []string{
		"/realms/acme/api/admin/v1/system/audit-events",
		"/realms/acme/api/admin/v1/system/audit-events/export",
		"/realms/acme/api/admin/v1/system/audit-events/" + srv.otherAuditID,
		"/realms/acme/api/admin/v1/system/jobs",
		"/realms/acme/api/admin/v1/system/jobs/" + srv.otherJob.ID,
	} {
		rec := getControlPlaneBoundary(srv.e, path)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s status = %d, want %d; body = %s", path, rec.Code, http.StatusForbidden, rec.Body.String())
		}
		for _, leaked := range []string{srv.otherAuditID, srv.controlAuditID, srv.otherJob.ID} {
			if strings.Contains(rec.Body.String(), leaked) {
				t.Errorf("%s refusal body leaked %q: %s", path, leaked, rec.Body.String())
			}
		}
	}
}

// REQ-JOBS-012、REQ-JOBS-013 のテナント境界をこの経路で確かめる。
// 要求先テナントへ閉じる。横断を求める入力を添えても範囲は変わらない。
//
//spec:covers EX-JOBS-012-04, EX-JOBS-013-05, EX-SYSTEM-020-01: テナント管理経路は制御面主体に対しても
func TestTenantAdminApisStayInsideRequestTenant(t *testing.T) {
	t.Parallel()
	srv := newControlPlaneBoundaryServer(t,
		controlPlaneTestUser(rows.ID("control-operator"), tenancydomain.DefaultTenantID, "system_admin", "admin"))

	list := getControlPlaneBoundary(srv.e, "/realms/default/api/admin/v1/jobs?all_tenants=true")
	if list.Code != http.StatusOK {
		t.Fatalf("list status = %d, body = %s", list.Code, list.Body.String())
	}
	if strings.Contains(list.Body.String(), srv.otherJob.ID) {
		t.Errorf("tenant listing crossed into another tenant's job %q: %s", srv.otherJob.ID, list.Body.String())
	}

	events := getControlPlaneBoundary(srv.e, "/realms/default/api/admin/v1/audit-events?all_tenants=true")
	if events.Code != http.StatusOK {
		t.Fatalf("audit status = %d, body = %s", events.Code, events.Body.String())
	}
	if strings.Contains(events.Body.String(), srv.otherAuditID) {
		t.Errorf("tenant search crossed into another tenant's audit event %q: %s", srv.otherAuditID, events.Body.String())
	}

	detail := getControlPlaneBoundary(srv.e, "/realms/default/api/admin/v1/jobs/"+srv.otherJob.ID)
	if detail.Code != http.StatusNotFound {
		t.Errorf("cross-tenant detail status = %d, want %d; body = %s", detail.Code, http.StatusNotFound, detail.Body.String())
	}
	auditDetail := getControlPlaneBoundary(srv.e, "/realms/default/api/admin/v1/audit-events/"+srv.otherAuditID)
	if auditDetail.Code != http.StatusNotFound {
		t.Errorf("cross-tenant audit detail status = %d, want %d; body = %s",
			auditDetail.Code, http.StatusNotFound, auditDetail.Body.String())
	}

	// UUID でない ID も、保存先の型の誤りではなく不在として返す。
	if malformed := getControlPlaneBoundary(srv.e, "/realms/default/api/admin/v1/audit-events/not-a-uuid"); malformed.Code != http.StatusNotFound {
		t.Errorf("malformed audit id status = %d, want %d; body = %s", malformed.Code, http.StatusNotFound, malformed.Body.String())
	}

	cancel := browserPost(t, srv.e, "/realms/default/api/admin/v1/jobs/"+srv.otherJob.ID+"/cancel")
	if cancel.Code != http.StatusNotFound {
		t.Errorf("cross-tenant cancel status = %d, want %d; body = %s", cancel.Code, http.StatusNotFound, cancel.Body.String())
	}
	got, err := srv.jobs.Get(t.Context(), srv.otherJob.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status == jobsdomain.StatusCanceled {
		t.Fatalf("tenant route canceled another tenant's job %q", srv.otherJob.ID)
	}
}
