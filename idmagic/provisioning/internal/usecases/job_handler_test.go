package usecases_test

// 主要ユースケース追跡: REQ-PROVISIONING-003、REQ-PROVISIONING-010、REQ-PROVISIONING-018。

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/provisioning/internal/testing_connections"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	provisioningports "github.com/ambi/idmagic/idmagic/provisioning/internal/ports"
	provisioningusecases "github.com/ambi/idmagic/idmagic/provisioning/internal/usecases"
	notificationports "github.com/ambi/idmagic/idmagic/shared/notification/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

func newJobHandlerDeps(t *testing.T, client *fakeTargetClient, attrSource *fakeAttributeSource) (provisioningusecases.JobHandlerDeps, provisioningports.ProvisioningConnectionRepository, provisioningports.ProvisioningTaskRepository) {
	t.Helper()
	executeTaskDeps, connRepo, taskRepo, _ := newExecuteTaskDeps(t, client, attrSource)
	return provisioningusecases.JobHandlerDeps{
		ExecuteTaskDeps: executeTaskDeps,
		ConnectionRepo:  connRepo,
		TaskRepo:        taskRepo,
		Now:             clock.Now,
	}, connRepo, taskRepo
}

const testJobMaxAttempts = 8

func newTestJob(t *testing.T, taskID string, attempts int) *jobsdomain.Job {
	t.Helper()
	params, err := json.Marshal(map[string]string{"task_id": taskID})
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	return &jobsdomain.Job{ID: rows.ID("job-1"), TenantID: testTenantID, Kind: provisioningusecases.KindProvisioningTask, Params: params, Attempts: attempts, MaxAttempts: testJobMaxAttempts}
}

func TestProvisioningTaskHandler_SuccessReturnsNilAndResetsFailureCount(t *testing.T) {
	client := &fakeTargetClient{createUserID: "remote-1"}
	attrSource := &fakeAttributeSource{attrs: map[string]any{"preferred_username": "alice"}, exists: true}
	deps, connRepo, taskRepo := newJobHandlerDeps(t, client, attrSource)
	d := setupConnectionAndTask(t, connRepo, taskRepo, provisioningdomain.OperationCreate)
	conn, _ := connRepo.Find(context.Background(), testTenantID, rows.ID("app-1"))
	conn.ConsecutiveFailureCount = 3
	_ = testing_connections.Put(context.Background(), connRepo, conn)

	handler := provisioningusecases.ProvisioningTaskHandler(deps)
	_, err := handler(context.Background(), newTestJob(t, d.ID, 1))
	if err != nil {
		t.Fatalf("handler() error = %v", err)
	}
	got, _ := connRepo.Find(context.Background(), testTenantID, rows.ID("app-1"))
	if got.ConsecutiveFailureCount != 0 {
		t.Errorf("ConsecutiveFailureCount = %d, want 0 after success", got.ConsecutiveFailureCount)
	}
}

func TestProvisioningTaskHandler_NonTerminalFailureLeavesTaskInFlight(t *testing.T) {
	client := &fakeTargetClient{createUserErr: someRetryableErr()}
	attrSource := &fakeAttributeSource{attrs: map[string]any{"preferred_username": "alice"}, exists: true}
	deps, connRepo, taskRepo := newJobHandlerDeps(t, client, attrSource)
	d := setupConnectionAndTask(t, connRepo, taskRepo, provisioningdomain.OperationCreate)

	handler := provisioningusecases.ProvisioningTaskHandler(deps)
	_, err := handler(context.Background(), newTestJob(t, d.ID, 1))
	if err == nil {
		t.Fatal("handler() should return the downstream error so Jobs retries")
	}
	got, _ := taskRepo.Find(context.Background(), testTenantID, d.ID)
	if got.Status != provisioningdomain.TaskInFlight {
		t.Errorf("task.Status = %v, want in_flight (non-terminal attempt)", got.Status)
	}
}

