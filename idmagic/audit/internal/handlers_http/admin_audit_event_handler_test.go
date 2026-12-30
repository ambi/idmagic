package handlers_http_test

// 主要ユースケース追跡: REQ-AUDIT-001。

// SCL scenario "管理者は所属テナントの監査イベントを参照できるが別テナントは公開しない" を
// /api/admin/v1/audit-events 経由で検証する。テナント管理経路は要求元の所属テナントへ閉じ、
// 全テナント横断は /api/admin/v1/system/audit-events の制御面主体だけが到達できる
// (REQ-AUDIT-001 / REQ-AUDIT-007)。

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/ambi/idmagic/idmagic/audit"
	audithttp "github.com/ambi/idmagic/idmagic/audit/internal/handlers_http"
	auditusecases "github.com/ambi/idmagic/idmagic/audit/internal/usecases"
	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/jobs"

	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"

	"github.com/labstack/echo/v5"
)

type fakeAuthnResolver struct {
	ctx *authdomain.AuthenticationContext
}

func (f *fakeAuthnResolver) Resolve(_ context.Context, _ authdomain.Headers) (*authdomain.AuthenticationContext, error) {
	return f.ctx, nil
}

// singleTenantRepo は指定 ID の Active テナントだけを返す最小の TenantRepository。
type singleTenantRepo struct {
	tenant *tenancydomain.Tenant
}

func newSingleTenantRepo() *singleTenantRepo {
	now := clock.Now()
	return &singleTenantRepo{tenant: &tenancydomain.Tenant{
		ID: acmeID, Realm: "acme", Status: tenancydomain.TenantStatusActive, CreatedAt: now,
	}}
}

func (r *singleTenantRepo) FindByID(_ context.Context, id string) (*tenancydomain.Tenant, error) {
	if r.tenant.ID == id {
		return r.tenant, nil
	}
	if id == tenancydomain.DefaultTenantID {
		return &tenancydomain.Tenant{ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm, Status: tenancydomain.TenantStatusActive}, nil
	}
	return nil, nil
}

func (r *singleTenantRepo) FindByRealm(_ context.Context, realm string) (*tenancydomain.Tenant, error) {
	if r.tenant.Realm == realm {
		return r.tenant, nil
	}
	if realm == tenancydomain.DefaultRealm {
		return &tenancydomain.Tenant{ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm, Status: tenancydomain.TenantStatusActive}, nil
	}
	return nil, nil
}

func (r *singleTenantRepo) FindAll(_ context.Context) ([]*tenancydomain.Tenant, error) {
	return []*tenancydomain.Tenant{r.tenant}, nil
}

func (r *singleTenantRepo) ListPage(ctx context.Context, page tenantports.TenantPage) ([]*tenancydomain.Tenant, error) {
	all, err := r.FindAll(ctx)
	return tenantports.PageTenants(all, page), err
}

func (r *singleTenantRepo) Create(_ context.Context, _ *tenancydomain.Tenant) error { return nil }
func (r *singleTenantRepo) Update(context.Context, string, func(*tenancydomain.Tenant) (*tenancydomain.Tenant, error)) (*tenancydomain.Tenant, error) {
	panic("unexpected mutation in read-only tenant fixture")
}
func (r *singleTenantRepo) Delete(_ context.Context, _ string) error { return nil }

func newAuditAdminServer(t *testing.T, actor *userdomain.User, events []*auditports.AuditEventRecord) *echo.Echo {
	t.Helper()
	userRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	if actor != nil {
		_ = testing_put.User(context.Background(), userRepo, actor)
	}
	auditModule := audit.NewPostgresModule(rows.Isolated(t))
	auditStore := auditModule.AuditEventRepo
	jobModule := jobs.NewPostgresModule(rows.Isolated(t))
	tenantModule := tenancy.NewPostgresModule(rows.Isolated(t))
	emit := func(spec.DomainEvent) {}
	jobModule.Enqueuer = jobs.NewEnqueuer(jobModule.Repo, tenantModule.QuotaRepo, emit)
	jobModule.Canceler = jobs.NewCanceler(jobModule.Repo, tenantModule.QuotaRepo, emit)
	for _, ev := range events {
		_ = auditStore.Append(context.Background(), ev)
	}
	resolver := &fakeAuthnResolver{}
	if actor != nil {
		resolver.ctx = &authdomain.AuthenticationContext{
			UserID: actor.ID, AuthTime: clock.Now().Unix(), AMR: []string{"pwd", "otp"},
		}
	}
	return newAuditServer(auditServer{
		// カーソルを発行させる検査 (範囲ごとの束縛) がここの Link ヘッダーを読む。
		PaginationCodec: support.NewCursorCodec([]byte("test-pagination-secret")), Emit: emit,
		Module:     auditModule,
		TenantRepo: newSingleTenantRepo(), UserRepo: userRepo, AuthnResolver: resolver, Jobs: jobModule,
	})
}

