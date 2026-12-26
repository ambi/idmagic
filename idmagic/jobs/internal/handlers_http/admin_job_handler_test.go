package handlers_http_test

// REQ-JOBS-012 / REQ-JOBS-013 / REQ-JOBS-014 を
// /api/admin/v1/jobs 経由で検証する。

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/jobs"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobsmemory "github.com/ambi/idmagic/idmagic/jobs/internal/db_memory"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/http/testing_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/labstack/echo/v5"
)

type fakeAuthnResolver struct {
	ctx *authdomain.AuthenticationContext
}

func (f *fakeAuthnResolver) Resolve(_ context.Context, _ authdomain.Headers) (*authdomain.AuthenticationContext, error) {
	return f.ctx, nil
}

// jobsTenantRepo は "acme" と制御面テナントだけを解決する最小の TenantRepository。
type jobsTenantRepo struct{}

func acmeTenant() *tenancydomain.Tenant {
	return &tenancydomain.Tenant{ID: "acme", Realm: "acme", Status: tenancydomain.TenantStatusActive}
}

func defaultTenant() *tenancydomain.Tenant {
	return &tenancydomain.Tenant{
		ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm,
		Status: tenancydomain.TenantStatusActive,
	}
}

func (jobsTenantRepo) FindByID(_ context.Context, id string) (*tenancydomain.Tenant, error) {
	switch id {
	case "acme":
		return acmeTenant(), nil
	case tenancydomain.DefaultTenantID:
		return defaultTenant(), nil
	}
	return nil, nil
}

func (jobsTenantRepo) FindByRealm(_ context.Context, realm string) (*tenancydomain.Tenant, error) {
	switch realm {
	case "acme":
		return acmeTenant(), nil
	case tenancydomain.DefaultRealm:
		return defaultTenant(), nil
	}
	return nil, nil
}

func (jobsTenantRepo) FindAll(_ context.Context) ([]*tenancydomain.Tenant, error) {
	return []*tenancydomain.Tenant{acmeTenant(), defaultTenant()}, nil
}

func (r jobsTenantRepo) ListPage(ctx context.Context, page tenantports.TenantPage) ([]*tenancydomain.Tenant, error) {
	all, err := r.FindAll(ctx)
	tenantports.SortTenantsByID(all)
	return tenantports.PageTenants(all, page), err
}
func (jobsTenantRepo) Save(_ context.Context, _ *tenancydomain.Tenant) error { return nil }
func (jobsTenantRepo) Update(context.Context, string, func(*tenancydomain.Tenant) (*tenancydomain.Tenant, error)) (*tenancydomain.Tenant, error) {
	panic("unexpected mutation in read-only tenant fixture")
}
func (jobsTenantRepo) Delete(_ context.Context, _ string) error { return nil }

func jobsAdminUser(sub, tenantID string, roles []string) *userdomain.User {
	now := time.Now().UTC()
	return &userdomain.User{
		ID: sub, PreferredUsername: sub, TenantID: tenantID, Roles: roles,
		CreatedAt: now, UpdatedAt: now,
	}
}

type jobsTestServer struct {
	e       *echo.Echo
	repo    *jobsmemory.JobRepository
	emitted []spec.DomainEvent
	acmeJob *jobsdomain.Job
	// acmeImport は "acme" の bulk レーンの Job。acmeJob より古い。
	acmeImport *jobsdomain.Job
	// otherJob は制御面テナントの Job。"acme" の管理者から見て他テナントに当たる。
	otherJob *jobsdomain.Job
	// actorRealm は実行者の所属テナントの realm。経路を組み立てるのに使う。
	actorRealm string
	// authn はセッションが解決する認証の文脈。認証の保証を変えるテストが書き換える。
	authn *authdomain.AuthenticationContext
	// quotas は経路の組み立てへ渡すテナントの使用量。種まきの Job は加算しないので、
	// 使用量を見るテストは自分で加算する。
	quotas tenantports.QuotaRepository
}

// newJobsAdminServer は "acme" に 2 件、制御面テナントに 1 件の Job を持つサーバーを作る。
func newJobsAdminServer(t *testing.T, actor *userdomain.User) *jobsTestServer {
	t.Helper()
	return newJobsAdminServerServing(t, actor, func(repo jobsports.JobRepository) jobsports.JobRepository { return repo })
}

