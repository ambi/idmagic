package handlers_http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/authentication"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"

	"github.com/ambi/idmagic/idmagic/shared/spec"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	groupusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/group/usecases"
	"github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_server"
	idmusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/usecases"
	userusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/user/usecases"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/jobs"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	"github.com/labstack/echo/v5"
)

type exportTestHandler struct {
	echo      *echo.Echo
	users     *pgstore.UserRepository
	groups    *pgstore.GroupRepository
	jobRepo   jobsports.JobRepository
	artifacts *pgstore.CSVArtifactStore
}

func newExportTestHandler(t *testing.T, options ...func(*testing_server.Server)) exportTestHandler {
	t.Helper()
	users := pgstore.NewUserRepository(t)
	groups := pgstore.NewGroupRepository(t)
	jobRepo := jobs.NewPostgresModule(pgstore.DB(t)).Repo
	artifacts := pgstore.NewCSVArtifactStore(t)
	now := time.Now().UTC()
	email := "alice@example.com"
	users.Seed(&userdomain.User{ID: pgstore.ID("admin"), PreferredUsername: "admin", PasswordHash: "unused", Roles: []string{"admin"}, TenantID: tenancydomain.DefaultTenantID, CreatedAt: now, UpdatedAt: now})
	users.Seed(&userdomain.User{ID: pgstore.ID("u1"), PreferredUsername: "alice", PasswordHash: "unused", Email: &email, TenantID: tenancydomain.DefaultTenantID, CreatedAt: now, UpdatedAt: now})
	if err := groups.Create(context.Background(), &groupdomain.Group{ID: pgstore.ID("g1"), TenantID: tenancydomain.DefaultTenantID, Name: "engineering", Roles: []string{"dev"}, MembershipType: groupdomain.GroupMembershipManual, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if _, err := groups.AddMember(context.Background(), &groupdomain.GroupMember{GroupID: pgstore.ID("g1"), UserID: pgstore.ID("u1"), Source: groupdomain.MembershipSourceManual, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}

	server := moduleServer{
		Module: idmanagement.Module{
			UserRepo: users, GroupRepo: groups, AgentRepo: pgstore.NewAgentRepository(t), CSVArtifacts: artifacts,
		},
		Routes: idmanagement.RouteDeps{
			LifecycleDeps: idmanagement.LifecycleDeps{PasswordHasher: testing_passwords.NewHasher()},
			JobRepo:       jobRepo,
			EmailSender:   mockEmailSender{},
		},
		AuthnResolver: authentication.DemoHeaderResolver{},
	}
	for _, option := range options {
		option(&server.Server)
	}
	// 投入器と取り消しは、オプションが差し替えたクォータを使うように、オプションの適用後に作る。
	quotas := server.Routes.QuotaRepo
	if quotas == nil {
		quotas = tenancy.NewQuotaRepository(pgstore.DB(t))
	}
	server.Routes.JobEnqueuer = jobs.NewEnqueuer(jobRepo, quotas, func(spec.DomainEvent) {})
	server.Routes.JobCanceler = jobs.NewCanceler(jobRepo, quotas, func(spec.DomainEvent) {})
	return exportTestHandler{echo: newModuleServer(server), users: users, groups: groups, jobRepo: jobRepo, artifacts: artifacts}
}

// runExportJob drives the queued export Job to succeeded the way the worker
// would, so the HTTP download path can be exercised without a live worker.
func (h exportTestHandler) runExportJob(t *testing.T, exportID string) {
	t.Helper()
	ctx := context.Background()
	job, err := h.jobRepo.Get(ctx, exportID)
	if err != nil {
		t.Fatal(err)
	}
	deps := idmusecases.DataExportDeps{
		UserRepo: h.users, GroupRepo: h.groups, JobRepo: h.jobRepo, CSVArtifacts: h.artifacts,
		UserCSVExporter: userusecases.UserCSVExporter{
			Deps:   userusecases.UserCSVExportDeps{UserRepo: h.users, SchemaReader: userusecases.TenantUserCSVSchemaReader{}, Artifacts: h.artifacts},
			Policy: idmdomain.DefaultCSVTransferPolicy(),
		},
		GroupMembershipCSVExporter: groupusecases.GroupMembershipCSVExporter{
			Deps: groupusecases.GroupMembershipCSVExportDeps{
				GroupRepo: h.groups, UserRepo: h.users, Artifacts: h.artifacts,
			},
			Policy: idmdomain.DefaultCSVTransferPolicy(),
		},
	}
	raw, err := idmusecases.DataExportHandler(deps)(ctx, job)
	if err != nil {
		t.Fatalf("run export job: %v", err)
	}
	if _, err := h.jobRepo.ClaimBatch(ctx, "w1", jobsdomain.LaneBulk, 10, time.Minute, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if _, err := h.jobRepo.Complete(ctx, exportID, "w1", raw, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
}

func (h exportTestHandler) assertNoRunnableExportJobs(t *testing.T) {
	t.Helper()
	jobsList, err := h.jobRepo.ClaimBatch(context.Background(), "w1", jobsdomain.LaneBulk, 10, time.Minute, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(jobsList) != 0 {
		t.Fatalf("refused export left %d runnable job(s): %+v", len(jobsList), jobsList)
	}
}

//spec:covers REQ-IDMANAGEMENT-039: ジョブの保存先が未構成の開始は 503 jobs_unavailable を返し、ジョブとイベントを残さない。
//verify:operation StartUserCsvExport: ジョブ保存先の未構成に対する 503 の Problem Details と無作用。
//verify:operation StartGroupCsvExport: ジョブ保存先の未構成に対する 503 の Problem Details と無作用。
//verify:operation StartGroupMemberCsvExport: ジョブ保存先の未構成に対する 503 の Problem Details と無作用。
func TestDataExportHTTPRejectsAnUnavailableJobService(t *testing.T) {
	for _, tc := range []struct {
		name, path, column string
	}{
		{"users", "/api/admin/v1/users/exports", "preferred_username"},
		{"groups", "/api/admin/v1/groups/exports", "name"},
		{"members", "/api/admin/v1/groups/" + pgstore.ID("g1") + "/members/exports", "user_id"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requested []spec.DomainEvent
			h := newExportTestHandler(t, func(deps *testing_server.Server) {
				deps.Routes.JobRepo = nil
				deps.Emit = func(event spec.DomainEvent) {
					if event.EventType() == "DataExportRequested" {
						requested = append(requested, event)
					}
				}
			})
			csrf, cookie := adminCSRF(t, h.echo)
			response := adminJSONRequest(t, h.echo, http.MethodPost, tc.path, csrf, cookie, map[string]any{"columns": []string{tc.column}})
			var problem struct {
				Type   string `json:"type"`
				Status int    `json:"status"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusServiceUnavailable || problem.Status != http.StatusServiceUnavailable ||
				problem.Type != "urn:idmagic:error:jobs_unavailable" || response.Header().Get("Content-Type") != "application/problem+json" {
				t.Fatalf("status=%d content-type=%q body=%s, want 503 jobs_unavailable Problem Details", response.Code, response.Header().Get("Content-Type"), response.Body.String())
			}
			h.assertNoRunnableExportJobs(t)
			if len(requested) != 0 {
				t.Fatalf("refused export emitted %d DataExportRequested event(s)", len(requested))
			}
		})
	}
}

//spec:covers REQ-IDMANAGEMENT-027: テナント定義の列を使って開始し、選択列をジョブとイベントに保持する。許可外の列ではジョブとイベントを残さない。
//verify:operation StartGroupCsvExport: テナント定義の列への 202 の本文と投入結果、許可外の列への 422 の Problem Details と無作用。
func TestDataExportHTTP_GroupCustomColumns(t *testing.T) {
	for _, tc := range []struct {
		name    string
		columns []string
		accept  bool
	}{
		{"defined", []string{"custom:cost_center", "name", "email", "roles", "membership_type", "id"}, true},
		{"unknown", []string{"name", "custom:unknown"}, false},
		{"other-tenant", []string{"name", "custom:other_only"}, false},
		{"duplicate", []string{"custom:cost_center", "custom:cost_center"}, false},
		{"password", []string{"name", "password_hash"}, false},
		{"attribute-alias", []string{"name", "attr:cost_center"}, false},
		{"empty", []string{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			schemas := pgstore.NewTenantGroupAttributeSchemaRepository(t)
			now := time.Now().UTC()
			for tenantID, key := range map[string]string{tenancydomain.DefaultTenantID: "cost_center", pgstore.ID("other-tenant"): "other_only"} {
				if err := testing_put.GroupAttributeSchema(ctx, schemas, &groupdomain.TenantGroupAttributeSchema{
					TenantID: tenantID, CreatedAt: now, UpdatedAt: now,
					Attributes: []groupdomain.GroupAttributeDef{{Key: key, Type: idmdomain.AttributeTypeString}},
				}); err != nil {
					t.Fatal(err)
				}
			}
			var events []*idmdomain.DataExportRequested
			h := newExportTestHandler(t, func(deps *testing_server.Server) {
				deps.Module.GroupAttrSchemaRepo = schemas
				deps.Emit = func(event spec.DomainEvent) {
					if requested, ok := event.(*idmdomain.DataExportRequested); ok {
						events = append(events, requested)
					}
				}
			})
			csrf, cookie := adminCSRF(t, h.echo)
			response := adminJSONRequest(t, h.echo, http.MethodPost, "/api/admin/v1/groups/exports", csrf, cookie, map[string]any{"columns": tc.columns})
			if !tc.accept {
				idmContractProblem(t, response, http.StatusUnprocessableEntity, "invalid_columns")
				h.assertNoRunnableExportJobs(t)
				if len(events) != 0 {
					t.Fatalf("refused export emitted events: %+v", events)
				}
				return
			}
			if response.Code != http.StatusAccepted || response.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("start status=%d content-type=%q body=%s", response.Code, response.Header().Get("Content-Type"), response.Body.String())
			}
			var started struct {
				ID               string   `json:"id"`
				Status           string   `json:"status"`
				Target           string   `json:"target"`
				Format           string   `json:"format"`
				RequestedBy      string   `json:"requested_by"`
				RequestedColumns []string `json:"requested_columns"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &started); err != nil {
				t.Fatal(err)
			}
			if started.ID == "" || started.Status != "queued" || started.Target != "group" || started.Format != "csv" || started.RequestedBy != pgstore.ID("admin") || !slices.Equal(started.RequestedColumns, tc.columns) {
				t.Fatalf("unexpected start body: %s", response.Body.String())
			}
			queued, err := h.jobRepo.ClaimBatch(ctx, "w1", jobsdomain.LaneBulk, 10, time.Minute, now.Add(time.Minute))
			if err != nil || len(queued) != 1 {
				t.Fatalf("runnable jobs=%+v err=%v, want one export", queued, err)
			}
			job := queued[0]
			var params idmusecases.DataExportParams
			if err := json.Unmarshal(job.Params, &params); err != nil {
				t.Fatal(err)
			}
			if job.ID != started.ID || job.Kind != idmusecases.KindDataExport || job.TenantID != tenancydomain.DefaultTenantID || params.Target != "group" || params.ActorUserID != pgstore.ID("admin") || !slices.Equal(params.Columns, tc.columns) {
				t.Fatalf("job=%+v params=%+v, want requested group columns", job, params)
			}
			if len(events) != 1 || events[0].ExportID != started.ID || events[0].TenantID != tenancydomain.DefaultTenantID || events[0].ActorUserID != pgstore.ID("admin") || events[0].Target != "group" || !slices.Equal(events[0].RequestedColumns, tc.columns) {
				t.Fatalf("requested events=%+v, want one event with requested columns", events)
			}
		})
	}
}

func TestDataExportHTTP_UserFullFlow(t *testing.T) {
	h := newExportTestHandler(t)
	e := h.echo
	csrf, cookie := adminCSRF(t, e)

	// Start (202, queued). Target is the /users/ path, not a body field.
	start := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/users/exports", csrf, cookie, map[string]any{
		"columns": []string{"preferred_username", "email"},
	})
	if start.Code != http.StatusAccepted {
		t.Fatalf("start status=%d body=%s", start.Code, start.Body.String())
	}
	var started struct {
		ID           string `json:"id"`
		Status       string `json:"status"`
		Target       string `json:"target"`
		Downloadable bool   `json:"downloadable"`
	}
	_ = json.Unmarshal(start.Body.Bytes(), &started)
	if started.ID == "" || started.Status != "queued" || started.Target != "user" || started.Downloadable {
		t.Fatalf("unexpected start body: %s", start.Body.String())
	}

	// List under /users/exports contains it.
	list := adminJSONRequest(t, e, http.MethodGet, "/api/admin/v1/users/exports", csrf, cookie, nil)
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), started.ID) {
		t.Fatalf("list status=%d body=%s", list.Code, list.Body.String())
	}

	// A user export id must not resolve under /groups/exports (per-type isolation).
	cross := adminJSONRequest(t, e, http.MethodGet, "/api/admin/v1/groups/exports/"+started.ID, csrf, cookie, nil)
	if cross.Code != http.StatusNotFound {
		t.Fatalf("cross-type get status=%d, want 404", cross.Code)
	}

	// Download before completion is rejected.
	early := adminJSONRequest(t, e, http.MethodGet, "/api/admin/v1/users/exports/"+started.ID+"/file", csrf, cookie, nil)
	if early.Code != http.StatusConflict {
		t.Fatalf("early download status=%d, want 409", early.Code)
	}

	// Drive the job to succeeded, then download.
	h.runExportJob(t, started.ID)
	get := adminJSONRequest(t, e, http.MethodGet, "/api/admin/v1/users/exports/"+started.ID, csrf, cookie, nil)
	if get.Code != http.StatusOK || !strings.Contains(get.Body.String(), `"status":"succeeded"`) || !strings.Contains(get.Body.String(), `"downloadable":true`) {
		t.Fatalf("get status=%d body=%s", get.Code, get.Body.String())
	}
	dl := adminJSONRequest(t, e, http.MethodGet, "/api/admin/v1/users/exports/"+started.ID+"/file", csrf, cookie, nil)
	if dl.Code != http.StatusOK {
		t.Fatalf("download status=%d body=%s", dl.Code, dl.Body.String())
	}
	if ct := dl.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Errorf("content-type=%q, want text/csv", ct)
	}
	if cd := dl.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment") || !strings.Contains(cd, ".csv") {
		t.Errorf("content-disposition=%q", cd)
	}
	if !strings.Contains(dl.Body.String(), "alice") {
		t.Errorf("csv missing seeded user: %s", dl.Body.String())
	}
}