func auditUser(sub, tenantID string, roles []string) *userdomain.User {
	now := clock.Now()
	return &userdomain.User{
		ID: rows.ID(sub), PreferredUsername: sub, TenantID: tenantID, Roles: roles,
		CreatedAt: now, UpdatedAt: now,
	}
}

func auditEvent(tenantID, typ, sub string, occurredAt time.Time) *auditports.AuditEventRecord {
	rec := &auditports.AuditEventRecord{
		ID:       rows.ID(tenantID + ":" + typ + ":" + sub + ":" + occurredAt.Format(time.RFC3339Nano)),
		TenantID: tenantID, Type: typ, OccurredAt: occurredAt,
		Payload: map[string]any{"tenantId": tenantID, "type": typ},
	}
	if sub != "" {
		rec.Payload["userId"] = rows.ID(sub)
	}
	rec.SearchAttributes = auditusecases.ExtractSearchAttributes(rec)
	return rec
}

func getAdminAuditEvents(e *echo.Echo, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, http.NoBody)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func assertAuditProblem(t *testing.T, response *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var problem support.Problem
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
		t.Fatal(err)
	}
	if response.Code != status || response.Header().Get("Content-Type") != support.ProblemContentType || problem.Status != status || problem.Type != "urn:idmagic:error:"+code {
		t.Fatalf("status=%d Content-Type=%q problem=%+v, want %d %s", response.Code, response.Header().Get("Content-Type"), problem, status, code)
	}
}

func assertAuditEvent(t *testing.T, got audithttp.AdminAuditEventResponse, want *auditports.AuditEventRecord) {
	t.Helper()
	if got.ID != want.ID || got.TenantID != want.TenantID || got.Type != want.Type || !got.OccurredAt.Equal(want.OccurredAt) || !reflect.DeepEqual(got.Payload, want.Payload) {
		t.Fatalf("event=%+v, want seeded identity, time and payload %+v", got, want)
	}
}

func TestAdminAuditEventsResolvesUsernameToUserID(t *testing.T) {
	// 実アカウントが常に確定するイベント (UserAuthenticated 等) は payload に
	// username を持たないため、username=... は検索時に user_id へ解決してから絞り込む。
	admin := auditUser("user_admin", acmeID, []string{"admin"})
	target := auditUser("alice", acmeID, []string{})
	userRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	_ = testing_put.User(context.Background(), userRepo, admin)
	_ = testing_put.User(context.Background(), userRepo, target)
	now := clock.Now()
	events := []*auditports.AuditEventRecord{
		auditEvent(acmeID, "UserAuthenticated", "alice", now),
		auditEvent(acmeID, "UserAuthenticated", "user_admin", now),
	}
	auditStore := audit.NewPostgresModule(rows.Isolated(t)).AuditEventRepo
	for _, ev := range events {
		_ = auditStore.Append(context.Background(), ev)
	}
	e := newAuditServer(auditServer{
		Module: audit.Module{AuditEventRepo: auditStore}, TenantRepo: newSingleTenantRepo(), UserRepo: userRepo,
		AuthnResolver: &fakeAuthnResolver{ctx: &authdomain.AuthenticationContext{UserID: admin.ID, AuthTime: now.Unix(), AMR: []string{"pwd", "otp"}}},
	})

	rec := getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events?username=alice")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Events []audithttp.AdminAuditEventResponse `json:"events"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Events) != 1 || body.Events[0].Payload["userId"] != rows.ID("alice") {
		t.Fatalf("expected only alice's event, got %+v", body.Events)
	}
}

func TestAdminAuditEventsUnknownUsernameReturnsEmptyNotError(t *testing.T) {
	// 該当ユーザーが存在しない username は 0 件を返す。フィルタ無視で全件返す・
	// エラーにするのどちらでもない。
	admin := auditUser("user_admin", acmeID, []string{"admin"})
	userRepo := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	_ = testing_put.User(context.Background(), userRepo, admin)
	now := clock.Now()
	auditStore := audit.NewPostgresModule(rows.Isolated(t)).AuditEventRepo
	_ = auditStore.Append(context.Background(), auditEvent(acmeID, "UserAuthenticated", "alice", now))
	e := newAuditServer(auditServer{
		Module: audit.Module{AuditEventRepo: auditStore}, TenantRepo: newSingleTenantRepo(), UserRepo: userRepo,
		AuthnResolver: &fakeAuthnResolver{ctx: &authdomain.AuthenticationContext{UserID: admin.ID, AuthTime: now.Unix(), AMR: []string{"pwd", "otp"}}},
	})

	rec := getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events?username=no-such-user")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Events []audithttp.AdminAuditEventResponse `json:"events"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Events) != 0 {
		t.Fatalf("expected 0 events for unknown username, got %+v", body.Events)
	}
}