func TestProvisioningTaskHandler_TerminalFailureMarksDeadLetter(t *testing.T) {
	client := &fakeTargetClient{createUserErr: someRetryableErr()}
	attrSource := &fakeAttributeSource{attrs: map[string]any{"preferred_username": "alice"}, exists: true}
	deps, connRepo, taskRepo := newJobHandlerDeps(t, client, attrSource)
	d := setupConnectionAndTask(t, connRepo, taskRepo, provisioningdomain.OperationCreate)

	handler := provisioningusecases.ProvisioningTaskHandler(deps)
	_, err := handler(context.Background(), newTestJob(t, d.ID, 8)) // attempts == max_attempts: terminal
	if err == nil {
		t.Fatal("handler() should still return the error (Jobs itself records JobFailed terminal)")
	}
	got, _ := taskRepo.Find(context.Background(), testTenantID, d.ID)
	if got.Status != provisioningdomain.TaskDeadLetter {
		t.Errorf("task.Status = %v, want dead_letter (terminal attempt)", got.Status)
	}
}

func TestProvisioningTaskHandler_QuarantinesConnectionAfterConsecutiveFailureThreshold(t *testing.T) {
	client := &fakeTargetClient{createUserErr: someRetryableErr()}
	attrSource := &fakeAttributeSource{attrs: map[string]any{"preferred_username": "alice"}, exists: true}
	deps, connRepo, taskRepo := newJobHandlerDeps(t, client, attrSource)
	conn := activeConnection(rows.ID("app-1"), provisioningdomain.ScopeAllUsers)
	conn.QuarantineAfterConsecutiveFailure = 2
	if err := connRepo.Register(context.Background(), conn, "secret"); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	handler := provisioningusecases.ProvisioningTaskHandler(deps)

	for i := range 2 {
		d := &provisioningdomain.ProvisioningTask{
			ID: idFor(i), TenantID: testTenantID, ConnectionID: rows.ID("app-1"), SourceType: provisioningdomain.SourceTypeUser, SourceID: rows.ID("user-1"),
			SourceVersion: int64(i + 1), Operation: provisioningdomain.OperationCreate, Status: provisioningdomain.TaskInFlight, CreatedAt: clock.Now(), UpdatedAt: clock.Now(),
		}
		if _, err := taskRepo.Save(context.Background(), d); err != nil {
			t.Fatalf("Save() error = %v", err)
		}
		if _, err := handler(context.Background(), newTestJob(t, d.ID, 8)); err == nil {
			t.Fatal("handler() should return the downstream error")
		}
	}
	got, err := connRepo.Find(context.Background(), testTenantID, rows.ID("app-1"))
	if err != nil {
		t.Fatalf("Find() error = %v", err)
	}
	if got.Health != provisioningdomain.HealthQuarantined {
		t.Errorf("connection.Health = %v, want quarantined after %d consecutive terminal failures", got.Health, conn.QuarantineAfterConsecutiveFailure)
	}
}

// recordingNotifier は Notifier へ渡った送信要求を残す。
type recordingNotifier struct {
	sent []notificationports.Notification
}

func (n *recordingNotifier) Notify(_ context.Context, notification notificationports.Notification) bool {
	n.sent = append(n.sent, notification)
	return true
}

// failTerminally は接続 app-1 のプロビジョニングタスクを count 回、最終試行で失敗させる。
func failTerminally(t *testing.T, deps provisioningusecases.JobHandlerDeps, taskRepo provisioningports.ProvisioningTaskRepository, count int) {
	t.Helper()
	handler := provisioningusecases.ProvisioningTaskHandler(deps)
	for i := range count {
		task := &provisioningdomain.ProvisioningTask{
			ID: idFor(i), TenantID: testTenantID, ConnectionID: rows.ID("app-1"), SourceType: provisioningdomain.SourceTypeUser, SourceID: rows.ID("user-1"),
			SourceVersion: int64(i + 1), Operation: provisioningdomain.OperationCreate, Status: provisioningdomain.TaskInFlight, CreatedAt: clock.Now(), UpdatedAt: clock.Now(),
		}
		if _, err := taskRepo.Save(context.Background(), task); err != nil {
			t.Fatalf("Save() error = %v", err)
		}
		if _, err := handler(context.Background(), newTestJob(t, task.ID, testJobMaxAttempts)); err == nil {
			t.Fatal("handler() should return the downstream error")
		}
	}
}