func TestDataExportHTTP_GroupMemberFlow(t *testing.T) {
	h := newExportTestHandler(t)
	e := h.echo
	csrf, cookie := adminCSRF(t, e)

	// Member export is nested under a specific group; group_id comes from the path.
	start := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/groups/"+pgstore.ID("g1")+"/members/exports", csrf, cookie, map[string]any{
		"columns": []string{"user_id", "source"},
	})
	if start.Code != http.StatusAccepted {
		t.Fatalf("member start status=%d body=%s", start.Code, start.Body.String())
	}
	var started struct {
		ID     string `json:"id"`
		Target string `json:"target"`
	}
	_ = json.Unmarshal(start.Body.Bytes(), &started)
	if started.Target != "group_membership" {
		t.Fatalf("unexpected member export target: %s", start.Body.String())
	}

	// The same export must not resolve under a different group.
	cross := adminJSONRequest(t, e, http.MethodGet, "/api/admin/v1/groups/other/members/exports/"+started.ID, csrf, cookie, nil)
	if cross.Code != http.StatusNotFound {
		t.Fatalf("cross-group member get status=%d, want 404", cross.Code)
	}
	if strings.Contains(cross.Body.String(), started.ID) {
		t.Fatalf("cross-group refusal leaked export %q: %s", started.ID, cross.Body.String())
	}

	h.runExportJob(t, started.ID)
	dl := adminJSONRequest(t, e, http.MethodGet, "/api/admin/v1/groups/"+pgstore.ID("g1")+"/members/exports/"+started.ID+"/file", csrf, cookie, nil)
	if dl.Code != http.StatusOK {
		t.Fatalf("member download status=%d body=%s", dl.Code, dl.Body.String())
	}
}