//spec:covers EX-AUDIT-004-04: TenantAdministrator ロールを持たない実行者は ListAdminAuditEvents から AccessDeniedError で拒否されることを固定する。
//verify:operation ListAdminAuditEvents: 非管理者の一覧要求は 403 access_denied の Problem Details を返す。
//verify:operation ExportAdminAuditEvents: 非管理者のエクスポート要求は 403 access_denied の Problem Details を返す。
//verify:operation GetAdminAuditEvent: 非管理者の参照要求は 403 access_denied の Problem Details を返す。
func TestAdminAuditEventsRequiresAdminRole(t *testing.T) {
	// 認証はあるが admin/system_admin ロールが無い → 403。
	user := auditUser("user_alice", acmeID, []string{})
	e := newAuditAdminServer(t, user, nil)
	for _, suffix := range []string{"", "/export", "/missing-event"} {
		assertAuditProblem(t, getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events"+suffix), http.StatusForbidden, "access_denied")
	}
}

func TestAdminAuditEventsScopesToOwnTenant(t *testing.T) {
	user := auditUser("user_admin", acmeID, []string{"admin"})
	now := clock.Now()
	events := []*auditports.AuditEventRecord{
		auditEvent(acmeID, "UserAuthenticated", "alice", now.Add(-time.Minute)),
		auditEvent(tenancydomain.DefaultTenantID, "UserAuthenticated", "ops", now.Add(-30*time.Second)),
		auditEvent(acmeID, "AccessTokenIssued", "alice", now),
	}
	e := newAuditAdminServer(t, user, events)
	rec := getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Events []audithttp.AdminAuditEventResponse `json:"events"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Events) != 2 {
		t.Fatalf("acme admin must see 2 events, got %d", len(body.Events))
	}
	for _, ev := range body.Events {
		if ev.TenantID != acmeID {
			t.Fatalf("cross-tenant leak: %+v", ev)
		}
	}
}

//spec:covers EX-AUDIT-001-01: 直近 24 時間の絞り込みが所属テナントだけを返し、同じ絞り込みでのエクスポートも所属テナントの範囲に閉じることを固定する。
//verify:operation ListAdminAuditEvents: 期間クエリに対応する 200 本文の events が自テナントの一致するイベントだけを返す。
//verify:operation ExportAdminAuditEvents: 同じ期間でのエクスポートの 200 本文が同じテナントの一致するイベントだけを返す。
func TestAdminAuditEventsFiltersRecentWindowAndExportsSameTenantScope(t *testing.T) {
	user := auditUser("user_admin", acmeID, []string{"admin"})
	now := clock.Now()
	events := []*auditports.AuditEventRecord{
		auditEvent(acmeID, "UserAuthenticated", "alice", now.Add(-time.Hour)),                      // 直近 24h、所属テナント
		auditEvent(acmeID, "UserAuthenticated", "bob", now.Add(-48*time.Hour)),                     // 24h より前、所属テナント
		auditEvent(tenancydomain.DefaultTenantID, "UserAuthenticated", "ops", now.Add(-time.Hour)), // 直近 24h、別テナント
	}
	e := newAuditAdminServer(t, user, events)
	after := url.QueryEscape(now.Add(-24 * time.Hour).Format(time.RFC3339))

	rec := getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events?after="+after)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Events []audithttp.AdminAuditEventResponse `json:"events"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Events) != 1 || body.Events[0].TenantID != acmeID || body.Events[0].Payload["userId"] != rows.ID("alice") {
		t.Fatalf("24h window mismatch: %+v", body.Events)
	}
	assertAuditEvent(t, body.Events[0], events[0])

	export := getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events/export?after="+after)
	if export.Code != http.StatusOK {
		t.Fatalf("export status=%d body=%s", export.Code, export.Body.String())
	}
	var exportBody struct {
		Events []audithttp.AdminAuditEventResponse `json:"events"`
	}
	if err := json.Unmarshal(export.Body.Bytes(), &exportBody); err != nil {
		t.Fatalf("decode export: %v", err)
	}
	if len(exportBody.Events) != 1 || exportBody.Events[0].TenantID != acmeID || exportBody.Events[0].Payload["userId"] != rows.ID("alice") {
		t.Fatalf("export must return the same tenant-scoped 24h window: %+v", exportBody.Events)
	}
	assertAuditEvent(t, exportBody.Events[0], events[0])
	if !strings.HasPrefix(export.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("export Content-Disposition=%q, want attachment", export.Header().Get("Content-Disposition"))
	}
}

