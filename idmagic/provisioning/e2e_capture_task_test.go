// End-to-end verification that a real IdManagement mutation
// reaches a real downstream over HTTP through the actual capture → execute
// wiring (idmanagement.AdminUsers CreateUser/UpdateUser/SetUserDisabled/DeleteUser →
// provisioning.UserMutationNotifier → CaptureLifecycleEvent →
// ExecuteTask → scim.Client → fake SCIM downstream). This intentionally
// bypasses the Jobs queue/dispatcher (already covered end-to-end by
// idmagic/jobs/usecases's own runner tests and by
// provisioning/usecases/job_handler_test.go's single-attempt behavior) so the
// test isolates the two seams that had no coverage at all before T008: the
// IdManagement→Provisioning notifier wiring, and ExecuteTask driving a
// real scim.Client/UserAttributeSource pair against real HTTP.
package provisioning_test

// 主要ユースケース追跡: REQ-PLATFORM-003、REQ-PROVISIONING-003。

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/ambi/idmagic/idmagic/provisioning/internal/testing_connections"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/provisioning"

	apps "github.com/ambi/idmagic/idmagic/application/testing_applications"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/authentication"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	scim "github.com/ambi/idmagic/idmagic/provisioning/internal/client_scim"
	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningports "github.com/ambi/idmagic/idmagic/provisioning/internal/ports"
	identitysource "github.com/ambi/idmagic/idmagic/provisioning/internal/source_idmanagement"
	provisioningusecases "github.com/ambi/idmagic/idmagic/provisioning/internal/usecases"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

// fakeSCIMDownstream records every request it receives and issues sequential
// remote IDs, standing in for a real SCIM 2.0 service provider.
type fakeSCIMDownstream struct {
	mu       sync.Mutex
	requests []recordedRequest
	nextID   int
}

type recordedRequest struct {
	method string
	path   string
	auth   string
	body   map[string]any
}

func (f *fakeSCIMDownstream) handler(t *testing.T) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)

		f.mu.Lock()
		f.requests = append(f.requests, recordedRequest{method: r.Method, path: r.URL.Path, auth: r.Header.Get("Authorization"), body: body})
		f.mu.Unlock()

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/Users":
			f.mu.Lock()
			f.nextID++
			id := fmt.Sprintf("remote-user-%d", f.nextID)
			f.mu.Unlock()
			w.WriteHeader(http.StatusCreated)
			if err := json.NewEncoder(w).Encode(map[string]string{"id": id}); err != nil {
				t.Error(err)
			}
		case r.Method == http.MethodPost && r.URL.Path == "/Groups":
			f.mu.Lock()
			f.nextID++
			id := fmt.Sprintf("remote-group-%d", f.nextID)
			f.mu.Unlock()
			w.WriteHeader(http.StatusCreated)
			if err := json.NewEncoder(w).Encode(map[string]string{"id": id}); err != nil {
				t.Error(err)
			}
		case (r.Method == http.MethodPut || r.Method == http.MethodPatch):
			w.WriteHeader(http.StatusOK)
			if err := json.NewEncoder(w).Encode(map[string]string{}); err != nil {
				t.Error(err)
			}
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
}

func (f *fakeSCIMDownstream) last() recordedRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) == 0 {
		// 下流へ一度も届かなかった場合は panic ではなく空の記録を返し、
		// 呼び出し側の「何が届くべきか」の表明で失敗させる。
		return recordedRequest{}
	}
	return f.requests[len(f.requests)-1]
}

func (f *fakeSCIMDownstream) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

func (f *fakeSCIMDownstream) snapshot() []recordedRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]recordedRequest(nil), f.requests...)
}

// find returns the first recorded request matching method and path, or nil.
func (f *fakeSCIMDownstream) find(method, path string) *recordedRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.requests {
		if f.requests[i].method == method && f.requests[i].path == path {
			return &f.requests[i]
		}
	}
	return nil
}

// e2eHarness wires real memory persistence + real usecases across
// IdManagement and Provisioning, exactly as bootstrap/memory.go does in
// production (minus the HTTP layer and Jobs queue).
type e2eHarness struct {
	t               *testing.T
	userRepo        userports.UserRepository
	connRepo        provisioningports.ProvisioningConnectionRepository
	taskRepo        provisioningports.ProvisioningTaskRepository
	linkRepo        provisioningports.RemoteResourceLinkRepository
	groupRepo       groupports.GroupRepository
	groupNotifier   provisioningusecases.GroupMutationNotifier
	idm             idmanagement.Module
	lifecycle       idmanagement.LifecycleDeps
	executeTaskDeps provisioningusecases.ExecuteTaskDeps
	downstream      *fakeSCIMDownstream
	server          *httptest.Server
	tenantID        string
	connectionID    string
}

const e2eSecret = "test-bearer-token"

func newE2EHarness(t *testing.T) *e2eHarness {
	t.Helper()
	downstream := &fakeSCIMDownstream{}
	server := httptest.NewServer(downstream.handler(t))
	t.Cleanup(server.Close)

	db := rows.Isolated(t)
	userRepo := idmanagement.NewPostgresModule(db).WithPasswordHistory(authentication.PasswordHistoryWriterInTx).UserRepo
	groupRepo := idmanagement.NewPostgresModule(db).GroupRepo

	stores := provisioning.NewPostgresModule(db)
	taskRepo, linkRepo, connRepo := stores.TaskRepo, stores.RemoteLinkRepo, stores.ConnectionRepo

	captureDeps := provisioningusecases.CaptureDeps{ConnectionRepo: connRepo, TaskRepo: taskRepo}
	notifier := provisioningusecases.UserMutationNotifier{CaptureDeps: captureDeps}
	groupNotifier := provisioningusecases.GroupMutationNotifier{CaptureDeps: captureDeps}

	idm := idmanagement.Module{UserRepo: userRepo, ProvisioningNotifier: notifier}
	lifecycle := idmanagement.LifecycleDeps{
		ValidateInitialPassword: authentication.ValidateInitialPassword, UserCredentials: authentication.Module{}.UserCredentials(), PasswordHasher: testing_passwords.NewHasher(),
	}

	executeTaskDeps := provisioningusecases.ExecuteTaskDeps{
		ConnectionRepo: connRepo,
		TaskRepo:       taskRepo,
		LinkRepo:       linkRepo,
		AttributeSource: identitysource.CombinedAttributeSource{
			User:  &identitysource.UserAttributeSource{UserRepo: userRepo},
			Group: &identitysource.GroupAttributeSource{GroupRepo: groupRepo, UserRepo: userRepo},
		},
		NewTargetClient: func(_ *provisioningdomain.ProvisioningConnection, secret string) (provisioningports.ProvisioningTargetClient, error) {
			return scim.NewBearerTokenClient(server.Client(), server.URL, secret), nil
		},
	}

	apps.Seed(t, db, tenancydomain.DefaultTenantID, rows.ID(rows.ID("app-e2e")))
	h := &e2eHarness{
		t: t, userRepo: userRepo, connRepo: connRepo, taskRepo: taskRepo, linkRepo: linkRepo,
		groupRepo: groupRepo, groupNotifier: groupNotifier,
		idm: idm, lifecycle: lifecycle, executeTaskDeps: executeTaskDeps, downstream: downstream, server: server,
		tenantID: tenancydomain.DefaultTenantID, connectionID: rows.ID("app-e2e"),
	}
	h.registerActiveConnection()
	return h
}

