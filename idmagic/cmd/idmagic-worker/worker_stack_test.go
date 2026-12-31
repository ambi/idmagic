package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/authentication"
	"github.com/ambi/idmagic/idmagic/cmd/internal/bootstrap"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/jobs"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	"github.com/ambi/idmagic/idmagic/provisioning"
	httpadapter "github.com/ambi/idmagic/idmagic/shared/http/server_http"
	"github.com/ambi/idmagic/idmagic/shared/logging"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext/cleartexttest"
	testingpasswords "github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
)

// workerStack は、本番と同じ組み立てを PostgreSQL の上に作り、公開 API と worker が同じ保存先を共有する環境である。
// 初期管理者とセッションだけを fixture にし、業務の設定と対象は公開 API で作る。
type workerStack struct {
	deps      *bootstrap.Dependencies
	db        *pgxpool.Pool
	issuer    string
	tenantCtx context.Context
	tenantID  string
	logger    logging.Logger
	e         *echo.Echo
	admin     string
}

func newWorkerStack(t *testing.T, newClient provisioning.TargetClientFactory) *workerStack {
	t.Helper()
	return newWorkerStackOn(t, pgtest.Require(t), newClient)
}

// newWorkerStackOn は、db の上に組み立てる。テナントの上限を変えるテストは、ほかのテストと共有しない db を渡す。
func newWorkerStackOn(t *testing.T, db *pgxpool.Pool, newClient provisioning.TargetClientFactory) *workerStack {
	t.Helper()
	ctx := context.Background()
	values := map[string]string{"DATABASE_URL": db.Config().ConnString(), "KEY_PROVIDER": "local", "DATA_KEY_PROVIDER": "static", "DATA_MASTER_KEYSET_FILE": cleartexttest.KeysetFile(t)}
	loader := bootstrap.NewConfigLoader(func(key string) string { return values[key] })
	config := bootstrap.LoadSharedConfig(loader)
	if err := loader.Err(); err != nil {
		t.Fatal(err)
	}
	deps, err := bootstrap.Assemble(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(deps.Close)
	deps.Authentication.SessionManager = deps.Authentication.NewSessionManager()
	deps.Authentication.AuthnResolver = deps.Authentication.SessionManager
	deps.Authentication.PasswordHasher = testingpasswords.NewHasher()
	tenant, err := deps.Tenancy.TenantRepo.FindByID(ctx, tenancydomain.DefaultTenantID)
	if err != nil || tenant == nil {
		t.Fatalf("tenant=%v error=%v", tenant, err)
	}
	s := &workerStack{
		deps: deps, db: db, issuer: config.Issuer, tenantID: tenant.ID,
		tenantCtx: tenantports.WithTenant(ctx, tenant, "", ""),
		logger:    logging.New(os.Stderr, logging.ParseLevel("error"), "worker-stack-test", "test"),
		e:         echo.New(),
	}
	emit := deps.NewEmitFunc(s.logger)
	jobsModule := deps.Jobs
	jobsModule.Enqueuer = jobs.NewEnqueuer(deps.Jobs.Repo, deps.Tenancy.QuotaRepo, emit)
	jobsModule.Canceler = jobs.NewCanceler(deps.Jobs.Repo, deps.Tenancy.QuotaRepo, emit)
	httpadapter.Register(s.e, httpadapter.Deps{
		Issuer: config.Issuer, Contract: spec.CurrentRuntimeContract(), Emit: emit, Jobs: jobsModule,
		TenantRepo: deps.Tenancy.TenantRepo, Tenancy: deps.Tenancy, IdManagement: deps.IdManagement,
		Authentication: deps.Authentication, OAuth2: deps.OAuth2,
		SigningKeys: deps.SigningKeys, DataKeys: deps.DataKeys, Application: deps.Application,
		Provisioning: deps.Provisioning, SharedSignals: deps.SharedSignals, Notification: deps.Notification,
		ProvisioningTargetClientFactory: newClient,
	})
	adminID, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := testing_put.User(s.tenantCtx, deps.IdManagement.UserRepo, &userdomain.User{
		ID: adminID, TenantID: tenant.ID, PreferredUsername: "worker-admin-" + adminID,
		Roles: []string{"admin"}, Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	s.admin = s.session(t, adminID)
	return s
}

// session は、公開 API で作った User のサインイン済みのセッションを返す。
func (s *workerStack) session(t *testing.T, userID string) string {
	t.Helper()
	session, err := s.deps.Authentication.SessionManager.Create(s.tenantCtx, userID, []string{"pwd"}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	return session.SessionID
}

// adminRequest は、初期管理者のセッションで既定のテナントの管理 API を呼び、want の状態と JSON の本文を確かめる。
func (s *workerStack) adminRequest(t *testing.T, method, path string, body any, want int) map[string]any {
	t.Helper()
	var raw bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&raw).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, s.issuer+"/realms/default/api/admin/v1"+path, &raw)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", s.issuer)
	req.Header.Set("X-Csrf-Token", "worker-csrf")
	req.AddCookie(&http.Cookie{Name: "idmagic_csrf", Value: "worker-csrf"})
	req.AddCookie(&http.Cookie{Name: authentication.SessionCookie, Value: s.admin})
	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)
	if rec.Code != want {
		t.Fatalf("%s %s: status=%d body=%s, want %d", method, path, rec.Code, rec.Body.String(), want)
	}
	result := map[string]any{}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
	}
	return result
}

// testClock は、テストが進められる worker の時計である。
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func newTestClock() *testClock { return &testClock{now: time.Now().UTC()} }

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// startWorker は、本番と同じ startWorker を短い間隔と clock で起動し、全レーンの Runner でジョブを実行する。
// テストの終わりに止め、止まるまで待つ。
func (s *workerStack) startWorker(t *testing.T, newClient provisioning.TargetClientFactory, clock *testClock) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	const interval = 20 * time.Millisecond
	handlers := startWorker(ctx, s.deps, s.logger, newClient, workerSchedule{
		Now: clock.Now, ProvisioningDispatch: interval, LogoutDispatch: interval,
		ProvisioningReconcile: interval, EphemeralSweep: interval, SharedSignalsDelivery: interval,
	})
	lanes := []jobsdomain.ExecutionLane{jobsdomain.LaneLatencySensitive, jobsdomain.LaneDefault, jobsdomain.LaneBulk}
	done := make(chan error, len(lanes))
	for _, lane := range lanes {
		runner := jobs.NewRunner(jobs.RunnerConfig{
			WorkerID: "worker-stack-" + string(lane), Lane: lane, PollInterval: 10 * time.Millisecond, Concurrency: 1,
		}, jobs.RunnerDeps{Repo: s.deps.Jobs.Repo, Handlers: handlers, Emit: s.deps.NewEmitFunc(s.logger), QuotaRepo: s.deps.Tenancy.QuotaRepo})
		go func() { done <- runner.Run(ctx) }()
	}
	t.Cleanup(func() {
		cancel()
		for range lanes {
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Error("worker did not stop")
				return
			}
		}
	})
}

// eventually は、cond が真になるまで待つ。期限を過ぎたら describe の結果で失敗する。
func eventually(t *testing.T, timeout time.Duration, cond func() bool, describe func() string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal(describe())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// defaultWorkerConfig は、環境変数を与えないときの worker の設定である。
func defaultWorkerConfig(t *testing.T) bootstrap.WorkerConfig {
	t.Helper()
	loader := bootstrap.NewConfigLoader(func(string) string { return "" })
	cfg := bootstrap.LoadWorkerConfig(loader)
	if err := loader.Err(); err != nil {
		t.Fatal(err)
	}
	return cfg
}