func TestAdminAuditEventsAllTenantsRequiresSystemAdminOnDefaultTenant(t *testing.T) {
	// admin (acme) が all_tenants=true を渡しても自テナント限定で動く。
	admin := auditUser("user_admin", acmeID, []string{"admin"})
	now := clock.Now()
	events := []*auditports.AuditEventRecord{
		auditEvent(acmeID, "X", "a", now),
		auditEvent(tenancydomain.DefaultTenantID, "X", "b", now),
	}
	e := newAuditAdminServer(t, admin, events)
	rec := getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events?all_tenants=true")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Events []audithttp.AdminAuditEventResponse `json:"events"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Events) != 1 || body.Events[0].TenantID != acmeID {
		t.Fatalf("admin must not escape own tenant: %+v", body.Events)
	}
}

func TestAdminAuditEventsAllTenantsRejectsSystemAdminOutsideControlPlaneTenant(t *testing.T) {
	sysAdmin := auditUser("tenant_system_admin", acmeID, []string{"system_admin"})
	now := clock.Now()
	events := []*auditports.AuditEventRecord{
		auditEvent(acmeID, "X", "a", now),
		auditEvent(tenancydomain.DefaultTenantID, "X", "b", now),
	}
	e := newAuditAdminServer(t, sysAdmin, events)
	rec := getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events?all_tenants=true")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Events []audithttp.AdminAuditEventResponse `json:"events"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Events) != 1 || body.Events[0].TenantID != acmeID {
		t.Fatalf("別テナントの system_admin が横断した: %+v", body.Events)
	}
}