// adminUsers は管理 API と同じ規則で User を変え、変更をプロビジョニングへ通知する操作を返す。
func (h *e2eHarness) adminUsers() idmanagement.AdminUsers {
	return h.idm.AdminUsers(h.lifecycle, nil, ignoreRevocation{})
}

func (h *e2eHarness) registerActiveConnection() {
	h.t.Helper()
	now := clock.Now()
	conn := &provisioningdomain.ProvisioningConnection{
		ApplicationID: h.connectionID, TenantID: h.tenantID, Status: provisioningdomain.ConnectionActive,
		BaseURL:    h.server.URL,
		Credential: provisioningdomain.ProvisioningConnectionCredentialMetadata{CredentialID: rows.ID("cred-e2e"), AuthMethod: provisioningdomain.AuthBearerToken, CreatedAt: now},
		FeatureFlags: provisioningdomain.ProvisioningFeatureFlags{
			CreateUsers: true, UpdateUsers: true, DeactivateUsers: true, DeleteUsers: true,
		},
		Scope:    provisioningdomain.ScopeAllUsers,
		Matching: provisioningdomain.MatchingRule{ConflictMatchAttribute: "userName"},
		DeprovisionPolicy: provisioningdomain.DeprovisionPolicy{
			OnUnassign: provisioningdomain.DeprovisionDeactivate, OnDelete: provisioningdomain.DeprovisionDeactivate,
		},
		RateLimitPerMinute: 60, MaxAttempts: 8, QuarantineAfterConsecutiveFailure: 10,
		Health: provisioningdomain.HealthOK, CreatedAt: now, UpdatedAt: now,
	}
	if err := h.connRepo.Register(testing_tenant.Default(context.Background()), conn, e2eSecret); err != nil {
		h.t.Fatalf("Register() error = %v", err)
	}
}

// pendingTaskFor finds the single pending task CaptureLifecycleEvent
// created for userID and executes it, returning the resulting task.
func (h *e2eHarness) executePendingTask(userID string) *provisioningdomain.ProvisioningTask {
	h.t.Helper()
	ctx := testing_tenant.Default(context.Background())
	tasks, err := h.taskRepo.ListByConnection(ctx, h.tenantID, h.connectionID, nil, 10)
	if err != nil {
		h.t.Fatalf("ListByConnection() error = %v", err)
	}
	var target *provisioningdomain.ProvisioningTask
	for _, d := range tasks {
		if d.SourceID == userID && d.Status == provisioningdomain.TaskPending {
			target = d
		}
	}
	if target == nil {
		h.t.Fatalf("no pending task found for user %s", userID)
	}
	if _, err := provisioningusecases.ExecuteTask(ctx, h.executeTaskDeps, h.tenantID, target.ID, clock.Now()); err != nil {
		h.t.Fatalf("ExecuteTask() error = %v", err)
	}
	got, err := h.taskRepo.Find(ctx, h.tenantID, target.ID)
	if err != nil {
		h.t.Fatalf("Find() error = %v", err)
	}
	return got
}