//spec:covers REQ-PROVISIONING-011: 連続失敗で接続を隔離すると、notification_email を宛先に、アプリケーション ID、保存した隔離の理由、隔離の時刻を差し込んだ隔離の通知を一度だけ Notifier へ渡し、隔離後の失敗では送らない。
func TestProvisioningTaskHandler_QuarantineNotifiesTheNotificationEmailOnce(t *testing.T) {
	client := &fakeTargetClient{createUserErr: someRetryableErr()}
	attrSource := &fakeAttributeSource{attrs: map[string]any{"preferred_username": "alice"}, exists: true}
	deps, connRepo, taskRepo := newJobHandlerDeps(t, client, attrSource)
	notifier := &recordingNotifier{}
	deps.Notifier = notifier
	quarantinedAt := time.Date(2026, 9, 26, 3, 4, 59, 0, time.UTC)
	deps.Now = func() time.Time { return quarantinedAt }
	conn := activeConnection(rows.ID("app-1"), provisioningdomain.ScopeAllUsers)
	conn.QuarantineAfterConsecutiveFailure = 2
	conn.NotificationEmail = new("provisioning-alerts@example.test")
	if err := connRepo.Register(context.Background(), conn, "secret"); err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	failTerminally(t, deps, taskRepo, 2)
	held := &provisioningdomain.ProvisioningTask{
		ID: idFor(2), TenantID: testTenantID, ConnectionID: rows.ID("app-1"), SourceType: provisioningdomain.SourceTypeUser, SourceID: rows.ID("user-1"),
		SourceVersion: 3, Operation: provisioningdomain.OperationCreate, Status: provisioningdomain.TaskInFlight, JobID: new(rows.ID("job-1")), CreatedAt: quarantinedAt, UpdatedAt: quarantinedAt,
	}
	if _, err := taskRepo.Save(t.Context(), held); err != nil {
		t.Fatal(err)
	}
	if _, err := provisioningusecases.ProvisioningTaskHandler(deps)(t.Context(), newTestJob(t, held.ID, testJobMaxAttempts)); err != nil {
		t.Fatalf("quarantined task should be held: %v", err)
	}

	want := []notificationports.Notification{{
		TenantID: testTenantID,
		To:       "provisioning-alerts@example.test",
		Key:      notificationports.TemplateKeyProvisioningConnectionQuarantined,
		Vars: map[string]string{
			"user_display_name": "",
			"application_id":    rows.ID("app-1"),
			"quarantine_reason": someRetryableErr().Error(),
			"quarantined_at":    "2026-09-26 03:04 UTC",
		},
	}}
	if !reflect.DeepEqual(notifier.sent, want) {
		t.Fatalf("notifications = %+v, want exactly %+v", notifier.sent, want)
	}
}

func TestProvisioningTaskHandler_QuarantineSendsNothingWithoutANotificationEmail(t *testing.T) {
	for _, email := range []*string{nil, new(" \t")} {
		t.Run(fmt.Sprintf("%v", email != nil), func(t *testing.T) {
			client := &fakeTargetClient{createUserErr: someRetryableErr()}
			attrSource := &fakeAttributeSource{attrs: map[string]any{"preferred_username": "alice"}, exists: true}
			deps, connRepo, taskRepo := newJobHandlerDeps(t, client, attrSource)
			notifier := &recordingNotifier{}
			deps.Notifier = notifier
			conn := activeConnection(rows.ID("app-1"), provisioningdomain.ScopeAllUsers)
			conn.QuarantineAfterConsecutiveFailure = 1
			conn.NotificationEmail = email
			if err := connRepo.Register(context.Background(), conn, "secret"); err != nil {
				t.Fatalf("Register() error = %v", err)
			}

			failTerminally(t, deps, taskRepo, 1)

			got, _ := connRepo.Find(context.Background(), testTenantID, rows.ID("app-1"))
			if got.Health != provisioningdomain.HealthQuarantined {
				t.Fatalf("connection.Health = %v, want quarantined", got.Health)
			}
			if len(notifier.sent) != 0 {
				t.Fatalf("notification_email=%v: notifications = %+v, want none", email, notifier.sent)
			}
		})
	}
}

func idFor(i int) string {
	return []string{rows.ID("task-a"), rows.ID("task-b"), rows.ID("task-c")}[i]
}

func someRetryableErr() error { return &retryableTestErr{} }

type retryableTestErr struct{}

func (*retryableTestErr) Error() string { return "downstream unavailable" }