// 同じ範囲で答える。REQ-AUDIT-007。
//
//spec:covers REQ-AUDIT-007, EX-AUDIT-007-01: システム経路は全テナントの監査イベントを返し、エクスポートも 1 件参照も
//verify:operation ListSystemAuditEvents: 制御面主体の GET の 200 本文は全テナントの監査イベントを返す。
//verify:operation ExportSystemAuditEvents: 制御面主体のエクスポートの 200 本文は全テナントのイベントを attachment として返す。
//verify:operation GetSystemAuditEvent: 他テナントの ID を指定した GET の 200 本文の識別子、所属、種類、時刻とペイロードを照合する。
func TestListSystemAuditEventsSpansEveryTenant(t *testing.T) {
	sysAdmin := auditUser("user_system_admin", tenancydomain.DefaultTenantID, []string{"system_admin"})
	now := clock.Now()
	foreign := auditEvent(acmeID, "X", "a", now)
	events := []*auditports.AuditEventRecord{
		foreign,
		auditEvent(tenancydomain.DefaultTenantID, "X", "b", now),
	}
	e := newAuditAdminServer(t, sysAdmin, events)

	rec := getAdminAuditEvents(e, "/realms/default/api/admin/v1/system/audit-events")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Events []audithttp.AdminAuditEventResponse `json:"events"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Events) != 2 {
		t.Fatalf("system route must span every tenant's 2 events, got %d", len(body.Events))
	}

	export := getAdminAuditEvents(e, "/realms/default/api/admin/v1/system/audit-events/export")
	if export.Code != http.StatusOK {
		t.Fatalf("export status=%d body=%s", export.Code, export.Body.String())
	}
	if !strings.Contains(export.Body.String(), foreign.ID) {
		t.Fatalf("export omitted another tenant's event %q: %s", foreign.ID, export.Body.String())
	}
	var exported struct {
		Events []audithttp.AdminAuditEventResponse `json:"events"`
	}
	if err := json.Unmarshal(export.Body.Bytes(), &exported); err != nil {
		t.Fatal(err)
	}
	if len(exported.Events) != 2 || !strings.HasPrefix(export.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("export header=%q body=%s, want attachment with both events", export.Header().Get("Content-Disposition"), export.Body.String())
	}

	detail := getAdminAuditEvents(e, "/realms/default/api/admin/v1/system/audit-events/"+foreign.ID)
	if detail.Code != http.StatusOK {
		t.Fatalf("detail status=%d body=%s", detail.Code, detail.Body.String())
	}
	var event audithttp.AdminAuditEventResponse
	if err := json.Unmarshal(detail.Body.Bytes(), &event); err != nil {
		t.Fatal(err)
	}
	assertAuditEvent(t, event, foreign)
}

// 制御面主体はテナント管理経路でも所属テナントが制御面テナントなので、カーソルの指紋に
// 範囲を混ぜていなければ両経路の指紋が一致し、テナント内で発行したカーソルが横断検索の
// 続きとして黙って読めてしまう。ここで見ているのはその取り違えである。
//
//spec:covers EX-AUDIT-007-03: テナント管理経路で発行したカーソルはシステム経路の続きにならない。
func TestTenantAuditCursorDoesNotContinueTheSystemSearch(t *testing.T) {
	sysAdmin := auditUser("user_system_admin", tenancydomain.DefaultTenantID, []string{"system_admin", "admin"})
	base := clock.Now().Add(-time.Hour)
	events := []*auditports.AuditEventRecord{}
	for i := range 3 {
		events = append(events,
			auditEvent(tenancydomain.DefaultTenantID, "TypeA", "admin", base.Add(time.Duration(i)*time.Minute)))
	}
	e := newAuditAdminServer(t, sysAdmin, events)

	// テナント管理経路で 1 ページ目を引き、その rel="next" のカーソルを取り出す。
	first := getAdminAuditEvents(e, "/realms/default/api/admin/v1/audit-events?limit=2")
	if first.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", first.Code, first.Body.String())
	}
	link := first.Header().Get("Link")
	if !strings.Contains(link, `rel="next"`) {
		t.Fatalf("expected a rel=next Link header, got %q", link)
	}
	nextPath := link[strings.Index(link, "<")+1 : strings.Index(link, ">")]
	nextPath = strings.TrimPrefix(nextPath, "http://test")
	cursor := ""
	if parsed, err := url.Parse(nextPath); err == nil {
		cursor = parsed.Query().Get("cursor")
	}
	if cursor == "" {
		t.Fatalf("no cursor in the next link %q", nextPath)
	}

	// 同じカーソルをシステム経路へ持ち込む。続きとして読まず、拒否すること。
	crossed := getAdminAuditEvents(e,
		"/realms/default/api/admin/v1/system/audit-events?limit=2&cursor="+url.QueryEscape(cursor))
	if crossed.Code != http.StatusBadRequest {
		t.Fatalf("a tenant cursor continued the system search: status=%d body=%s",
			crossed.Code, crossed.Body.String())
	}
}

//spec:covers EX-AUDIT-007-02: システム経路は制御面主体でない実行者を拒否し、どのテナントの記録も返さない。
//verify:operation ListSystemAuditEvents: 制御面主体でない実行者の一覧要求は 403 access_denied の本文を返す。
//verify:operation ExportSystemAuditEvents: 制御面主体でない実行者のエクスポート要求は 403 access_denied の本文を返す。
//verify:operation GetSystemAuditEvent: 制御面主体でない実行者の参照要求は 403 access_denied の本文を返す。
func TestSystemAuditEventRoutesRefuseNonControlPlaneActor(t *testing.T) {
	now := clock.Now()
	foreign := auditEvent(acmeID, "X", "a", now)
	events := []*auditports.AuditEventRecord{foreign, auditEvent(tenancydomain.DefaultTenantID, "X", "b", now)}

	for name, actor := range map[string]*userdomain.User{
		// 制御面テナントの経路だが system_admin を持たない。
		"tenant admin at the control plane": auditUser("user_admin", tenancydomain.DefaultTenantID, []string{"admin"}),
		// system_admin だが所属も経路も制御面テナントではない。
		"system_admin outside the control plane": auditUser("user_system_admin", acmeID, []string{"system_admin"}),
	} {
		e := newAuditAdminServer(t, actor, events)
		realm := "default"
		if actor.TenantID == acmeID {
			realm = "acme"
		}
		for _, path := range []string{
			"/realms/" + realm + "/api/admin/v1/system/audit-events",
			"/realms/" + realm + "/api/admin/v1/system/audit-events/export",
			"/realms/" + realm + "/api/admin/v1/system/audit-events/" + foreign.ID,
		} {
			rec := getAdminAuditEvents(e, path)
			assertAuditProblem(t, rec, http.StatusForbidden, "access_denied")
			if rec.Code != http.StatusForbidden {
				t.Errorf("%s: %s status=%d want %d body=%s", name, path, rec.Code, http.StatusForbidden, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), foreign.ID) {
				t.Errorf("%s: %s leaked event %q: %s", name, path, foreign.ID, rec.Body.String())
			}
		}
	}
}

// EX-JOBS-012-04 と同じ趣旨を監査側で確かめる。テナント管理経路は制御面主体でも、
// 横断を求める入力を添えても、要求元の所属テナントへ閉じる。REQ-AUDIT-001。
func TestAdminAuditEventsIgnoreAnyCrossTenantInput(t *testing.T) {
	sysAdmin := auditUser("user_system_admin", tenancydomain.DefaultTenantID, []string{"system_admin", "admin"})
	now := clock.Now()
	foreign := auditEvent(acmeID, "X", "a", now)
	events := []*auditports.AuditEventRecord{
		foreign,
		auditEvent(tenancydomain.DefaultTenantID, "X", "b", now),
	}
	e := newAuditAdminServer(t, sysAdmin, events)
	rec := getAdminAuditEvents(e, "/realms/default/api/admin/v1/audit-events?all_tenants=true")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Events []audithttp.AdminAuditEventResponse `json:"events"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Events) != 1 || body.Events[0].TenantID != tenancydomain.DefaultTenantID {
		t.Fatalf("tenant route crossed a tenant boundary: %+v", body.Events)
	}
	detail := getAdminAuditEvents(e, "/realms/default/api/admin/v1/audit-events/"+foreign.ID)
	if detail.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant detail status=%d want %d body=%s", detail.Code, http.StatusNotFound, detail.Body.String())
	}

	// エクスポートは検索と同じ範囲でなければならない。一覧だけを閉じてエクスポートを
	// 開いたままにする誤りは、一覧を読むテストでは見つからない。
	export := getAdminAuditEvents(e, "/realms/default/api/admin/v1/audit-events/export?all_tenants=true")
	if export.Code != http.StatusOK {
		t.Fatalf("export status=%d body=%s", export.Code, export.Body.String())
	}
	if strings.Contains(export.Body.String(), foreign.ID) {
		t.Fatalf("tenant export crossed a tenant boundary: %s", export.Body.String())
	}
}