// newJobsAdminServerServing は、管理 API が読む保存先を serve で包んだサーバーを作る。
// 状態を作る操作は包む前の保存先へ直接行う。
func newJobsAdminServerServing(t *testing.T, actor *userdomain.User, serve func(jobsports.JobRepository) jobsports.JobRepository) *jobsTestServer {
	t.Helper()
	userRepo := idmanagement.NewMemoryModule().UserRepo
	if actor != nil {
		_ = userRepo.Save(context.Background(), actor)
	}
	repo := jobsmemory.NewJobRepository()
	base := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	enqueue := func(tenantID string, kind jobsdomain.JobKind, offset time.Duration) *jobsdomain.Job {
		t.Helper()
		lane, ok := jobsdomain.LaneFor(kind)
		if !ok {
			t.Fatalf("no lane registered for %q", kind)
		}
		dedup := "seed:" + tenantID + ":" + string(kind)
		job, _, err := repo.Enqueue(context.Background(), jobsports.EnqueueInput{
			TenantID: tenantID, Kind: kind, Lane: lane, DedupKey: &dedup,
			Params:      json.RawMessage(`{"email":"alice@example.test"}`),
			MaxAttempts: 3, RunAt: base.Add(offset), Now: base.Add(offset),
		})
		if err != nil {
			t.Fatalf("seed enqueue: %v", err)
		}
		return job
	}
	srv := &jobsTestServer{repo: repo, actorRealm: "acme"}
	if actor != nil && actor.TenantID == tenancydomain.DefaultTenantID {
		srv.actorRealm = tenancydomain.DefaultRealm
	}
	srv.acmeImport = enqueue("acme", jobsdomain.KindUserImportApply, 0)
	srv.acmeJob = enqueue("acme", jobsdomain.KindNoopEcho, time.Minute)
	srv.otherJob = enqueue(tenancydomain.DefaultTenantID, jobsdomain.KindNoopEcho, 2*time.Minute)

	resolver := &fakeAuthnResolver{}
	if actor != nil {
		resolver.ctx = &authdomain.AuthenticationContext{
			UserID: actor.ID, AuthTime: time.Now().Unix(), AMR: []string{"pwd", "otp"},
		}
		srv.authn = resolver.ctx
	}
	srv.quotas = tenancy.NewMemoryModule().QuotaRepo
	emit := func(e spec.DomainEvent) { srv.emitted = append(srv.emitted, e) }
	served := serve(repo)
	deps := support.Deps{
		Issuer: "http://idp.test", Contract: spec.CurrentRuntimeContract(), Emit: emit,
		PaginationCodec: support.NewCursorCodec([]byte("jobs-test-cursor-secret")),
	}
	sessions := authentication.Module{AuthnResolver: resolver}
	authenticator := &support.Authenticator{
		Sessions:   sessions.SessionAuthentications(),
		Privileged: sessions.PrivilegedAuthentications(),
		Principals: idmanagement.Module{UserRepo: userRepo}.Principals(),
	}
	module := jobs.Module{Repo: served, Canceler: jobs.NewCanceler(served, srv.quotas, emit)}
	// 組み立て地点と同じ Echo の設定とテナントの解決の上に、Jobs の経路だけを載せる。
	hostTenant, pathTenant := tenancy.Module{TenantRepo: jobsTenantRepo{}}.HTTPMiddleware(deps.Issuer, deps.TenantBaseDomain)
	srv.e = testing_http.NewServer(hostTenant, pathTenant, func(g *echo.Group) {
		module.RegisterRoutes(g, deps, authenticator)
	})
	return srv
}

func (s *jobsTestServer) get(path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, http.NoBody)
	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)
	return rec
}

// jobsCSRFToken は、Cookie とヘッダーの両方で送る double submit のトークンである。
const jobsCSRFToken = "jobs-csrf-token"

func (s *jobsTestServer) cancel(t *testing.T, jobID string) *httptest.ResponseRecorder {
	t.Helper()
	return s.cancelPath(t, "/realms/acme/api/admin/v1/jobs/"+jobID+"/cancel")
}

// cancelPath は任意の取消し経路へ、ブラウザー経路に必要なトークンと Cookie を揃えて送る。
func (s *jobsTestServer) cancelPath(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, http.NoBody)
	req.Header.Set("Origin", "http://idp.test")
	req.Header.Set(support.CSRFHeader, jobsCSRFToken)
	req.AddCookie(&http.Cookie{Name: support.CSRFCookie, Value: jobsCSRFToken})
	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)
	return rec
}

type jobListBody struct {
	Jobs []struct {
		ID          string  `json:"id"`
		TenantID    string  `json:"tenant_id"`
		Kind        string  `json:"kind"`
		Lane        string  `json:"lane"`
		Status      string  `json:"status"`
		Attempts    int     `json:"attempts"`
		MaxAttempts int     `json:"max_attempts"`
		Error       *string `json:"error"`
	} `json:"jobs"`
}

// jobLinkCursor は Link ヘッダーから rel のカーソル値を取る。 rel がなければ空を返す。
func jobLinkCursor(t *testing.T, rec *httptest.ResponseRecorder, rel string) string {
	t.Helper()
	for link := range strings.SplitSeq(rec.Header().Get("Link"), ",") {
		if !strings.Contains(link, `rel="`+rel+`"`) {
			continue
		}
		_, cursor, found := strings.Cut(link, "cursor=")
		if !found {
			t.Fatalf("%s link has no cursor: %s", rel, link)
		}
		if end := strings.IndexAny(cursor, "&>"); end >= 0 {
			cursor = cursor[:end]
		}
		return cursor
	}
	return ""
}

func decodeJobList(t *testing.T, rec *httptest.ResponseRecorder) jobListBody {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body jobListBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func assertJobProblem(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status || rec.Header().Get("Content-Type") != support.ProblemContentType {
		t.Fatalf("status=%d Content-Type=%q body=%s, want %d Problem Details", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String(), status)
	}
	var problem support.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatal(err)
	}
	if problem.Type != "urn:idmagic:error:"+code || problem.Status != status {
		t.Fatalf("problem=%+v, want %d %s", problem, status, code)
	}
}