//spec:covers EX-PLATFORM-003-01: 管理者による User の作成、更新、無効化、削除は、イベント同期でプロビジョニングタスクになり、実行されて succeeded になり、下流へ届く。
func TestE2E_CreateUpdateDisableDelete_ReachesRealDownstream(t *testing.T) {
	h := newE2EHarness(t)
	ctx := testing_tenant.Default(context.Background())

	// 1. Create: IdManagement.CreateUser -> real ProvisioningNotifier -> real
	// CaptureLifecycleEvent -> real ExecuteTask -> real scim.Client POST.
	user, err := h.adminUsers().CreateUser(ctx, idmanagement.CreateUserInput{
		PreferredUsername: "alice-e2e", Password: "correct-horse-battery-staple-9", Now: clock.Now(),
	})
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	created := h.executePendingTask(user.ID)
	if created.Status != provisioningdomain.TaskSucceeded {
		t.Fatalf("create task status = %v, want succeeded (last_error=%v)", created.Status, created.LastError)
	}
	if got := h.downstream.last(); got.method != http.MethodPost || got.path != "/Users" {
		t.Errorf("downstream last request = %+v, want POST /Users", got)
	}
	if h.downstream.last().auth != "Bearer "+e2eSecret {
		t.Errorf("downstream Authorization = %q, want Bearer %s", h.downstream.last().auth, e2eSecret)
	}
	link, err := h.linkRepo.Find(ctx, h.connectionID, provisioningdomain.SourceTypeUser, user.ID)
	if err != nil || link == nil || link.RemoteID != "remote-user-1" {
		t.Fatalf("RemoteResourceLink after create = %+v, err=%v, want remote_id=remote-user-1", link, err)
	}

	// 2. Update: UpdateUser -> ProvisioningUserAttributesChanged -> update task -> PUT/PATCH.
	newName := "Alice E2E"
	if _, err := h.adminUsers().UpdateUser(ctx, idmanagement.UpdateUserInput{
		Sub: user.ID, Name: &newName, Now: clock.Now(),
	}); err != nil {
		t.Fatalf("UpdateUser() error = %v", err)
	}
	updated := h.executePendingTask(user.ID)
	if updated.Status != provisioningdomain.TaskSucceeded {
		t.Fatalf("update task status = %v, want succeeded (last_error=%v)", updated.Status, updated.LastError)
	}
	if got := h.downstream.last(); got.method != http.MethodPut && got.method != http.MethodPatch {
		t.Errorf("downstream last request method = %q, want PUT or PATCH", got.method)
	}

	// 3. Disable: SetUserDisabled(true) -> deactivate task.
	if _, err := h.adminUsers().SetUserDisabled(ctx, "actor", user.ID, true, clock.Now()); err != nil {
		t.Fatalf("SetUserDisabled() error = %v", err)
	}
	disabled := h.executePendingTask(user.ID)
	if disabled.Status != provisioningdomain.TaskSucceeded || disabled.Operation != provisioningdomain.OperationDeactivate {
		t.Fatalf("disable task = %+v, want succeeded deactivate", disabled)
	}

	// 4. Delete: DeleteUser -> deprovision per policy (on_delete=deactivate here) -> task.
	if err := h.adminUsers().DeleteUser(ctx, idmanagement.DeleteUserInput{
		ActorUserID: "actor", Sub: user.ID, Now: clock.Now(),
	}); err != nil {
		t.Fatalf("DeleteUser() error = %v", err)
	}
	deleted := h.executePendingTask(user.ID)
	if deleted.Status != provisioningdomain.TaskSucceeded || deleted.Operation != provisioningdomain.OperationDeactivate {
		t.Fatalf("delete task = %+v, want succeeded deactivate (on_delete policy)", deleted)
	}

	if got := h.downstream.count(); got != 4 {
		t.Errorf("total downstream requests = %d, want 4 (create, update, disable, delete)", got)
	}
}

// TestE2E_DeleteWithDeleteOnPolicy_SendsRealDELETE verifies that
// DeprovisionPolicy.OnDelete=delete drives a real DELETE against the
// downstream (distinct from the default deactivate-on-delete scenario above).
func TestE2E_DeleteWithDeleteOnPolicy_SendsRealDELETE(t *testing.T) {
	h := newE2EHarness(t)
	ctx := testing_tenant.Default(context.Background())
	conn, err := h.connRepo.Find(ctx, h.tenantID, h.connectionID)
	if err != nil || conn == nil {
		t.Fatalf("Find() connection error = %v", err)
	}
	conn.DeprovisionPolicy.OnDelete = provisioningdomain.DeprovisionDelete
	if err := testing_connections.Put(ctx, h.connRepo, conn); err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	user, err := h.adminUsers().CreateUser(ctx, idmanagement.CreateUserInput{
		PreferredUsername: "bob-e2e", Password: "correct-horse-battery-staple-9", Now: clock.Now(),
	})
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	h.executePendingTask(user.ID)

	if err := h.adminUsers().DeleteUser(ctx, idmanagement.DeleteUserInput{
		ActorUserID: "actor", Sub: user.ID, Now: clock.Now(),
	}); err != nil {
		t.Fatalf("DeleteUser() error = %v", err)
	}
	deleted := h.executePendingTask(user.ID)
	if deleted.Status != provisioningdomain.TaskSucceeded || deleted.Operation != provisioningdomain.OperationDelete {
		t.Fatalf("delete task = %+v, want succeeded delete", deleted)
	}
	if got := h.downstream.last(); got.method != http.MethodDelete {
		t.Errorf("downstream last request method = %q, want DELETE", got.method)
	}
}