//verify:operation GetAdminAuditEvent: 別テナントの ID に対する 404 event_not_found の本文を照合する。
func TestAdminAuditEventsGetReturns404ForCrossTenant(t *testing.T) {
	user := auditUser("user_admin", acmeID, []string{"admin"})
	now := clock.Now()
	foreign := auditEvent(tenancydomain.DefaultTenantID, "X", "alice", now)
	e := newAuditAdminServer(t, user, []*auditports.AuditEventRecord{foreign})
	rec := getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events/"+foreign.ID)
	assertAuditProblem(t, rec, http.StatusNotFound, "event_not_found")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for cross-tenant event, got %d body=%s", rec.Code, rec.Body.String())
	}
}

//verify:operation GetAdminAuditEvent: 自テナントの ID を指定した GET の 200 本文の全フィールドを保存済みイベントと照合する。
func TestAdminAuditEventHTTPDetailContract(t *testing.T) {
	event := auditEvent(acmeID, "UserAuthenticated", "alice", clock.Now())
	e := newAuditAdminServer(t, auditUser("admin", acmeID, []string{"admin"}), []*auditports.AuditEventRecord{event})
	response := getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events/"+event.ID)
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s, want 200", response.Code, response.Body.String())
	}
	var got audithttp.AdminAuditEventResponse
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	assertAuditEvent(t, got, event)
}