func assertJobResponse(t *testing.T, rec *httptest.ResponseRecorder, id, tenant, status string) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s, want 200", rec.Code, rec.Body.String())
	}
	var body struct {
		ID          string    `json:"id"`
		TenantID    string    `json:"tenant_id"`
		Kind        string    `json:"kind"`
		Lane        string    `json:"lane"`
		Status      string    `json:"status"`
		Attempts    int       `json:"attempts"`
		MaxAttempts int       `json:"max_attempts"`
		RunAt       time.Time `json:"run_at"`
		CreatedAt   time.Time `json:"created_at"`
		UpdatedAt   time.Time `json:"updated_at"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.ID != id || body.TenantID != tenant || body.Status != status || body.Kind != "noop_echo" || body.Lane != "default" || body.Attempts != 0 || body.MaxAttempts != 3 || body.RunAt.IsZero() || body.CreatedAt.IsZero() || body.UpdatedAt.IsZero() {
		t.Fatalf("job=%+v, want %s in %s with status %s and seeded scheduling fields", body, id, tenant, status)
	}
}

//spec:covers REQ-JOBS-012: 一覧は自テナントに閉じる。
func TestListJobsStaysInsideTheTenant(t *testing.T) {
	srv := newJobsAdminServer(t, jobsAdminUser("admin", "acme", []string{"admin"}))
	body := decodeJobList(t, srv.get("/realms/acme/api/admin/v1/jobs"))
	if len(body.Jobs) != 2 {
		t.Fatalf("got %d jobs, want 2", len(body.Jobs))
	}
	for _, j := range body.Jobs {
		if j.TenantID != "acme" {
			t.Fatalf("job %s belongs to %q, want acme only", j.ID, j.TenantID)
		}
	}
}

//spec:covers REQ-JOBS-014: params / result / dedup_key は応答に現れない。
func TestListJobsOmitsHandlerInputAndOutput(t *testing.T) {
	srv := newJobsAdminServer(t, jobsAdminUser("admin", "acme", []string{"admin"}))
	rec := srv.get("/realms/acme/api/admin/v1/jobs")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var raw struct {
		Jobs []map[string]any `json:"jobs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	for _, job := range raw.Jobs {
		for _, forbidden := range []string{"params", "result", "dedup_key"} {
			if _, present := job[forbidden]; present {
				t.Fatalf("response carries %q: %v", forbidden, job)
			}
		}
	}
	// シードした params の中身が本文のどこにも漏れていないこと。
	if strings.Contains(rec.Body.String(), "alice@example.test") {
		t.Fatalf("handler params leaked into the response: %s", rec.Body.String())
	}
}

// 資格も特例にならない。テナント管理経路の受け入れはロールを見て分岐しない。
//
//spec:covers EX-JOBS-012-02: 要求先テナントの admin ロールを持たない実行者は拒否される。制御面主体の
func TestListJobsRequiresAdminRole(t *testing.T) {
	for name, actor := range map[string]*userdomain.User{
		"no roles at all":                    jobsAdminUser("nobody", "acme", []string{}),
		"system_admin without an admin role": jobsAdminUser("root", tenancydomain.DefaultTenantID, []string{"system_admin"}),
	} {
		srv := newJobsAdminServer(t, actor)
		if rec := srv.get("/realms/" + srv.actorRealm + "/api/admin/v1/jobs"); rec.Code != http.StatusForbidden {
			t.Errorf("%s: status=%d body=%s", name, rec.Code, rec.Body.String())
		}
	}
}

//spec:covers REQ-JOBS-012: 絞り込みは許可された語彙に限り、未知の値は無視せず拒否する。
//verify:operation ListJobs: 未知の status、kind、lane の要求に対する 400 invalid_request の Problem Details を照合する。
func TestListJobsRejectsAnUnknownFilterValue(t *testing.T) {
	srv := newJobsAdminServer(t, jobsAdminUser("admin", "acme", []string{"admin"}))
	for _, query := range []string{"status=nonsense", "kind=nonsense", "lane=nonsense"} {
		rec := srv.get("/realms/acme/api/admin/v1/jobs?" + query)
		assertJobProblem(t, rec, http.StatusBadRequest, "invalid_request")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status=%d body=%s", query, rec.Code, rec.Body.String())
		}
	}
}

//spec:covers REQ-JOBS-012: 種別で絞り込める。
func TestListJobsFiltersByKind(t *testing.T) {
	srv := newJobsAdminServer(t, jobsAdminUser("admin", "acme", []string{"admin"}))
	body := decodeJobList(t, srv.get("/realms/acme/api/admin/v1/jobs?kind=user_import_apply"))
	if len(body.Jobs) != 1 || body.Jobs[0].Kind != "user_import_apply" {
		t.Fatalf("kind filter returned %+v", body.Jobs)
	}
}

// 制御面主体の資格を持つ実行者でも変わらない。REQ-JOBS-012。
//
//spec:covers EX-JOBS-012-04: テナント管理経路は横断を求める入力を添えても要求先テナントへ閉じる。
func TestListJobsIgnoresAnyCrossTenantInput(t *testing.T) {
	for name, actor := range map[string]*userdomain.User{
		"tenant admin": jobsAdminUser("admin", "acme", []string{"admin"}),
		"control-plane operator holding admin as well": jobsAdminUser(
			"root", tenancydomain.DefaultTenantID, []string{"admin", "system_admin"}),
	} {
		srv := newJobsAdminServer(t, actor)
		body := decodeJobList(t, srv.get("/realms/"+srv.actorRealm+"/api/admin/v1/jobs?all_tenants=true"))
		for _, j := range body.Jobs {
			if j.TenantID != actor.TenantID {
				t.Errorf("%s: tenant route returned tenant %q, want only %q", name, j.TenantID, actor.TenantID)
			}
		}
	}
}