// TestE2E_TransientFailureThenSuccess_ConvergesAcrossRetries drives
// ExecuteTask repeatedly against a downstream that fails twice (503) then
// succeeds, mirroring how the Jobs runner retries a non-terminal failure
// (idmagic/jobs/usecases.Runner, tested generically elsewhere) but proving the
// provisioning-specific path actually converges end-to-end.
func TestE2E_TransientFailureThenSuccess_ConvergesAcrossRetries(t *testing.T) {
	var mu sync.Mutex
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		attempts++
		n := attempts
		mu.Unlock()
		if n < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusCreated)
		if err := json.NewEncoder(w).Encode(map[string]string{"id": "remote-after-retries"}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)

	db := rows.Isolated(t)
	userRepo := idmanagement.NewPostgresModule(db).WithPasswordHistory(authentication.PasswordHistoryWriterInTx).UserRepo
	groupRepo := idmanagement.NewPostgresModule(db).GroupRepo

	stores := provisioning.NewPostgresModule(db)
	taskRepo, linkRepo, connRepo := stores.TaskRepo, stores.RemoteLinkRepo, stores.ConnectionRepo
	ctx := testing_tenant.Default(context.Background())
	now := clock.Now()
	apps.Seed(t, db, tenancydomain.DefaultTenantID, rows.ID("app-retry"))
	conn := &provisioningdomain.ProvisioningConnection{
		ApplicationID: rows.ID("app-retry"), TenantID: tenancydomain.DefaultTenantID, Status: provisioningdomain.ConnectionActive, BaseURL: server.URL,
		Credential:         provisioningdomain.ProvisioningConnectionCredentialMetadata{CredentialID: rows.ID("cred-retry"), AuthMethod: provisioningdomain.AuthBearerToken, CreatedAt: now},
		FeatureFlags:       provisioningdomain.ProvisioningFeatureFlags{CreateUsers: true},
		Scope:              provisioningdomain.ScopeAllUsers,
		Matching:           provisioningdomain.MatchingRule{ConflictMatchAttribute: "userName"},
		DeprovisionPolicy:  provisioningdomain.DeprovisionPolicy{OnUnassign: provisioningdomain.DeprovisionDeactivate, OnDelete: provisioningdomain.DeprovisionDeactivate},
		RateLimitPerMinute: 60, MaxAttempts: 8, QuarantineAfterConsecutiveFailure: 10, Health: provisioningdomain.HealthOK,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := connRepo.Register(ctx, conn, "secret"); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if err := testing_put.User(ctx, userRepo, &userdomain.User{
		ID: rows.ID("user-retry"), TenantID: tenancydomain.DefaultTenantID, PreferredUsername: "carol-e2e",
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("Save() user error = %v", err)
	}
	deps := provisioningusecases.CaptureDeps{ConnectionRepo: connRepo, TaskRepo: taskRepo}
	if err := provisioningusecases.CaptureLifecycleEvent(ctx, deps, tenancydomain.DefaultTenantID, provisioningdomain.SourceTypeUser, rows.ID("user-retry"), provisioningports.TriggerUserCreated, "", now); err != nil {
		t.Fatalf("CaptureLifecycleEvent() error = %v", err)
	}
	tasks, err := taskRepo.ListByConnection(ctx, tenancydomain.DefaultTenantID, rows.ID("app-retry"), nil, 10)
	if err != nil || len(tasks) != 1 {
		t.Fatalf("ListByConnection() = %v, err=%v, want 1 task", tasks, err)
	}
	executeTaskDeps := provisioningusecases.ExecuteTaskDeps{
		ConnectionRepo: connRepo, TaskRepo: taskRepo, LinkRepo: linkRepo,
		AttributeSource: identitysource.CombinedAttributeSource{
			User:  &identitysource.UserAttributeSource{UserRepo: userRepo},
			Group: &identitysource.GroupAttributeSource{GroupRepo: groupRepo, UserRepo: userRepo},
		},
		NewTargetClient: func(_ *provisioningdomain.ProvisioningConnection, secret string) (provisioningports.ProvisioningTargetClient, error) {
			return scim.NewBearerTokenClient(server.Client(), server.URL, secret), nil
		},
	}

	// Attempt 1 and 2 fail (503, non-terminal from the caller's perspective —
	// the Jobs runner would retry); attempt 3 succeeds.
	for i := range 2 {
		if _, err := provisioningusecases.ExecuteTask(ctx, executeTaskDeps, tenancydomain.DefaultTenantID, tasks[0].ID, clock.Now()); err == nil {
			t.Fatalf("ExecuteTask() attempt %d: want error (downstream returns 503), got nil", i+1)
		}
	}
	if _, err := provisioningusecases.ExecuteTask(ctx, executeTaskDeps, tenancydomain.DefaultTenantID, tasks[0].ID, clock.Now()); err != nil {
		t.Fatalf("ExecuteTask() attempt 3: want success after transient failures, got %v", err)
	}
	got, err := taskRepo.Find(ctx, tenancydomain.DefaultTenantID, tasks[0].ID)
	if err != nil || got.Status != provisioningdomain.TaskSucceeded {
		t.Fatalf("final task status = %+v, err=%v, want succeeded", got, err)
	}
	if attempts != 3 {
		t.Errorf("downstream attempts = %d, want 3", attempts)
	}
}

// `push_groups` を有効にした接続で、Group の変更が下流への書き込みまで
// 届くこと。正本文書は Push Groups を能力として宣言しているのに、イベント同期からプロビジョニングタスク
// までの経路がどこにも配線されておらず、設定は保存され画面は有効と表示しながら
// プロビジョニングタスクは 1 件も生まれていなかった。失敗として現れないぶん、気付く手掛かりが無い。
// Group リソースとして送る。`displayName` の既定の取得元は Group の名前である。
//
//spec:covers RFC7643-OUT-GROUP-RESOURCES, RFC7643-OUT-GROUP-DISPLAY-NAME: 接続の `push_groups` が有効なとき、Group を SCIM の Group リソースとして下流へ送り、`displayName` のデフォルトの取得元は名前である。
func TestE2E_GroupChange_ReachesRealDownstream(t *testing.T) {
	h := newE2EHarness(t)
	h.enablePushGroups()
	ctx := testing_tenant.Default(context.Background())
	now := clock.Now()

	group := h.seedGroup()

	// 変更をイベント同期へ渡す。IdManagement の Group 側から呼ばれる通知先である。
	if err := h.groupNotifier.NotifyGroupMutation(
		ctx, h.tenantID, group.ID, groupports.ProvisioningGroupCreated, now,
	); err != nil {
		t.Fatalf("NotifyGroupMutation() error = %v", err)
	}

	task := h.executePendingGroupTask(group.ID)
	if task.Status != provisioningdomain.TaskSucceeded {
		t.Fatalf("task status = %q, want succeeded (last_error=%v)", task.Status, task.LastError)
	}

	created := h.downstream.find(http.MethodPost, "/Groups")
	if created == nil {
		t.Fatalf("下流へ POST /Groups が届いていない: %+v", h.downstream.snapshot())
	}
	if created.body["displayName"] != "engineering" {
		t.Fatalf("POST /Groups body = %+v, want displayName=engineering", created.body)
	}
	// 相関が残っていること。次の変更が作成ではなく更新になる根拠である。
	link, err := h.linkRepo.Find(ctx, h.connectionID, provisioningdomain.SourceTypeGroup, group.ID)
	if err != nil || link == nil || link.RemoteID == "" {
		t.Fatalf("RemoteResourceLink = (%+v, %v), want a link carrying the downstream id", link, err)
	}
}

// push_groups が無効なら Group のプロビジョニングタスクは 1 件も生まれない。能力を実装したことで
// 逆に、無効にしている接続へ書き込みが始まっていないことを固定する。
func TestE2E_GroupChange_ProducesNothingWhenPushGroupsIsOff(t *testing.T) {
	h := newE2EHarness(t) // push_groups は既定で false
	ctx := testing_tenant.Default(context.Background())
	group := h.seedGroup()

	if err := h.groupNotifier.NotifyGroupMutation(
		ctx, h.tenantID, group.ID, groupports.ProvisioningGroupCreated, clock.Now(),
	); err != nil {
		t.Fatalf("NotifyGroupMutation() error = %v", err)
	}

	tasks, err := h.taskRepo.ListByConnection(ctx, h.tenantID, h.connectionID, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range tasks {
		if d.SourceType == provisioningdomain.SourceTypeGroup {
			t.Fatalf("push_groups が無効なのに Group のプロビジョニングタスクが生まれている: %+v", d)
		}
	}
	// 下流へも何も届いていない。プロビジョニングタスクが無いことと、書き込みが無いことは別の主張である。
	if got := h.downstream.snapshot(); len(got) != 0 {
		t.Fatalf("下流への要求 = %+v, want none", got)
	}
}

// enablePushGroups は登録済みの接続で push_groups を有効にする。
// 対象の選び方は既定の assigned_groups とし、表示名は Group の name から採る。
func (h *e2eHarness) enablePushGroups() {
	h.t.Helper()
	ctx := testing_tenant.Default(context.Background())
	conn, err := h.connRepo.Find(ctx, h.tenantID, h.connectionID)
	if err != nil || conn == nil {
		h.t.Fatalf("Find() = (%+v, %v)", conn, err)
	}
	conn.FeatureFlags.PushGroups = true
	conn.GroupPush = &provisioningdomain.GroupPushConfig{
		Selection: provisioningdomain.GroupSelectionAssignedGroups, DisplayNameSource: "name",
	}
	conn.AttributeMappings = append(conn.AttributeMappings,
		provisioningdomain.AttributeMappingRule{
			TargetPath: "displayName", SourceKind: provisioningdomain.SourceKindAttribute,
			SourceKey: "display_name", ApplyOn: provisioningdomain.ApplyCreateAndUpdate,
		})
	if err := testing_connections.Put(ctx, h.connRepo, conn); err != nil {
		h.t.Fatalf("Update() error = %v", err)
	}
}

// seedGroup は 1 つの Group を置く。id と表示名は固定で、対象の選択を見る
// 検査が明示指定に書く id (group-eng) と揃えてある。
func (h *e2eHarness) seedGroup() *groupdomain.Group {
	h.t.Helper()
	id, name := rows.ID("group-eng"), "engineering"
	now := clock.Now()
	group := &groupdomain.Group{
		ID: id, TenantID: h.tenantID, Name: name,
		MembershipType: groupdomain.GroupMembershipManual,
		CreatedAt:      now, UpdatedAt: now,
	}
	if err := testing_put.Group(testing_tenant.Default(context.Background()), h.groupRepo, group); err != nil {
		h.t.Fatalf("Save() error = %v", err)
	}
	return group
}

// executePendingTaskFor は sourceType/sourceID に対する pending のプロビジョニングタスクを 1 件実行する。
// executePendingGroupTask は sourceID に対する pending の Group プロビジョニングタスクを 1 件実行する。
func (h *e2eHarness) executePendingGroupTask(sourceID string) *provisioningdomain.ProvisioningTask {
	h.t.Helper()
	const sourceType = provisioningdomain.SourceTypeGroup
	ctx := testing_tenant.Default(context.Background())
	tasks, err := h.taskRepo.ListByConnection(ctx, h.tenantID, h.connectionID, nil, 20)
	if err != nil {
		h.t.Fatalf("ListByConnection() error = %v", err)
	}
	var target *provisioningdomain.ProvisioningTask
	for _, d := range tasks {
		if d.SourceType == sourceType && d.SourceID == sourceID && d.Status == provisioningdomain.TaskPending {
			target = d
		}
	}
	if target == nil {
		h.t.Fatalf("no pending %s task for %s (tasks=%d)", sourceType, sourceID, len(tasks))
	}
	if _, err := provisioningusecases.ExecuteTask(ctx, h.executeTaskDeps, h.tenantID, target.ID, clock.Now()); err != nil {
		h.t.Fatalf("ExecuteTask() error = %v", err)
	}
	got, err := h.taskRepo.Find(ctx, h.tenantID, target.ID)
	if err != nil {
		h.t.Fatalf("Find() error = %v", err)
	}
	return got
}

// 対応関係を持たないメンバーの識別子をこちら側で作ることはしない。
//
// メンバーシップの変更が下流への members PATCH まで届くこと。相関の無い User を
// 送ると、下流はこの接続が持たないリソースを作りかねない。
//
//spec:covers RFC7643-OUT-GROUP-MEMBERS-PROVISIONED: `members` に送るのは、既に下流へ provision 済みのメンバーだけである。
func TestE2E_GroupMembership_PatchesOnlyProvisionedMembers(t *testing.T) {
	h := newE2EHarness(t)
	h.enablePushGroups()
	h.executeTaskDeps.GroupMemberSource = &identitysource.GroupMemberSource{GroupRepo: h.groupRepo}
	ctx := testing_tenant.Default(context.Background())
	now := clock.Now()

	group := h.seedGroup()
	// 1 人は下流へ provision 済み、もう 1 人はまだである。
	provisioned, err := h.adminUsers().CreateUser(ctx, idmanagement.CreateUserInput{
		PreferredUsername: "alice-member", Password: "correct-horse-battery-staple-9", Now: now,
	})
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	h.executePendingTask(provisioned.ID)
	if err := testing_put.User(ctx, h.userRepo, &userdomain.User{
		ID: rows.ID("user-never-provisioned"), TenantID: h.tenantID, PreferredUsername: "never-provisioned", CreatedAt: now, UpdatedAt: now,
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive},
	}); err != nil {
		t.Fatalf("Save() user error = %v", err)
	}
	h.addMember(group.ID, provisioned.ID)
	h.addMember(group.ID, rows.ID("user-never-provisioned"))

	if err := h.groupNotifier.NotifyGroupMutation(
		ctx, h.tenantID, group.ID, groupports.ProvisioningGroupMembershipChanged, now,
	); err != nil {
		t.Fatalf("NotifyGroupMutation() error = %v", err)
	}
	task := h.executePendingGroupTask(group.ID)
	if task.Status != provisioningdomain.TaskSucceeded {
		t.Fatalf("task status = %q, want succeeded (last_error=%v)", task.Status, task.LastError)
	}

	patch := h.downstream.findGroupMemberPatch()
	if patch == nil {
		t.Fatalf("members の PATCH が届いていない: %+v", h.downstream.snapshot())
	}
	op, members := membersOfPatch(t, patch)
	// 増分の `add` であること。`remove` を送れば、下流のメンバーを消してしまう。
	if op != "add" {
		t.Fatalf("PATCH op = %q, want add", op)
	}
	if len(members) != 1 {
		t.Fatalf("PATCH members = %v, want exactly the provisioned member", members)
	}
	// 相関を持たないメンバーの id をこちらで作って送っていないこと。
	if members[0] == rows.ID("user-never-provisioned") {
		t.Fatalf("下流の相関が無いメンバーを送っている: %v", members)
	}
}

// findGroupMemberPatch は Group への最初の members PATCH を返す。
func (f *fakeSCIMDownstream) findGroupMemberPatch() *recordedRequest {
	patches := f.groupMemberPatches()
	if len(patches) == 0 {
		return nil
	}
	return &patches[0]
}

// membersOfPatch returns the members Operation's op and the member ids it names.
func membersOfPatch(t *testing.T, request *recordedRequest) (string, []string) {
	t.Helper()
	ops, _ := request.body["Operations"].([]any)
	for _, op := range ops {
		m, ok := op.(map[string]any)
		if !ok || m["path"] != "members" {
			continue
		}
		opName, _ := m["op"].(string)
		values, _ := m["value"].([]any)
		out := make([]string, 0, len(values))
		for _, v := range values {
			if entry, ok := v.(map[string]any); ok {
				if id, ok := entry["value"].(string); ok {
					out = append(out, id)
				}
			}
		}
		return opName, out
	}
	t.Fatalf("members の Operation が見つからない: %+v", request.body)
	return "", nil
}

func (h *e2eHarness) addMember(groupID, userID string) {
	h.t.Helper()
	if _, err := h.groupRepo.AddMember(testing_tenant.Default(context.Background()), &groupdomain.GroupMember{
		GroupID: groupID, UserID: userID,
		Source: groupdomain.MembershipSourceManual, CreatedAt: clock.Now(),
	}); err != nil {
		h.t.Fatalf("AddMember() error = %v", err)
	}
}

// 2 つの番人を分けて固定する。`push_groups` の機能フラグと、GroupPushConfig に
// よる対象の選択は別々にプロビジョニングタスクを止めるので、片方だけを外した誤実装がもう片方に
// 隠れないよう、条件を 1 つずつ変えた検査を置く。
func TestE2E_GroupChange_EachGuardStopsTaskOnItsOwn(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())

	t.Run("対象の設定はあるが push_groups が無効ならプロビジョニングタスクを作らない", func(t *testing.T) {
		h := newE2EHarness(t)
		h.enablePushGroups()
		h.setPushGroups(false) // 対象の設定は残したまま、機能フラグだけを落とす。
		group := h.seedGroup()

		h.notifyGroupCreated(group.ID)
		h.assertNoGroupTask()
	})

	t.Run("push_groups は有効だが対象に含まれないならプロビジョニングタスクを作らない", func(t *testing.T) {
		h := newE2EHarness(t)
		h.enablePushGroups()
		// 明示指定で、別の Group だけを対象にする。機能フラグは有効のままである。
		h.setGroupPush(&provisioningdomain.GroupPushConfig{
			Selection: provisioningdomain.GroupSelectionExplicit, ExplicitGroupIDs: []string{rows.ID("group-other")},
		})
		group := h.seedGroup()

		h.notifyGroupCreated(group.ID)
		h.assertNoGroupTask()
	})

	t.Run("push_groups は有効だが対象の設定が無いならプロビジョニングタスクを作らない", func(t *testing.T) {
		// fail-closed: 能力を有効にしただけで対象を決めていない接続へ、
		// 全 Group を送り始めない。GroupPushConfig が無いことは
		// 「まだ設定されていない」であって「すべて」ではない。
		h := newE2EHarness(t)
		h.setPushGroups(true)
		h.setGroupPush(nil)
		group := h.seedGroup()

		h.notifyGroupCreated(group.ID)
		h.assertNoGroupTask()
	})

	t.Run("明示指定に含まれていればプロビジョニングタスクを作る", func(t *testing.T) {
		// 上の 2 件が「何もプロビジョニングタスクを作らない実装」でも通ってしまわないための対である。
		h := newE2EHarness(t)
		h.enablePushGroups()
		h.setGroupPush(&provisioningdomain.GroupPushConfig{
			Selection: provisioningdomain.GroupSelectionExplicit, ExplicitGroupIDs: []string{rows.ID("group-eng")},
		})
		group := h.seedGroup()

		h.notifyGroupCreated(group.ID)
		task := h.executePendingGroupTask(group.ID)
		if task.Status != provisioningdomain.TaskSucceeded {
			t.Fatalf("task status = %q, want succeeded", task.Status)
		}
		if h.downstream.find(http.MethodPost, "/Groups") == nil {
			t.Fatalf("下流へ POST /Groups が届いていない: %+v", h.downstream.snapshot())
		}
	})
	_ = ctx
}