func TestDataExportHTTP_RejectsInvalidColumns(t *testing.T) {
	h := newExportTestHandler(t)
	e := h.echo
	csrf, cookie := adminCSRF(t, e)
	resp := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/users/exports", csrf, cookie, map[string]any{
		"columns": []string{"password_hash"},
	})
	if resp.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(resp.Body.String(), "urn:idmagic:error:invalid_columns") {
		t.Fatalf("status=%d body=%s", resp.Code, resp.Body.String())
	}
	h.assertNoRunnableExportJobs(t)
}

// 実行中ジョブ数の上限と、テナント資源クォータは別の概念である。前者は待てば通る
// 一時的な状態 (RFC 6585 の 429)、後者は解析できた内容の業務規則違反 (422) で、
// クライアントが再試行すべきかは code だけで判断できなければならない。
// 両者が `quota_exceeded` を共有していると、その判断ができない。
func TestDataExportHTTP_ActiveJobCeilingHasItsOwnCode(t *testing.T) {
	quotaRepo := tenancy.NewQuotaRepository(pgstore.DB(t))
	none := 0
	if err := quotaRepo.SetQuota(context.Background(), tenancydomain.DefaultTenantID,
		&tenancydomain.TenantQuota{ActiveJobs: &none}); err != nil {
		t.Fatal(err)
	}
	h := newExportTestHandler(t, func(deps *testing_server.Server) {
		deps.Routes.QuotaRepo = quotaRepo
	})
	e := h.echo
	csrf, cookie := adminCSRF(t, e)
	resp := adminJSONRequest(t, e, http.MethodPost, "/api/admin/v1/users/exports", csrf, cookie, map[string]any{
		"columns": []string{"preferred_username", "email"},
	})

	if resp.Code != http.StatusTooManyRequests {
		t.Fatalf("status=%d body=%s, want 429", resp.Code, resp.Body.String())
	}
	var problem struct {
		Type   string `json:"type"`
		Status int    `json:"status"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v (body=%s)", err, resp.Body.String())
	}
	if problem.Type != "urn:idmagic:error:active_job_quota_exceeded" {
		t.Fatalf("type=%q, want urn:idmagic:error:active_job_quota_exceeded", problem.Type)
	}
	// テナント資源クォータの 422 quota_exceeded と取り違えられないこと。
	if strings.Contains(resp.Body.String(), "urn:idmagic:error:quota_exceeded") {
		t.Fatalf("active job ceiling must not reuse the tenant resource quota code: %s", resp.Body.String())
	}
	// 拒否が何も通していないこと。実行待ちの export ジョブは 1 件も残っていない。
	h.assertNoRunnableExportJobs(t)
}

func TestDataExportHTTP_NotFoundForUnknownID(t *testing.T) {
	h := newExportTestHandler(t)
	e := h.echo
	csrf, cookie := adminCSRF(t, e)
	resp := adminJSONRequest(t, e, http.MethodGet, "/api/admin/v1/users/exports/00000000-0000-0000-0000-000000000000", csrf, cookie, nil)
	if resp.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", resp.Code, resp.Body.String())
	}
}

func TestDataExportHTTP_RequiresAdmin(t *testing.T) {
	h := newExportTestHandler(t)
	// A non-admin authenticated user must be denied (u1 is a regular user).
	request := httptest.NewRequest(http.MethodGet, "/realms/default/api/admin/v1/users/exports", http.NoBody)
	request.Header.Set("X-Demo-Sub", pgstore.ID("u1"))
	resp := httptest.NewRecorder()
	h.echo.ServeHTTP(resp, request)
	if resp.Code == http.StatusOK {
		t.Fatalf("non-admin list must not succeed, got %d body=%s", resp.Code, resp.Body.String())
	}
}