// emittedWith は発行の時点で保存先から読める状態を、イベントと対にして残す。
// 発行が保存より先に動けば、ここに保存前の状態が残る。
type emittedWith struct {
	event      spec.DomainEvent
	taskStatus provisioningdomain.ProvisioningTaskStatus
	health     provisioningdomain.ProvisioningHealth
}

func recordEmissions(deps *provisioningusecases.JobHandlerDeps, connRepo provisioningports.ProvisioningConnectionRepository, taskRepo provisioningports.ProvisioningTaskRepository) *[]emittedWith {
	var emitted []emittedWith
	deps.Emit = func(event spec.DomainEvent) {
		record := emittedWith{event: event}
		var taskID string
		switch e := event.(type) {
		case *provisioningdomain.UserProvisioned:
			taskID = e.TaskID
		case *provisioningdomain.UserProvisioningFailed:
			taskID = e.TaskID
		}
		if taskID != "" {
			d, _ := taskRepo.Find(context.Background(), testTenantID, taskID)
			record.taskStatus = d.Status
		}
		conn, _ := connRepo.Find(context.Background(), testTenantID, rows.ID("app-1"))
		record.health = conn.Health
		emitted = append(emitted, record)
	}
	return &emitted
}

//spec:covers EX-PROVISIONING-003-01: ジョブが下流への作成に成功すると、プロビジョニングタスクを succeeded に保存した後で UserProvisioned を一度だけ発行する。
func TestProvisioningTaskHandler_EmitsTheTransitionEventOnceAfterSucceeding(t *testing.T) {
	client := &fakeTargetClient{createUserID: "remote-1"}
	attrSource := &fakeAttributeSource{attrs: map[string]any{"preferred_username": "alice"}, exists: true}
	deps, connRepo, taskRepo := newJobHandlerDeps(t, client, attrSource)
	d := setupConnectionAndTask(t, connRepo, taskRepo, provisioningdomain.OperationCreate)
	emitted := recordEmissions(&deps, connRepo, taskRepo)
	handler := provisioningusecases.ProvisioningTaskHandler(deps)

	// Jobs はリースを失ったジョブを別の worker で再実行し得る。
	for range 2 {
		if _, err := handler(context.Background(), newTestJob(t, d.ID, 1)); err != nil {
			t.Fatalf("handler() error = %v", err)
		}
	}
	if len(*emitted) != 1 || client.createCalls != 1 {
		t.Fatalf("emitted = %+v, createCalls = %d; want one event and one downstream create across two runs", *emitted, client.createCalls)
	}
	got := (*emitted)[0]
	provisioned, ok := got.event.(*provisioningdomain.UserProvisioned)
	if !ok || provisioned.RemoteID != "remote-1" || provisioned.TaskID != d.ID || got.taskStatus != provisioningdomain.TaskSucceeded {
		t.Fatalf("emitted %+v with task status %v, want UserProvisioned for %s/remote-1 after succeeded", got.event, got.taskStatus, d.ID)
	}
}