func (h *e2eHarness) notifyGroupCreated(groupID string) {
	h.t.Helper()
	if err := h.groupNotifier.NotifyGroupMutation(
		testing_tenant.Default(context.Background()), h.tenantID, groupID, groupports.ProvisioningGroupCreated, clock.Now(),
	); err != nil {
		h.t.Fatalf("NotifyGroupMutation() error = %v", err)
	}
}

func (h *e2eHarness) assertNoGroupTask() {
	h.t.Helper()
	tasks, err := h.taskRepo.ListByConnection(testing_tenant.Default(context.Background()), h.tenantID, h.connectionID, nil, 20)
	if err != nil {
		h.t.Fatal(err)
	}
	for _, d := range tasks {
		if d.SourceType == provisioningdomain.SourceTypeGroup {
			h.t.Fatalf("Group のプロビジョニングタスクが生まれている: %+v", d)
		}
	}
	if got := h.downstream.snapshot(); len(got) != 0 {
		h.t.Fatalf("下流への要求 = %+v, want none", got)
	}
}

func (h *e2eHarness) setPushGroups(enabled bool) {
	h.t.Helper()
	conn := h.connection()
	conn.FeatureFlags.PushGroups = enabled
	h.saveConnection(conn)
}

func (h *e2eHarness) setGroupPush(config *provisioningdomain.GroupPushConfig) {
	h.t.Helper()
	conn := h.connection()
	conn.GroupPush = config
	h.saveConnection(conn)
}