// 1 件参照、取り消しを提供する。REQ-JOBS-015。
//
//spec:covers REQ-JOBS-015, EX-JOBS-015-01: システム経路は制御面主体に対し、admin ロールなしで全テナントの一覧、
//verify:operation ListSystemJobs: 制御面管理者による 200 の一覧本文に全テナントの Job を含むことを照合する。
//verify:operation GetSystemJob: 他テナントの Job を指定した GET の 200 本文の識別子、所属、状態と実行情報を照合する。
//verify:operation CancelSystemJob: 他テナントの Job の取り消しに対する 200 本文と保存後の canceled を照合する。
func TestSystemJobHandlersSpanEveryTenant(t *testing.T) {
	srv := newJobsAdminServer(t, jobsAdminUser("root", tenancydomain.DefaultTenantID, []string{"system_admin"}))
	// 実行者は制御面テナントに所属するので、横断の対象は "acme" の Job である。
	foreign := srv.acmeJob

	body := decodeJobList(t, srv.get("/realms/default/api/admin/v1/system/jobs"))
	if len(body.Jobs) != 3 {
		t.Fatalf("system route saw %d jobs, want every tenant's 3", len(body.Jobs))
	}

	detail := srv.get("/realms/default/api/admin/v1/system/jobs/" + foreign.ID)
	assertJobResponse(t, detail, foreign.ID, "acme", "queued")
	if detail.Code != http.StatusOK {
		t.Fatalf("detail status=%d body=%s", detail.Code, detail.Body.String())
	}

	cancel := srv.cancelPath(t, "/realms/default/api/admin/v1/system/jobs/"+foreign.ID+"/cancel")
	assertJobResponse(t, cancel, foreign.ID, "acme", "canceled")
	if cancel.Code != http.StatusOK {
		t.Fatalf("cancel status=%d body=%s", cancel.Code, cancel.Body.String())
	}
	// 応答ではなく効果を読む。取り消したと答えつつ状態を変えないハンドラーは、応答だけを
	// 見るテストを同じように通過する。
	got, err := srv.repo.Get(t.Context(), foreign.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != jobsdomain.StatusCanceled {
		t.Fatalf("cross-tenant job status=%q, want %q", got.Status, jobsdomain.StatusCanceled)
	}
}

// 状態を変えない。止めるよう頼んだ運用者にとって、すでに終わっていたのか止まったのかは
// 別の事実である。REQ-JOBS-015。
//
//spec:covers EX-JOBS-015-04: システム経路でも、終端に達した Job の取り消しは成功として黙認せず拒否し、
//verify:operation CancelSystemJob: 終端の Job の取り消しは 409 job_not_cancelable の本文を返し、保存済み状態を維持する。
func TestCancelSystemJobRefusesATerminalJob(t *testing.T) {
	srv := newJobsAdminServer(t, jobsAdminUser("root", tenancydomain.DefaultTenantID, []string{"system_admin"}))
	foreign := srv.acmeJob

	// 先に取り消して終端へ送る。2 回目が拒否される側である。
	if first := srv.cancelPath(t, "/realms/default/api/admin/v1/system/jobs/"+foreign.ID+"/cancel"); first.Code != http.StatusOK {
		t.Fatalf("setup cancel status=%d body=%s", first.Code, first.Body.String())
	}
	before, err := srv.repo.Get(t.Context(), foreign.ID)
	if err != nil {
		t.Fatal(err)
	}

	again := srv.cancelPath(t, "/realms/default/api/admin/v1/system/jobs/"+foreign.ID+"/cancel")
	assertJobProblem(t, again, http.StatusConflict, "job_not_cancelable")
	if again.Code != http.StatusConflict {
		t.Fatalf("second cancel status=%d, want %d; body=%s", again.Code, http.StatusConflict, again.Body.String())
	}
	if !strings.Contains(again.Body.String(), "job_not_cancelable") {
		t.Errorf("refusal did not name job_not_cancelable: %s", again.Body.String())
	}
	after, err := srv.repo.Get(t.Context(), foreign.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !after.UpdatedAt.Equal(before.UpdatedAt) || after.Status != before.Status {
		t.Errorf("a refused cancel changed the job: before=%+v after=%+v", before, after)
	}
}

//spec:covers EX-JOBS-015-03: ブラウザーからの要求であることを証明できない取り消しは、Job を変えずに拒否される。
func TestSystemJobCancelRefusesWithoutBrowserProof(t *testing.T) {
	srv := newJobsAdminServer(t, jobsAdminUser("root", tenancydomain.DefaultTenantID, []string{"system_admin"}))
	foreign := srv.acmeJob
	refused := httptest.NewRecorder()
	srv.e.ServeHTTP(refused, httptest.NewRequest(http.MethodPost, "/realms/default/api/admin/v1/system/jobs/"+foreign.ID+"/cancel", http.NoBody))
	if refused.Code != http.StatusForbidden {
		t.Errorf("status=%d, want %d; body=%s", refused.Code, http.StatusForbidden, refused.Body.String())
	}
	// 応答ではなく効果を読む。拒否を書いてから取り消すハンドラーは、応答だけを見る
	// テストを同じように通過する。
	got, err := srv.repo.Get(t.Context(), foreign.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != jobsdomain.StatusQueued {
		t.Fatalf("a refused cancel changed the job to %q", got.Status)
	}
}

//spec:covers EX-JOBS-015-05: 直近の MFA のないセッションの Cookie によるシステム経路の取り消しは、step_up_required で拒否し、Job を変えない。
//verify:operation CancelSystemJob: 直近の MFA のないセッションの取り消し要求は 403 step_up_required の本文を返し、保存済み状態を維持する。
func TestCancelSystemJobRequiresRecentMfaSession(t *testing.T) {
	srv := newJobsAdminServer(t, jobsAdminUser("root", tenancydomain.DefaultTenantID, []string{"system_admin"}))
	srv.authn.AMR = []string{"pwd"}
	foreign := srv.acmeJob

	rec := srv.cancelPath(t, "/realms/default/api/admin/v1/system/jobs/"+foreign.ID+"/cancel")
	assertJobProblem(t, rec, http.StatusForbidden, "step_up_required")
	after, err := srv.repo.Get(t.Context(), foreign.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Status != foreign.Status || !after.UpdatedAt.Equal(foreign.UpdatedAt) {
		t.Errorf("a refused cancel changed the job: before=%+v after=%+v", foreign, after)
	}
}

//spec:covers EX-JOBS-015-02: システム経路は制御面主体でない実行者を拒否し、どのテナントの Job も返さない。
//verify:operation ListSystemJobs: 制御面主体でない実行者の一覧要求は 403 access_denied の本文を返す。
//verify:operation GetSystemJob: 制御面主体でない実行者の参照要求は 403 access_denied の本文を返し、Job を開示しない。
//verify:operation CancelSystemJob: 制御面主体でない実行者の取り消し要求は 403 access_denied の本文を返し、Job を変更しない。
func TestSystemJobRoutesRefuseNonControlPlaneActor(t *testing.T) {
	for name, actor := range map[string]*userdomain.User{
		"tenant admin at the control plane":      jobsAdminUser("admin", tenancydomain.DefaultTenantID, []string{"admin"}),
		"system_admin outside the control plane": jobsAdminUser("root", "acme", []string{"system_admin", "admin"}),
	} {
		srv := newJobsAdminServer(t, actor)
		// どちらの実行者からも他テナントに当たる Job を対象にする。
		foreign := srv.acmeJob
		if actor.TenantID == "acme" {
			foreign = srv.otherJob
		}
		base := "/realms/" + srv.actorRealm + "/api/admin/v1/system/jobs"
		for _, path := range []string{base, base + "/" + foreign.ID} {
			rec := srv.get(path)
			assertJobProblem(t, rec, http.StatusForbidden, "access_denied")
			if rec.Code != http.StatusForbidden {
				t.Errorf("%s: %s status=%d want %d body=%s", name, path, rec.Code, http.StatusForbidden, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), foreign.ID) {
				t.Errorf("%s: %s leaked job %q: %s", name, path, foreign.ID, rec.Body.String())
			}
		}
		// 取り消しは拒否のうえ、対象の状態を変えない。
		cancel := srv.cancelPath(t, base+"/"+foreign.ID+"/cancel")
		assertJobProblem(t, cancel, http.StatusForbidden, "access_denied")
		if cancel.Code != http.StatusForbidden {
			t.Errorf("%s: cancel status=%d want %d body=%s", name, cancel.Code, http.StatusForbidden, cancel.Body.String())
		}
		got, err := srv.repo.Get(t.Context(), foreign.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status == jobsdomain.StatusCanceled {
			t.Errorf("%s: refused cancel still canceled job %q", name, foreign.ID)
		}
	}
}

//spec:covers REQ-JOBS-012: 一覧の続きは Link ヘッダーの署名付きカーソルが運び、prev は新しい側のページを返す。
//verify:operation ListJobs: 2 ページ目以降の本文と Link ヘッダーの rel を照合する。
func TestListJobsPaginatesThroughLinkCursors(t *testing.T) {
	srv := newJobsAdminServer(t, jobsAdminUser("admin", "acme", []string{"admin"}))
	base := "/realms/acme/api/admin/v1/jobs?limit=1"

	first := srv.get(base)
	body := decodeJobList(t, first)
	if len(body.Jobs) != 1 || body.Jobs[0].ID != srv.acmeJob.ID {
		t.Fatalf("first page = %+v, want the newest job only", body.Jobs)
	}
	if strings.Contains(first.Body.String(), "next_cursor") {
		t.Fatalf("body still carries next_cursor: %s", first.Body.String())
	}
	next := jobLinkCursor(t, first, "next")
	if next == "" {
		t.Fatalf("first page Link header = %q, want a next link", first.Header().Get("Link"))
	}
	if jobLinkCursor(t, first, "prev") != "" {
		t.Fatalf("first page must not offer prev: %s", first.Header().Get("Link"))
	}

	second := srv.get(base + "&cursor=" + url.QueryEscape(next))
	body = decodeJobList(t, second)
	if len(body.Jobs) != 1 || body.Jobs[0].ID != srv.acmeImport.ID {
		t.Fatalf("second page = %+v, want the oldest job", body.Jobs)
	}
	prev := jobLinkCursor(t, second, "prev")
	if prev == "" {
		t.Fatalf("second page Link header = %q, want a prev link", second.Header().Get("Link"))
	}
	if jobLinkCursor(t, second, "next") != "" {
		t.Fatalf("last page must not offer next: %s", second.Header().Get("Link"))
	}

	back := srv.get(base + "&cursor=" + url.QueryEscape(prev))
	body = decodeJobList(t, back)
	if len(body.Jobs) != 1 || body.Jobs[0].ID != srv.acmeJob.ID {
		t.Fatalf("prev page = %+v, want the newest job again", body.Jobs)
	}

	// 絞り込みを変えたカーソルは、黙って別の位置へ読み替えず拒否する。
	bad := srv.get("/realms/acme/api/admin/v1/jobs?limit=1&lane=bulk&cursor=" + url.QueryEscape(next))
	assertJobProblem(t, bad, http.StatusBadRequest, "invalid_request")
}

//spec:covers REQ-JOBS-012: 他テナントの Job は id を知っていても存在しないものとして扱う。
//verify:operation GetJob: 他テナントと存在しない ID に対する 404 job_not_found の本文を照合する。
func TestGetJobHidesAnotherTenant(t *testing.T) {
	srv := newJobsAdminServer(t, jobsAdminUser("admin", "acme", []string{"admin"}))
	rec := srv.get("/realms/acme/api/admin/v1/jobs/" + srv.otherJob.ID)
	assertJobProblem(t, rec, http.StatusNotFound, "job_not_found")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	// 存在しない id と同じ応答であること。
	missing := srv.get("/realms/acme/api/admin/v1/jobs/does-not-exist")
	assertJobProblem(t, missing, http.StatusNotFound, "job_not_found")
	if missing.Code != rec.Code {
		t.Fatalf("an unknown id answered %d while another tenant's answered %d", missing.Code, rec.Code)
	}
}

//spec:covers REQ-JOBS-013: 終端に達していない Job を取り消せ、JobCanceled が発行される。
//verify:operation CancelJob: 取り消しの 200 本文に canceled の Job を返し、JobCanceled を一度発行する。
func TestCancelJob(t *testing.T) {
	srv := newJobsAdminServer(t, jobsAdminUser("admin", "acme", []string{"admin"}))
	rec := srv.cancel(t, srv.acmeJob.ID)
	assertJobResponse(t, rec, srv.acmeJob.ID, "acme", "canceled")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != string(jobsdomain.StatusCanceled) {
		t.Fatalf("status = %q, want canceled", body.Status)
	}
	var canceled int
	for _, e := range srv.emitted {
		if _, ok := e.(*jobsdomain.JobCanceled); ok {
			canceled++
		}
	}
	if canceled != 1 {
		t.Fatalf("emitted %d JobCanceled events, want 1", canceled)
	}
}

// 経路の組み立てが減算のない取り消しへ届くと、取り消した Job の枠が戻らず、テナントは
// 上限に達した後で投入できなくなる。拒否した取り消しは枠を二重に戻さない。
//
//spec:covers REQ-JOBS-013: 取り消しを受理すると active_jobs の使用量を一つ減らし、終端の Job の取り消しは使用量を変えない。
func TestCancelJobReleasesTheActiveJobsQuota(t *testing.T) {
	srv := newJobsAdminServer(t, jobsAdminUser("admin", "acme", []string{"admin"}))
	ctx := context.Background()
	// 種まきの二件の Job が投入の時に加算した分を表す。
	if err := srv.quotas.CheckAndIncrement(ctx, "acme", tenancydomain.ResourceActiveJobs, 2); err != nil {
		t.Fatal(err)
	}
	if rec := srv.cancel(t, srv.acmeJob.ID); rec.Code != http.StatusOK {
		t.Fatalf("cancel status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertActiveJobs(t, srv.quotas, "acme", 1)
	if rec := srv.cancel(t, srv.acmeJob.ID); rec.Code != http.StatusConflict {
		t.Fatalf("second cancel status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertActiveJobs(t, srv.quotas, "acme", 1)
}

func assertActiveJobs(t *testing.T, quotas tenantports.QuotaRepository, tenantID string, want int) {
	t.Helper()
	usage, err := quotas.GetUsage(context.Background(), tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if usage.ActiveJobs != want {
		t.Fatalf("active_jobs usage = %d, want %d", usage.ActiveJobs, want)
	}
}

//spec:covers REQ-JOBS-013: 終端に達した Job の取り消しは成功として黙認せず 409 で拒否する。
func TestCancelJobRefusesATerminalJob(t *testing.T) {
	srv := newJobsAdminServer(t, jobsAdminUser("admin", "acme", []string{"admin"}))
	if rec := srv.cancel(t, srv.acmeJob.ID); rec.Code != http.StatusOK {
		t.Fatalf("first cancel status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec := srv.cancel(t, srv.acmeJob.ID)
	if rec.Code != http.StatusConflict {
		t.Fatalf("second cancel status=%d body=%s", rec.Code, rec.Body.String())
	}
}

//spec:covers EX-JOBS-013-04: 他テナントの Job の取り消しは存在しない id と同じ 404 で拒否され、その Job は queued のまま残る。
func TestCancelJobHidesAnotherTenant(t *testing.T) {
	srv := newJobsAdminServer(t, jobsAdminUser("admin", "acme", []string{"admin"}))
	rec := srv.cancel(t, srv.otherJob.ID)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if missing := srv.cancel(t, "does-not-exist"); missing.Code != rec.Code {
		t.Fatalf("an unknown id answered %d while another tenant's answered %d", missing.Code, rec.Code)
	}
	got, err := srv.repo.Get(context.Background(), srv.otherJob.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != jobsdomain.StatusQueued {
		t.Fatalf("a refused cross-tenant cancel changed the job to %q", got.Status)
	}
}

// 状態を変える経路は CSRF を伴わない要求を受け付けない。
func TestCancelJobRequiresBrowserVerification(t *testing.T) {
	srv := newJobsAdminServer(t, jobsAdminUser("admin", "acme", []string{"admin"}))
	req := httptest.NewRequest(http.MethodPost, "/realms/acme/api/admin/v1/jobs/"+srv.acmeJob.ID+"/cancel", http.NoBody)
	rec := httptest.NewRecorder()
	srv.e.ServeHTTP(rec, req)
	if rec.Code == http.StatusOK {
		t.Fatalf("a request without CSRF succeeded: body=%s", rec.Body.String())
	}
	got, err := srv.repo.Get(context.Background(), srv.acmeJob.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != jobsdomain.StatusQueued {
		t.Fatalf("the job changed to %q despite a refused request", got.Status)
	}
}

//spec:covers EX-JOBS-012-01: 自テナントの一覧は自テナントの Job だけを新しい順に返し、他テナントの Job を件数にも含めず、params、result、dedup_key を含まない。他テナントの Job の 1 件参照は存在しない id と同じ応答になる。
//verify:operation ListJobs: 200 の一覧本文は自テナントの Job を新しい順に返し、ハンドラーの入出力と他テナントの Job を含まない。
func TestTenantAdministratorListsOnlyTheirTenantsJobsNewestFirst(t *testing.T) {
	srv := newJobsAdminServer(t, jobsAdminUser("admin", "acme", []string{"admin"}))
	rec := srv.get("/realms/acme/api/admin/v1/jobs")
	body := decodeJobList(t, rec)
	var ids []string
	for _, j := range body.Jobs {
		ids = append(ids, j.ID)
	}
	if want := []string{srv.acmeJob.ID, srv.acmeImport.ID}; strings.Join(ids, ",") != strings.Join(want, ",") {
		t.Fatalf("listed %v, want acme's jobs newest first %v", ids, want)
	}
	if strings.Contains(rec.Body.String(), srv.otherJob.ID) {
		t.Fatalf("another tenant's job appeared in the listing: %s", rec.Body.String())
	}
	var raw struct {
		Jobs []map[string]any `json:"jobs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	for _, job := range raw.Jobs {
		for _, forbidden := range []string{"params", "result", "dedup_key"} {
			if _, present := job[forbidden]; present {
				t.Fatalf("listing carries %q: %v", forbidden, job)
			}
		}
	}
	if strings.Contains(rec.Body.String(), "seed:") {
		t.Fatalf("a dedup key leaked into the listing: %s", rec.Body.String())
	}

	foreign := srv.get("/realms/acme/api/admin/v1/jobs/" + srv.otherJob.ID)
	missing := srv.get("/realms/acme/api/admin/v1/jobs/does-not-exist")
	if foreign.Code != http.StatusNotFound || missing.Code != foreign.Code {
		t.Fatalf("another tenant's job answered %d, an unknown id %d; want the same 404", foreign.Code, missing.Code)
	}
}

//spec:covers EX-JOBS-012-03: 状態、種別、レーンの絞り込みは、それぞれとその組み合わせに一致する自テナントの Job だけを返す。
func TestListJobsFiltersByStatusKindAndLane(t *testing.T) {
	srv := newJobsAdminServer(t, jobsAdminUser("admin", "acme", []string{"admin"}))
	// 状態で分けられるよう、acme の noop_echo を取り消しておく。
	if _, err := srv.repo.Cancel(context.Background(), srv.acmeJob.ID, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]string{
		"status=canceled": srv.acmeJob.ID,
		"status=queued":   srv.acmeImport.ID,
		// 制御面テナントにも noop_echo があるが、自テナントに閉じる。
		"kind=noop_echo": srv.acmeJob.ID,
		"lane=bulk":      srv.acmeImport.ID,
		"lane=default":   srv.acmeJob.ID,
		"status=queued&kind=user_import_apply&lane=bulk": srv.acmeImport.ID,
	} {
		body := decodeJobList(t, srv.get("/realms/acme/api/admin/v1/jobs?"+query))
		if len(body.Jobs) != 1 || body.Jobs[0].ID != want {
			t.Errorf("%s returned %+v, want only %s", query, body.Jobs, want)
		}
	}
	if body := decodeJobList(t, srv.get("/realms/acme/api/admin/v1/jobs?status=canceled&lane=bulk")); len(body.Jobs) != 0 {
		t.Errorf("a combination matching nothing returned %+v", body.Jobs)
	}
}

//spec:covers EX-JOBS-013-03: 既に succeeded、failed、canceled の Job の取り消しは 409 job_not_cancelable で拒否され、状態も更新時刻も変わらない。
//verify:operation CancelJob: 各終端状態の取り消し要求は 409 job_not_cancelable の本文を返し、状態と更新時刻を維持する。
func TestCancelJobRefusesEveryTerminalState(t *testing.T) {
	now := time.Now().UTC()
	for state, finish := range map[jobsdomain.JobStatus]func(*testing.T, *jobsTestServer){
		jobsdomain.StatusSucceeded: func(t *testing.T, srv *jobsTestServer) {
			t.Helper()
			claimJobs(t, srv, now)
			if _, err := srv.repo.Complete(context.Background(), srv.acmeJob.ID, "worker-1", json.RawMessage(`{}`), now); err != nil {
				t.Fatal(err)
			}
		},
		jobsdomain.StatusFailed: func(t *testing.T, srv *jobsTestServer) {
			t.Helper()
			claimJobs(t, srv, now)
			if _, err := srv.repo.Fail(context.Background(), srv.acmeJob.ID, "worker-1", jobsports.FailOutcome{NextStatus: jobsdomain.StatusFailed, Error: "permanent"}, now); err != nil {
				t.Fatal(err)
			}
		},
		jobsdomain.StatusCanceled: func(t *testing.T, srv *jobsTestServer) {
			t.Helper()
			if _, err := srv.repo.Cancel(context.Background(), srv.acmeJob.ID, now); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(string(state), func(t *testing.T) {
			srv := newJobsAdminServer(t, jobsAdminUser("admin", "acme", []string{"admin"}))
			finish(t, srv)
			before, err := srv.repo.Get(context.Background(), srv.acmeJob.ID)
			if err != nil {
				t.Fatal(err)
			}
			if before.Status != state {
				t.Fatalf("setup left the job %q, want %q", before.Status, state)
			}
			rec := srv.cancel(t, srv.acmeJob.ID)
			assertJobProblem(t, rec, http.StatusConflict, "job_not_cancelable")
			if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "job_not_cancelable") {
				t.Fatalf("status=%d body=%s, want 409 job_not_cancelable", rec.Code, rec.Body.String())
			}
			after, err := srv.repo.Get(context.Background(), srv.acmeJob.ID)
			if err != nil {
				t.Fatal(err)
			}
			if after.Status != before.Status || !after.UpdatedAt.Equal(before.UpdatedAt) {
				t.Fatalf("a refused cancel changed the job: before=%+v after=%+v", before, after)
			}
		})
	}
}

// claimJobs は既定レーンの Job を worker-1 で取得する。acmeJob はここで running になる。
func claimJobs(t *testing.T, srv *jobsTestServer, now time.Time) {
	t.Helper()
	if _, err := srv.repo.ClaimBatch(context.Background(), "worker-1", jobsdomain.LaneDefault, 10, time.Minute, now); err != nil {
		t.Fatal(err)
	}
}

// progressReportingRepo は進捗を報告済みの Job を返す保存先である。進捗を書く経路は
// まだ無いので、読み出しの側で差し込む。
type progressReportingRepo struct {
	jobsports.JobRepository
	progress *jobsdomain.JobProgress
}

func (r progressReportingRepo) Get(ctx context.Context, id string) (*jobsdomain.Job, error) {
	job, err := r.JobRepository.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	job.Progress = r.progress
	return job, nil
}

//spec:covers EX-JOBS-014-01: Job の詳細は進捗、試行回数、上限、リースの保有者と期限、失敗理由、レーン、状態、時刻を返し、params と result は本文のどこにも現れない。
//verify:operation GetJob: 実際の GET の 200 本文から進捗、試行回数、リース、失敗理由と時刻を照合し、ハンドラーの入出力を含まないことを検査する。
func TestGetJobReturnsOperationalDetailWithoutHandlerInputOrOutput(t *testing.T) {
	percent, message := 40, "4 of 10 rows"
	progress := &jobsdomain.JobProgress{Percent: &percent, Message: &message, UpdatedAt: time.Date(2026, 3, 1, 0, 5, 0, 0, time.UTC)}
	srv := newJobsAdminServerServing(t, jobsAdminUser("admin", "acme", []string{"admin"}), func(repo jobsports.JobRepository) jobsports.JobRepository {
		return progressReportingRepo{JobRepository: repo, progress: progress}
	})
	// 1 回目は失敗して再試行へ戻り、2 回目の取得で running になる。失敗理由は残る。
	now := time.Date(2026, 3, 1, 0, 10, 0, 0, time.UTC)
	claimJobs(t, srv, now)
	if _, err := srv.repo.Fail(context.Background(), srv.acmeJob.ID, "worker-1", jobsports.FailOutcome{NextStatus: jobsdomain.StatusQueued, RunAt: now, Error: "smtp timeout"}, now); err != nil {
		t.Fatal(err)
	}
	claimJobs(t, srv, now)

	rec := srv.get("/realms/acme/api/admin/v1/jobs/" + srv.acmeJob.ID)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var detail map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"status": "running", "lane": "default", "attempts": float64(2), "max_attempts": float64(3),
		"error": "smtp timeout", "lease_owner": "worker-1",
	}
	for field, value := range want {
		if detail[field] != value {
			t.Errorf("%s = %v, want %v", field, detail[field], value)
		}
	}
	for _, field := range []string{"lease_expires_at", "run_at", "created_at", "updated_at"} {
		if s, ok := detail[field].(string); !ok || s == "" {
			t.Errorf("%s = %v, want a timestamp", field, detail[field])
		}
	}
	gotProgress, ok := detail["progress"].(map[string]any)
	if !ok || gotProgress["percent"] != float64(40) || gotProgress["message"] != message {
		t.Errorf("progress = %v, want the reported progress", detail["progress"])
	}
	for _, forbidden := range []string{"params", "result", "dedup_key"} {
		if _, present := detail[forbidden]; present {
			t.Errorf("detail carries %q", forbidden)
		}
	}
	if strings.Contains(rec.Body.String(), "alice@example.test") {
		t.Fatalf("handler params leaked into the detail: %s", rec.Body.String())
	}
}

func (jobsTenantRepo) Discard(context.Context, string) error { return nil }