//spec:covers EX-PROVISIONING-010-01: 最後の試行が失敗すると dead_letter を保存した後で UserProvisioningFailed を発行し、非終端の失敗では発行しない。
func TestProvisioningTaskHandler_TerminalFailureEmitsFailedThenQuarantinedOnce(t *testing.T) {
	client := &fakeTargetClient{createUserErr: someRetryableErr()}
	attrSource := &fakeAttributeSource{attrs: map[string]any{"preferred_username": "alice"}, exists: true}
	deps, connRepo, taskRepo := newJobHandlerDeps(t, client, attrSource)
	conn := activeConnection(rows.ID("app-1"), provisioningdomain.ScopeAllUsers)
	conn.QuarantineAfterConsecutiveFailure = 2
	if err := connRepo.Register(context.Background(), conn, "secret"); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	emitted := recordEmissions(&deps, connRepo, taskRepo)
	handler := provisioningusecases.ProvisioningTaskHandler(deps)

	for i := range 3 {
		d := &provisioningdomain.ProvisioningTask{
			ID: idFor(i), TenantID: testTenantID, ConnectionID: rows.ID("app-1"), SourceType: provisioningdomain.SourceTypeUser, SourceID: rows.ID("user-1"),
			SourceVersion: int64(i + 1), Operation: provisioningdomain.OperationCreate, Status: provisioningdomain.TaskInFlight, CreatedAt: clock.Now(), UpdatedAt: clock.Now(),
		}
		if i == 2 {
			d.JobID = new(rows.ID("job-1"))
		}
		if _, err := taskRepo.Save(context.Background(), d); err != nil {
			t.Fatalf("Save() error = %v", err)
		}
		if i == 2 {
			if _, err := handler(t.Context(), newTestJob(t, d.ID, testJobMaxAttempts)); err != nil {
				t.Fatalf("quarantined task should not fail terminally: %v", err)
			}
			stored, err := taskRepo.Find(t.Context(), testTenantID, d.ID)
			if err != nil || stored.Status != provisioningdomain.TaskPending {
				t.Fatalf("held task=%+v error=%v", stored, err)
			}
			continue
		}
		if _, err := handler(context.Background(), newTestJob(t, d.ID, 1)); err == nil {
			t.Fatal("handler() non-terminal attempt should return the downstream error")
		}
		if _, err := handler(context.Background(), newTestJob(t, d.ID, testJobMaxAttempts)); err == nil {
			t.Fatal("handler() terminal attempt should return the downstream error")
		}
	}

	wantTypes := []string{"UserProvisioningFailed", "UserProvisioningFailed", "ConnectionQuarantined"}
	gotTypes := make([]string, 0, len(*emitted))
	for _, e := range *emitted {
		gotTypes = append(gotTypes, e.event.EventType())
	}
	if !slices.Equal(gotTypes, wantTypes) {
		t.Fatalf("emitted = %v, want %v", gotTypes, wantTypes)
	}
	failed := (*emitted)[0]
	if e := failed.event.(*provisioningdomain.UserProvisioningFailed); e.TaskID != idFor(0) || e.SourceType != provisioningdomain.SourceTypeUser ||
		e.SourceID != rows.ID("user-1") || e.Error != "downstream unavailable" || failed.taskStatus != provisioningdomain.TaskDeadLetter {
		t.Errorf("first failure = %+v with task status %v, want task-a/user-1 after dead_letter", e, failed.taskStatus)
	}
	quarantined := (*emitted)[2]
	if e := quarantined.event.(*provisioningdomain.ConnectionQuarantined); e.ApplicationID != rows.ID("app-1") || e.ConsecutiveFailures != 2 ||
		e.Reason != "downstream unavailable" || quarantined.health != provisioningdomain.HealthQuarantined {
		t.Errorf("quarantine = %+v with health %v, want app-1 after 2 failures once quarantined", e, quarantined.health)
	}
}

//spec:covers EX-PROVISIONING-018-01: 必須属性を解決できないプロビジョニングタスクは、試行回数が残っていても dead_letter になり UserProvisioningFailed を発行する。
func TestProvisioningTaskHandler_UnresolvedRequiredMappingDeadLettersOnFirstAttempt(t *testing.T) {
	client := &fakeTargetClient{createUserErr: fmt.Errorf("mapping emails: %w", provisioningports.ErrRequiredAttributeUnresolved)}
	attrSource := &fakeAttributeSource{attrs: map[string]any{"preferred_username": "alice"}, exists: true}
	deps, connRepo, taskRepo := newJobHandlerDeps(t, client, attrSource)
	d := setupConnectionAndTask(t, connRepo, taskRepo, provisioningdomain.OperationCreate)
	emitted := recordEmissions(&deps, connRepo, taskRepo)

	if _, err := provisioningusecases.ProvisioningTaskHandler(deps)(context.Background(), newTestJob(t, d.ID, 1)); err != nil {
		t.Fatalf("handler() error = %v, want nil so Jobs does not retry a settled task", err)
	}
	got, _ := taskRepo.Find(context.Background(), testTenantID, d.ID)
	conn, _ := connRepo.Find(context.Background(), testTenantID, rows.ID("app-1"))
	if got.Status != provisioningdomain.TaskDeadLetter || len(*emitted) != 1 || (*emitted)[0].event.EventType() != "UserProvisioningFailed" {
		t.Fatalf("status = %v, emitted = %+v; want dead_letter and one UserProvisioningFailed on the first attempt", got.Status, *emitted)
	}
	// 属性の欠落は 1 人の User の問題であり、下流の健全性を表さない。
	if conn.ConsecutiveFailureCount != 0 {
		t.Errorf("ConsecutiveFailureCount = %d, want 0", conn.ConsecutiveFailureCount)
	}
}