func (h *e2eHarness) connection() *provisioningdomain.ProvisioningConnection {
	h.t.Helper()
	conn, err := h.connRepo.Find(testing_tenant.Default(context.Background()), h.tenantID, h.connectionID)
	if err != nil || conn == nil {
		h.t.Fatalf("Find() = (%+v, %v)", conn, err)
	}
	return conn
}

func (h *e2eHarness) saveConnection(conn *provisioningdomain.ProvisioningConnection) {
	h.t.Helper()
	if err := testing_connections.Put(testing_tenant.Default(context.Background()), h.connRepo, conn); err != nil {
		h.t.Fatalf("Update() error = %v", err)
	}
}

// Group の削除は下流の DELETE まで届く。User と違い deprovision policy を
// 借りないので、無効化に読み替えられていないことを方法で確かめる。
func TestE2E_GroupDeleted_SendsRealDELETE(t *testing.T) {
	h := newE2EHarness(t)
	h.enablePushGroups()
	group := h.seedGroup()

	// まず作成を届けて相関を作る。相関が無ければ削除は何もせず成功で終わる。
	h.notifyGroupCreated(group.ID)
	if got := h.executePendingGroupTask(group.ID); got.Status != provisioningdomain.TaskSucceeded {
		t.Fatalf("create task status = %q", got.Status)
	}
	link, err := h.linkRepo.Find(testing_tenant.Default(context.Background()), h.connectionID, provisioningdomain.SourceTypeGroup, group.ID)
	if err != nil || link == nil {
		t.Fatalf("RemoteResourceLink = (%+v, %v)", link, err)
	}

	if err := h.groupNotifier.NotifyGroupMutation(
		testing_tenant.Default(context.Background()), h.tenantID, group.ID, groupports.ProvisioningGroupDeleted, clock.Now(),
	); err != nil {
		t.Fatalf("NotifyGroupMutation() error = %v", err)
	}
	deleted := h.executePendingGroupTask(group.ID)
	if deleted.Status != provisioningdomain.TaskSucceeded {
		t.Fatalf("delete task status = %q (last_error=%v)", deleted.Status, deleted.LastError)
	}
	if got := h.downstream.find(http.MethodDelete, "/Groups/"+link.RemoteID); got == nil {
		t.Fatalf("DELETE /Groups/%s が届いていない: %+v", link.RemoteID, h.downstream.snapshot())
	}
}