func TestAdminAuditEventsFilterByTypeAndSub(t *testing.T) {
	user := auditUser("user_admin", acmeID, []string{"admin"})
	now := clock.Now()
	events := []*auditports.AuditEventRecord{
		auditEvent(acmeID, "UserAuthenticated", "alice", now),
		auditEvent(acmeID, "UserAuthenticated", "bob", now.Add(-time.Second)),
		auditEvent(acmeID, "AccessTokenIssued", "alice", now.Add(-2*time.Second)),
	}
	e := newAuditAdminServer(t, user, events)
	rec := getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events?type=UserAuthenticated&user_id="+rows.ID("alice"))
	var body struct {
		Events []audithttp.AdminAuditEventResponse `json:"events"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Events) != 1 ||
		body.Events[0].Type != "UserAuthenticated" ||
		body.Events[0].Payload["userId"] != rows.ID("alice") {
		t.Fatalf("filter mismatch: %+v", body.Events)
	}
}

// 監査ログ検索のイベントカテゴリ絞り込み (認証サブ分類 + 管理操作) を検証する。
func TestAdminAuditEventsFilterByCategory(t *testing.T) {
	user := auditUser("user_admin", acmeID, []string{"admin"})
	now := clock.Now()
	events := []*auditports.AuditEventRecord{
		auditEvent(acmeID, "UserAuthenticated", "alice", now),
		auditEvent(acmeID, "AuthenticationFailed", "", now.Add(-time.Second)),
		auditEvent(acmeID, "PasswordChanged", "alice", now.Add(-2*time.Second)),        // user カテゴリ
		auditEvent(acmeID, "AdminOAuth2ClientCreated", "ops", now.Add(-3*time.Second)), // client カテゴリ
		auditEvent(acmeID, "ClientSecretIssued", "ops", now.Add(-4*time.Second)),       // client credential lifecycle
		auditEvent(acmeID, "ClientSecretRevoked", "ops", now.Add(-5*time.Second)),      // client credential lifecycle
	}
	e := newAuditAdminServer(t, user, events)

	var body struct {
		Events []audithttp.AdminAuditEventResponse `json:"events"`
	}
	rec := getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events?category=fail")
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Events) != 1 || body.Events[0].Type != "AuthenticationFailed" {
		t.Fatalf("category=fail mismatch: %+v", body.Events)
	}

	// authentication は成功 + 失敗 (PasswordChanged / AdminOAuth2ClientCreated は対象外)。
	rec = getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events?category=authentication")
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Events) != 2 {
		t.Fatalf("category=authentication must return 2, got %d: %+v", len(body.Events), body.Events)
	}

	// 管理操作カテゴリ (認証以外) も絞り込めること。
	rec = getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events?category=client")
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Events) != 3 || body.Events[0].Type != "AdminOAuth2ClientCreated" ||
		body.Events[1].Type != "ClientSecretIssued" || body.Events[2].Type != "ClientSecretRevoked" {
		t.Fatalf("category=client mismatch: %+v", body.Events)
	}

	rec = getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events?category=bogus")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown category must be 400, got %d", rec.Code)
	}
}

//spec:covers REQ-AUDIT-001: category=tenant は、制御面のクォータ更新と正規ロケーション切替の記録も返す
func TestAdminAuditEventsTenantCategoryIncludesQuotaAndEndpointStyleChanges(t *testing.T) {
	user := auditUser("user_admin", acmeID, []string{"admin"})
	now := clock.Now()
	e := newAuditAdminServer(t, user, []*auditports.AuditEventRecord{
		auditEvent(acmeID, "TenantQuotaUpdated", "ops", now),
		auditEvent(acmeID, "TenantEndpointStyleChanged", "ops", now.Add(-time.Second)),
		auditEvent(acmeID, "PasswordChanged", "alice", now.Add(-2*time.Second)),
	})

	rec := getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events?category=tenant")

	var body struct {
		Events []audithttp.AdminAuditEventResponse `json:"events"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, event := range body.Events {
		got = append(got, event.Type)
	}
	if want := []string{"TenantQuotaUpdated", "TenantEndpointStyleChanged"}; !slices.Equal(got, want) {
		t.Fatalf("category=tenant types = %v, want %v", got, want)
	}
}

func TestAdminAuditEventsFilterAndQUseSearchAttributes(t *testing.T) {
	user := auditUser("user_admin", acmeID, []string{"admin"})
	now := clock.Now()
	events := []*auditports.AuditEventRecord{
		auditEvent(acmeID, "UserAuthenticated", "alice", now),
		auditEvent(acmeID, "AuthenticationFailed", "bob", now.Add(-time.Second)),
		auditEvent(acmeID, "AccessTokenIssued", "alice", now.Add(-2*time.Second)),
	}
	e := newAuditAdminServer(t, user, events)

	rec := getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events?filter=outcome:eq:failure")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Events []audithttp.AdminAuditEventResponse `json:"events"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Events) != 1 || body.Events[0].Type != "AuthenticationFailed" {
		t.Fatalf("filter outcome mismatch: %+v", body.Events)
	}

	rec = getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events?q=access")
	if rec.Code != http.StatusOK {
		t.Fatalf("q status=%d body=%s", rec.Code, rec.Body.String())
	}
	body.Events = nil
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Events) != 1 || body.Events[0].Type != "AccessTokenIssued" {
		t.Fatalf("q mismatch: %+v", body.Events)
	}
}

