package testing_contract

import (
	"slices"
	"testing"
	"time"

	provisioningdomain "github.com/ambi/idmagic/idmagic/provisioning/internal/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
)

// runQuarantineTasks は保留の保存と、前のジョブを含む pending のページングを両実装で検査する。
func runQuarantineTasks(t *testing.T, f Fixture) {
	t.Helper()
	ctx := t.Context()
	newID := func() string {
		id, err := spec.NewUUIDv4()
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	ids := []string{newID(), newID(), newID()}
	slices.Sort(ids)
	createdAt := f.Now.Truncate(time.Second)
	for index, id := range slices.Backward(ids) {
		at := createdAt
		if index == 2 {
			at = at.Add(100 * time.Millisecond)
		}
		task := &provisioningdomain.ProvisioningTask{
			ID: id, TenantID: f.TenantA, ConnectionID: f.Application,
			SourceType: provisioningdomain.SourceTypeUser, SourceID: newID(), SourceVersion: 1,
			Operation: provisioningdomain.OperationDelete, Status: provisioningdomain.TaskPending, CreatedAt: at, UpdatedAt: at,
		}
		if created, err := f.Tasks.Save(ctx, task); err != nil || !created {
			t.Fatalf("Save=%v error=%v", created, err)
		}
		testing_invariants.RequireRejected(t, *task,
			func(d *provisioningdomain.ProvisioningTask) error { _, err := f.Tasks.Save(ctx, d); return err },
			func() (*provisioningdomain.ProvisioningTask, error) { return f.Tasks.Find(ctx, f.TenantA, id) })
	}
	checkTaskPages(t, f, ids, createdAt)
	jobID, otherJobID := newID(), newID()
	if changed, err := f.Tasks.AttachJob(ctx, f.TenantA, ids[0], jobID, nil); err != nil || !changed {
		t.Fatalf("AttachJob=%v error=%v", changed, err)
	}
	// 終端に達したタスクは、遅れて終わったジョブでは変わらない。
	for _, step := range []struct {
		status provisioningdomain.ProvisioningTaskStatus
		want   bool
	}{{provisioningdomain.TaskDeadLetter, true}, {provisioningdomain.TaskSucceeded, false}, {provisioningdomain.TaskInFlight, false}} {
		if changed, err := f.Tasks.UpdateStatus(ctx, f.TenantA, ids[2], step.status, nil); err != nil || changed != step.want {
			t.Fatalf("UpdateStatus(%s) = (%v, %v), want %v", step.status, changed, err, step.want)
		}
	}
	if got, err := f.Tasks.Find(ctx, f.TenantA, ids[2]); err != nil || got == nil || got.Status != provisioningdomain.TaskDeadLetter {
		t.Fatalf("終端に達したタスク = (%+v, %v)", got, err)
	}
	if retried, err := f.Tasks.RetryDeadLetter(ctx, f.TenantA, ids[2]); err != nil || !retried {
		t.Fatalf("RetryDeadLetter = (%v, %v)", retried, err)
	}
	lastError := "previous downstream failure"
	if changed, err := f.Tasks.UpdateStatus(ctx, f.TenantA, ids[0], provisioningdomain.TaskInFlight, &lastError); err != nil || !changed {
		t.Fatal(err)
	}
	for _, input := range []struct{ tenant, task, job string }{
		{f.TenantB, ids[0], jobID}, {f.TenantA, ids[0], otherJobID}, {f.TenantA, ids[1], jobID},
	} {
		if changed, err := f.Tasks.Suspend(ctx, input.tenant, input.task, input.job); err != nil || changed {
			t.Fatalf("unmatched suspend=%v error=%v; want no change", changed, err)
		}
	}
	if changed, err := f.Tasks.Suspend(ctx, f.TenantA, ids[0], jobID); err != nil || !changed {
		t.Fatalf("suspend=%v error=%v; want saved pending", changed, err)
	}
	if changed, err := f.Tasks.Suspend(ctx, f.TenantA, ids[0], jobID); err != nil || changed {
		t.Fatalf("repeated suspend=%v error=%v; want no change", changed, err)
	}
	stored, err := f.Tasks.Find(ctx, f.TenantA, ids[0])
	if err != nil || stored.Status != provisioningdomain.TaskPending || stored.JobID == nil || *stored.JobID != jobID || stored.LastError == nil || *stored.LastError != lastError || stored.CompletedAt != nil {
		t.Fatalf("held task=%+v error=%v", stored, err)
	}
	// 同時刻の ID の順序と、小数秒を持たない時刻から持つ時刻への境界を同じカーソルで読む。
	var afterAt time.Time
	var afterID string
	var seen []string
	for {
		page, err := f.Tasks.ListUnenqueued(ctx, afterAt, afterID, 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) == 0 {
			break
		}
		if len(page) != 1 {
			t.Fatalf("page has %d tasks; want at most one", len(page))
		}
		task := page[0]
		if task.TenantID == f.TenantA && task.ConnectionID == f.Application {
			seen = append(seen, task.ID)
		}
		afterAt, afterID = task.CreatedAt, task.ID
	}
	if !slices.Equal(seen, ids) {
		t.Fatalf("paged tasks=%v; want %v including the held task", seen, ids)
	}
	for _, previous := range []*string{nil, &otherJobID} {
		if changed, err := f.Tasks.AttachJob(ctx, f.TenantA, ids[0], jobID, previous); err != nil || changed {
			t.Fatalf("stale snapshot attached the old job: changed=%v error=%v", changed, err)
		}
	}
	if changed, err := f.Tasks.AttachJob(ctx, f.TenantA, ids[0], otherJobID, &jobID); err != nil || !changed {
		t.Fatalf("reattach=%v error=%v", changed, err)
	}
	if changed, err := f.Tasks.Suspend(ctx, f.TenantA, ids[0], jobID); err != nil || changed {
		t.Fatalf("stale job suspended new dispatch: changed=%v error=%v", changed, err)
	}
	stored, err = f.Tasks.Find(ctx, f.TenantA, ids[0])
	if err != nil || stored.Status != provisioningdomain.TaskInFlight || stored.JobID == nil || *stored.JobID != otherJobID {
		t.Fatalf("reattached task=%+v error=%v", stored, err)
	}
}

//spec:covers REQ-PROVISIONING-015: 接続のタスク一覧と前ページの読み出しは同じテナントと接続に閉じる。
//spec:covers REQ-SYSTEM-026: タスクの前ページはカーソルを除き、同時刻の ID も比較して直前の行を選ぶ。
func checkTaskPages(t *testing.T, f Fixture, ids []string, createdAt time.Time) {
	t.Helper()
	ctx := t.Context()
	pending, succeeded := provisioningdomain.TaskPending, provisioningdomain.TaskSucceeded
	user, group := provisioningdomain.SourceTypeUser, provisioningdomain.SourceTypeGroup
	listed, err := f.Tasks.ListByConnection(ctx, f.TenantA, f.Application, &pending, 1)
	if err != nil || len(listed) != 1 || listed[0].ID != ids[2] {
		t.Fatalf("ListByConnection = (%+v, %v), want newest task %s", listed, err, ids[2])
	}
	page, err := f.Tasks.ListPageBeforeByConnection(ctx, f.TenantA, f.Application, &pending, &user, createdAt, ids[0], 1)
	if err != nil || len(page) != 1 || page[0].ID != ids[1] {
		t.Fatalf("ListPageBeforeByConnection = (%+v, %v), want predecessor %s", page, err, ids[1])
	}
	for _, selection := range []struct {
		tenant, connection string
		status             provisioningdomain.ProvisioningTaskStatus
	}{
		{f.TenantB, f.Application, pending},
		{f.TenantA, f.SiblingApplication, pending},
		{f.TenantA, f.Application, succeeded},
	} {
		items, err := f.Tasks.ListByConnection(ctx, selection.tenant, selection.connection, &selection.status, 10)
		if err != nil || len(items) != 0 {
			t.Fatalf("ListByConnection(%+v) = (%+v, %v), want empty", selection, items, err)
		}
		items, err = f.Tasks.ListPageBeforeByConnection(ctx, selection.tenant, selection.connection, &selection.status, &user, createdAt, ids[0], 10)
		if err != nil || len(items) != 0 {
			t.Fatalf("ListPageBeforeByConnection(%+v) = (%+v, %v), want empty", selection, items, err)
		}
	}
	if items, err := f.Tasks.ListPageBeforeByConnection(ctx, f.TenantA, f.Application, &pending, &group, createdAt, ids[0], 10); err != nil || len(items) != 0 {
		t.Fatalf("group task page = (%+v, %v), want empty", items, err)
	}
}