// 集合を読み戻していないので、除くべき相手を知る手段が無く、全置換はこの接続が
// 追加していないメンバーを消す。
//
// 採用の境界の外側は拒否ではなく非提供である。メンバーが抜けた変更は失敗せず、
// プロビジョニングタスクは成功したまま、除去だけが下流に現れない。拒否として実装すると、Group から
// 1 人外しただけでプロビジョニングタスクが dead_letter に落ち、以後の追加も届かなくなる。
//
//spec:covers RFC7643-OUT-GROUP-NO-MEMBER-REMOVAL: メンバーの除去は送らない。
func TestE2E_GroupMembership_NeverSendsRemovalWhenAMemberLeaves(t *testing.T) {
	h := newE2EHarness(t)
	h.enablePushGroups()
	h.executeTaskDeps.GroupMemberSource = &identitysource.GroupMemberSource{GroupRepo: h.groupRepo}
	ctx := testing_tenant.Default(context.Background())

	group := h.seedGroup()
	stays := h.provisionUser("alice-stays")
	leaves := h.provisionUser("bob-leaves")
	h.addMember(group.ID, stays)
	h.addMember(group.ID, leaves)

	h.notifyGroupMembershipChanged(group.ID)
	if got := h.executePendingGroupTask(group.ID); got.Status != provisioningdomain.TaskSucceeded {
		t.Fatalf("membership task status = %q (last_error=%v)", got.Status, got.LastError)
	}
	// 2 人とも届いていること。除去を送らないという主張が、そもそも 1 人しか
	// 送っていなかったことで成立してしまわないための錘である。
	patches := h.downstream.groupMemberPatches()
	if len(patches) != 1 {
		t.Fatalf("members の PATCH = %d 件, want 1 件: %+v", len(patches), h.downstream.snapshot())
	}
	if _, members := membersOfPatch(t, &patches[0]); len(members) != 2 {
		t.Fatalf("最初の PATCH の members = %v, want 2 人", members)
	}

	removed, err := h.groupRepo.RemoveMember(ctx, h.tenantID, group.ID, leaves)
	if err != nil || !removed {
		t.Fatalf("RemoveMember() = (%v, %v), want (true, nil)", removed, err)
	}

	h.notifyGroupMembershipChanged(group.ID)
	after := h.executePendingGroupTask(group.ID)
	// 非提供であって拒否ではない。除去を送れないことは失敗ではない。
	if after.Status != provisioningdomain.TaskSucceeded {
		t.Fatalf("メンバーが抜けたプロビジョニングタスクの status = %q, want succeeded (last_error=%v)", after.Status, after.LastError)
	}

	patches = h.downstream.groupMemberPatches()
	if len(patches) != 2 {
		t.Fatalf("members の PATCH = %d 件, want 2 件: %+v", len(patches), h.downstream.snapshot())
	}
	op, members := membersOfPatch(t, &patches[1])
	// 抜けた後も送るのは残ったメンバーの増分 `add` である。`remove` も、
	// 残りだけを並べた `replace` も、下流の現在のメンバー集合を前提にする。
	if op != "add" {
		t.Fatalf("メンバーが抜けた後の PATCH op = %q, want add", op)
	}
	stayedRemoteID := h.remoteUserID(stays)
	if len(members) != 1 || members[0] != stayedRemoteID {
		t.Fatalf("メンバーが抜けた後の PATCH members = %v, want [%s]", members, stayedRemoteID)
	}

	// 抜けたメンバーが後続の `add` に居残っていないこと。居残りは除去を送らない
	// こととは別の誤りで、抜けた相手を送り続けることになる。
	if leftRemoteID := h.remoteUserID(leaves); members[0] == leftRemoteID {
		t.Fatalf("抜けたメンバーがまだ add に載っている: %v", members)
	}

	// 下流が受け取った要求のどこにも、除去は現れない。`remove` の Operation も、
	// members を含むリソース表現による全置換も無い。
	for _, request := range h.downstream.snapshot() {
		if _, present := request.body["members"]; present && request.method != http.MethodPatch {
			t.Fatalf("%s %s がリソース表現で members を全置換している: %+v", request.method, request.path, request.body)
		}
		operations, _ := request.body["Operations"].([]any)
		for _, raw := range operations {
			operation, _ := raw.(map[string]any)
			if operation["op"] == "remove" {
				t.Fatalf("除去が下流へ届いている: %s %s %+v", request.method, request.path, operation)
			}
		}
	}
}