func TestAdminAuditEventsFiltersPlaintextUsernameAndIP(t *testing.T) {
	// actor.username / client.ip は平文のまま
	// 完全一致で検索する。サーバ側の hash/truncate transform はしない。
	user := auditUser("user_admin", acmeID, []string{"admin"})
	now := clock.Now()
	ev := auditEvent(acmeID, "AuthenticationFailed", "", now)
	ev.Payload["username"] = "alice"
	ev.Payload["ip"] = "203.0.113.9"
	ev.SearchAttributes = auditusecases.ExtractSearchAttributes(ev)
	e := newAuditAdminServer(t, user, []*auditports.AuditEventRecord{ev})

	rec := getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events?filter=actor.username:eq:alice&filter=client.ip:eq:203.0.113.9")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Events []audithttp.AdminAuditEventResponse `json:"events"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Events) != 1 || body.Events[0].Type != "AuthenticationFailed" {
		t.Fatalf("plaintext filter mismatch: %+v", body.Events)
	}
}

// 許可リストに無い軸を指定すると、解析の段階で拒否され問い合わせは発行されない。
// 拒否の応答 (400 invalid_request) と、拒否が防いだ効果 (許可リスト外の絞り込みで
// 通せば見えたはずのイベントが応答に含まれないこと) の双方を観測する。
//
//spec:covers EX-AUDIT-005-04: 許可リストに無い検索軸はフィルターの解析で拒否され、問い合わせが発行されないので既存のイベントも一切応答に含まれないことを固定する。
func TestAdminAuditEventsRejectsUnknownFilterField(t *testing.T) {
	user := auditUser("user_admin", acmeID, []string{"admin"})
	now := clock.Now()
	events := []*auditports.AuditEventRecord{auditEvent(acmeID, "UserAuthenticated", "alice", now)}
	e := newAuditAdminServer(t, user, events)
	rec := getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events?filter=payload.any:eq:value")
	if rec.Code != http.StatusBadRequest ||
		rec.Header().Get("Content-Type") != support.ProblemContentType ||
		!bytes.Contains(rec.Body.Bytes(), []byte(`"type":"urn:idmagic:error:invalid_request"`)) {
		t.Fatalf("unknown filter must be 400 invalid_request, got %d body=%s", rec.Code, rec.Body.String())
	}
	if bytes.Contains(rec.Body.Bytes(), []byte("UserAuthenticated")) {
		t.Fatalf("rejected filter must not leak existing events into the response: %s", rec.Body.String())
	}
}

func TestAdminAuditEventSearchOptionsRequiresAuditReader(t *testing.T) {
	user := auditUser("user_alice", acmeID, []string{})
	e := newAuditAdminServer(t, user, nil)
	rec := getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events/search-options")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestAdminAuditEventSearchOptionsReturnsAllowlist(t *testing.T) {
	// event.type / outcome の選択肢は Go 側の単一の正 (auditEventCategoryTypes /
	// eventOutcome) から機械的に導出され、UI のハードコードとの drift を防ぐ。
	user := auditUser("user_admin", acmeID, []string{"admin"})
	e := newAuditAdminServer(t, user, nil)
	rec := getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events/search-options")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body audithttp.AuditEventSearchOptionsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Outcomes) != 2 {
		t.Fatalf("expected 2 outcome choices, got %v", body.Outcomes)
	}
	found := map[string]bool{}
	for _, ty := range body.EventTypes {
		found[ty] = true
	}
	for _, want := range []string{"UserAuthenticated", "AuthenticationFailed", "AccessTokenIssued", "ConsentGranted"} {
		if !found[want] {
			t.Fatalf("expected event_types to contain %q, got %v", want, body.EventTypes)
		}
	}
}

func TestAdminAuditEventsExportSetsAttachment(t *testing.T) {
	user := auditUser("user_admin", acmeID, []string{"admin"})
	now := clock.Now()
	events := []*auditports.AuditEventRecord{
		auditEvent(acmeID, "UserAuthenticated", "alice", now),
	}
	e := newAuditAdminServer(t, user, events)
	rec := getAdminAuditEvents(e, "/realms/acme/api/admin/v1/audit-events/export?category=authentication")
	if rec.Code != http.StatusOK {
		t.Fatalf("export status=%d body=%s", rec.Code, rec.Body.String())
	}
	if cd := rec.Header().Get("Content-Disposition"); cd == "" {
		t.Fatal("export must set Content-Disposition")
	}
	var body struct {
		Events []audithttp.AdminAuditEventResponse `json:"events"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Events) != 1 {
		t.Fatalf("export must return 1 event, got %d", len(body.Events))
	}
}

func (r *singleTenantRepo) Discard(context.Context, string) error { return nil }