// provisionUser は User を 1 人作り、下流へ provision して id を返す。
func (h *e2eHarness) provisionUser(username string) string {
	h.t.Helper()
	created, err := h.adminUsers().CreateUser(testing_tenant.Default(context.Background()), idmanagement.CreateUserInput{
		PreferredUsername: username, Password: "correct-horse-battery-staple-9", Now: clock.Now(),
	})
	if err != nil {
		h.t.Fatalf("CreateUser() error = %v", err)
	}
	h.executePendingTask(created.ID)
	return created.ID
}

// remoteUserID は provision 済みの User の下流 id を返す。
func (h *e2eHarness) remoteUserID(userID string) string {
	h.t.Helper()
	link, err := h.linkRepo.Find(testing_tenant.Default(context.Background()), h.connectionID, provisioningdomain.SourceTypeUser, userID)
	if err != nil || link == nil || link.RemoteID == "" {
		h.t.Fatalf("RemoteResourceLink(%s) = (%+v, %v), want a link carrying the downstream id", userID, link, err)
	}
	return link.RemoteID
}

func (h *e2eHarness) notifyGroupMembershipChanged(groupID string) {
	h.t.Helper()
	if err := h.groupNotifier.NotifyGroupMutation(
		testing_tenant.Default(context.Background()), h.tenantID, groupID, groupports.ProvisioningGroupMembershipChanged, clock.Now(),
	); err != nil {
		h.t.Fatalf("NotifyGroupMutation() error = %v", err)
	}
}

// groupMemberPatches は Group への members PATCH を届いた順に返す。
func (f *fakeSCIMDownstream) groupMemberPatches() []recordedRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []recordedRequest
	for i := range f.requests {
		if f.requests[i].method != http.MethodPatch {
			continue
		}
		operations, _ := f.requests[i].body["Operations"].([]any)
		for _, raw := range operations {
			if operation, ok := raw.(map[string]any); ok && operation["path"] == "members" {
				out = append(out, f.requests[i])
				break
			}
		}
	}
	return out
}

// `GroupPushConfig.display_name_source` が選ぶ。
//
// 既定だけを観測しても選択が働いている証拠にはならない。既定は Group の名前であり、
// 取得元を 1 つも読まない実装でもそこは通る。既定とは違う取得元を選んだ接続を通す。
//
//spec:covers RFC7643-OUT-GROUP-DISPLAY-NAME: デフォルトと異なる取得元を選んだ接続で、`displayName` がその取得元に従う。
func TestE2E_GroupChange_DisplayNameFollowsTheConfiguredSource(t *testing.T) {
	h := newE2EHarness(t)
	h.enablePushGroups()
	group := h.seedGroup()
	h.setGroupEmail(group.ID, "engineering@example.com")

	config := h.connection().GroupPush
	config.DisplayNameSource = provisioningdomain.GroupDisplayNameSourceEmail
	h.setGroupPush(config)

	h.notifyGroupCreated(group.ID)
	if got := h.executePendingGroupTask(group.ID); got.Status != provisioningdomain.TaskSucceeded {
		t.Fatalf("task status = %q (last_error=%v)", got.Status, got.LastError)
	}

	created := h.downstream.find(http.MethodPost, "/Groups")
	if created == nil {
		t.Fatalf("下流へ POST /Groups が届いていない: %+v", h.downstream.snapshot())
	}
	// 名前 (engineering) ではなく、選んだ属性の値が届く。
	if created.body["displayName"] != "engineering@example.com" {
		t.Fatalf("POST /Groups body = %+v, want displayName=engineering@example.com", created.body)
	}
}

// 選んだ属性を Group が持たないときは名前へ落ち、プロビジョニングタスクは失敗しない。表示名を
// fail-closed の判断にすると、設定の打ち間違い 1 つでその Group の送出全体が止まる。
func TestE2E_GroupChange_DisplayNameFallsBackToTheNameWhenTheSourceIsEmpty(t *testing.T) {
	h := newE2EHarness(t)
	h.enablePushGroups()
	group := h.seedGroup() // email も description も持たない。

	config := h.connection().GroupPush
	config.DisplayNameSource = provisioningdomain.GroupDisplayNameSourceEmail
	h.setGroupPush(config)

	h.notifyGroupCreated(group.ID)
	task := h.executePendingGroupTask(group.ID)
	if task.Status != provisioningdomain.TaskSucceeded {
		t.Fatalf("task status = %q, want succeeded (last_error=%v)", task.Status, task.LastError)
	}
	created := h.downstream.find(http.MethodPost, "/Groups")
	if created == nil {
		t.Fatalf("下流へ POST /Groups が届いていない: %+v", h.downstream.snapshot())
	}
	if created.body["displayName"] != "engineering" {
		t.Fatalf("POST /Groups body = %+v, want displayName=engineering (名前へ落ちる)", created.body)
	}
}

// setGroupEmail は Group にメールアドレスを与える。
func (h *e2eHarness) setGroupEmail(groupID, email string) {
	h.t.Helper()
	ctx := testing_tenant.Default(context.Background())
	group, err := h.groupRepo.FindByID(ctx, h.tenantID, groupID)
	if err != nil || group == nil {
		h.t.Fatalf("FindByID() = (%+v, %v)", group, err)
	}
	group.Email = &email
	if err := testing_put.Group(ctx, h.groupRepo, group); err != nil {
		h.t.Fatalf("Save() error = %v", err)
	}
}
