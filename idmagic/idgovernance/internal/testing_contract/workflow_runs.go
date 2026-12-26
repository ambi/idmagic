package testing_contract

import (
	"context"
	"slices"
	"testing"
	"time"

	igdomain "github.com/ambi/idmagic/idmagic/idgovernance/internal/domain"
	igports "github.com/ambi/idmagic/idmagic/idgovernance/internal/ports"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
)

// WorkflowRunFixture の WorkflowID と OtherWorkflowID は TenantA の保存済みのワークフローである。NewID は UUID を返す。
type WorkflowRunFixture struct {
	Runs igports.LifecycleWorkflowRunRepository
	// Jobs は Runs の実行へ JobRepo の Job を投入して関連付ける。
	Jobs            igports.LifecycleWorkflowRunJobQueue
	JobRepo         jobsports.JobRepository
	TenantA         string
	TenantB         string
	WorkflowID      string
	OtherWorkflowID string
	// UserIDs は三人の利用者の ID である。
	UserIDs []string
	Now     time.Time
	NewID   func() string
}

// RunWorkflowRuns は、ライフサイクルワークフローの実行の保存先の約束を検査する。
func RunWorkflowRuns(t *testing.T, newFixture func(*testing.T) WorkflowRunFixture) {
	t.Helper()
	for _, p := range []struct {
		name  string
		check func(*testing.T, WorkflowRunFixture)
	}{
		{"実行の往復", workflowRunRoundTrip},
		{"同じ利用者の直列化", workflowRunSerialized},
		{"ステップの記録と再試行", workflowRunCheckpointAndRetry},
		{"ジョブの割り当て", workflowRunAttachJob},
		{"待機中の取り消し", workflowRunCancelQueued},
	} {
		t.Run(p.name, func(t *testing.T) { p.check(t, newFixture(t)) })
	}
}

// workflowActions は、実行が運ぶすべての項目を持つアクションである。アクションの種類が使わない項目も JSON で往復させ、
// 欠落を検出する。
var workflowActions = []igdomain.WorkflowAction{
	{Kind: igdomain.WorkflowActionAddGroupMember, GroupID: "group-1", ApplicationID: "app-1", Visibility: "visible", RequiredAction: idmdomain.RequiredActionVerifyEmail, Reason: "joiner", TemplateKey: "welcome"},
	{Kind: igdomain.WorkflowActionSetRequiredAction, GroupID: "group-2", ApplicationID: "app-2", Visibility: "hidden", RequiredAction: idmdomain.RequiredActionUpdatePassword, Reason: "mover", TemplateKey: "notice"},
}

func newWorkflowRun(f WorkflowRunFixture, workflowID, userID string, triggeredAt time.Time) (*igdomain.WorkflowRun, []igdomain.WorkflowStep) {
	run := &igdomain.WorkflowRun{
		ID: f.NewID(), TenantID: f.TenantA, WorkflowID: workflowID, Revision: 1, SourceOccurrenceID: f.NewID(), TargetUserID: userID,
		TriggerKind: igdomain.WorkflowTriggerUserAttributesChanged, ChangedFields: []string{"department"},
		Actions: slices.Clone(workflowActions), Status: igdomain.WorkflowRunQueued, TriggeredAt: triggeredAt,
	}
	steps := make([]igdomain.WorkflowStep, len(run.Actions))
	for i, action := range run.Actions {
		steps[i] = igdomain.WorkflowStep{RunID: run.ID, Index: i, Action: action, Outcome: igdomain.WorkflowStepPending}
	}
	return run, steps
}

func saveRun(t *testing.T, f WorkflowRunFixture, run *igdomain.WorkflowRun, steps []igdomain.WorkflowStep) {
	t.Helper()
	if created, err := f.Runs.SaveRun(context.Background(), run, steps); err != nil || !created {
		t.Fatalf("SaveRun = (%v, %v)", created, err)
	}
}

func findRun(t *testing.T, f WorkflowRunFixture, tenantID, runID string) *igdomain.WorkflowRun {
	t.Helper()
	got, err := f.Runs.FindRun(context.Background(), tenantID, runID)
	if err != nil {
		t.Fatalf("FindRun: %v", err)
	}
	return got
}

func listSteps(t *testing.T, f WorkflowRunFixture, tenantID, runID string) []igdomain.WorkflowStep {
	t.Helper()
	got, err := f.Runs.ListSteps(context.Background(), tenantID, runID)
	if err != nil {
		t.Fatalf("ListSteps: %v", err)
	}
	return got
}

func startRun(t *testing.T, f WorkflowRunFixture, runID string) bool {
	t.Helper()
	started, err := f.Runs.StartRun(context.Background(), f.TenantA, runID, f.Now)
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	return started
}

// workflowRunRoundTrip は、実行とステップのすべての項目を ID、一覧、ステップの一覧から読み戻し、同じ発火の二度目の保存を
// 作らず、別のテナントから引けないことを確かめる。実行のジョブは読み出したアクションとステップで作用を進める。
//
//spec:covers REQ-IDGOVERNANCE-004, REQ-IDGOVERNANCE-012: 実行のバージョン、発火元、対象の利用者、発火の種類、変わった属性、アクション、状態、時刻と、ステップのアクションと結果を読み戻し、同じ発火の二度目の保存は作らず、別のテナントからは見つからないこと。
func workflowRunRoundTrip(t *testing.T, f WorkflowRunFixture) {
	t.Helper()
	ctx := context.Background()
	run, steps := newWorkflowRun(f, f.WorkflowID, f.UserIDs[0], f.Now)
	jobOwned := testing_roundtrip.Except("JobID", "ジョブは EnqueueRunJob が割り当てる")
	testing_roundtrip.RequireFullyPopulated(t, *run, jobOwned)
	saveRun(t, f, run, steps)
	got := findRun(t, f, f.TenantA, run.ID)
	if got == nil {
		t.Fatal("保存した実行を読めない")
	}
	testing_roundtrip.AssertEqual(t, *run, *got, jobOwned)
	listed, err := f.Runs.ListRuns(ctx, f.TenantA, f.WorkflowID, 10)
	if err != nil || len(listed) != 1 {
		t.Fatalf("ListRuns = (%+v, %v)", listed, err)
	}
	testing_roundtrip.AssertEqual(t, *run, *listed[0], jobOwned)
	storedSteps := listSteps(t, f, f.TenantA, run.ID)
	if len(storedSteps) != len(steps) {
		t.Fatalf("ListSteps = %+v、%d 件のはず", storedSteps, len(steps))
	}
	for i := range steps {
		testing_roundtrip.AssertEqual(t, steps[i], storedSteps[i])
	}
	duplicate := *run
	duplicate.ID = f.NewID()
	if created, err := f.Runs.SaveRun(ctx, &duplicate, steps); err != nil || created {
		t.Fatalf("同じ発火の SaveRun = (%v, %v)、作らないはず", created, err)
	}
	if got := findRun(t, f, f.TenantA, duplicate.ID); got != nil {
		t.Fatalf("同じ発火の実行が残る: %+v", got)
	}
	if got := findRun(t, f, f.TenantB, run.ID); got != nil {
		t.Fatalf("別のテナントの FindRun = %+v", got)
	}
	if got := listSteps(t, f, f.TenantB, run.ID); len(got) != 0 {
		t.Fatalf("別のテナントの ListSteps = %+v", got)
	}
	if listed, err := f.Runs.ListRuns(ctx, f.TenantB, f.WorkflowID, 10); err != nil || len(listed) != 0 {
		t.Fatalf("別のテナントの ListRuns = (%+v, %v)", listed, err)
	}
}

// workflowRunSerialized は、同じ利用者の実行を発火の順に一つずつ始め、終わった実行の後の実行を始められることを確かめる。
// 前の実行の作用の前に後の実行が走ると、利用者の状態が発火の順と逆に収束する。
//
//spec:covers REQ-IDGOVERNANCE-010: 同じ利用者に前の待機中か実行中の実行があれば後の実行を始めず、前の実行が終われば始め、ほかの利用者の実行は妨げず、始めた実行は二度始めないこと。
func workflowRunSerialized(t *testing.T, f WorkflowRunFixture) {
	t.Helper()
	ctx := context.Background()
	first, firstSteps := newWorkflowRun(f, f.WorkflowID, f.UserIDs[0], f.Now)
	second, secondSteps := newWorkflowRun(f, f.WorkflowID, f.UserIDs[0], f.Now.Add(time.Minute))
	other, otherSteps := newWorkflowRun(f, f.WorkflowID, f.UserIDs[1], f.Now.Add(time.Minute))
	saveRun(t, f, first, firstSteps)
	saveRun(t, f, second, secondSteps)
	saveRun(t, f, other, otherSteps)
	if startRun(t, f, second.ID) {
		t.Fatal("前の実行の待機中に後の実行が始まった")
	}
	if !startRun(t, f, other.ID) {
		t.Fatal("ほかの利用者の実行が始まらない")
	}
	if !startRun(t, f, first.ID) {
		t.Fatal("前の実行が始まらない")
	}
	if startRun(t, f, first.ID) {
		t.Fatal("始めた実行が二度始まった")
	}
	if startRun(t, f, second.ID) {
		t.Fatal("前の実行の実行中に後の実行が始まった")
	}
	if err := f.Runs.CompleteRun(ctx, f.TenantA, first.ID, igdomain.WorkflowRunSucceeded, f.Now); err != nil {
		t.Fatalf("CompleteRun: %v", err)
	}
	if got := findRun(t, f, f.TenantA, first.ID); got == nil || got.Status != igdomain.WorkflowRunSucceeded {
		t.Fatalf("終えた実行 = %+v", got)
	}
	if !startRun(t, f, second.ID) {
		t.Fatal("前の実行が終わった後に後の実行が始まらない")
	}
	if got := findRun(t, f, f.TenantA, second.ID); got == nil || got.Status != igdomain.WorkflowRunRunning {
		t.Fatalf("始めた実行 = %+v", got)
	}
}

// workflowRunCheckpointAndRetry は、ステップの結果を記録し、再試行が失敗したステップだけを待機へ戻して成功したステップを
// 残すことを確かめる。再試行のジョブは成功済みのステップを飛ばす。
//
//spec:covers REQ-IDGOVERNANCE-009: ステップの結果、エラーの符号、完了の時刻を記録し、再試行は失敗か一部失敗の実行だけを待機へ戻してジョブを外し、失敗したステップだけを待機へ戻し、別のテナントの記録と再試行は届かないこと。
func workflowRunCheckpointAndRetry(t *testing.T, f WorkflowRunFixture) {
	t.Helper()
	ctx := context.Background()
	run, steps := newWorkflowRun(f, f.WorkflowID, f.UserIDs[0], f.Now)
	saveRun(t, f, run, steps)
	startRun(t, f, run.ID)
	completed := f.Now.Add(time.Second)
	changed := igdomain.WorkflowStep{RunID: run.ID, Index: 0, Action: steps[0].Action, Outcome: igdomain.WorkflowStepChanged, CompletedAt: &completed}
	failed := igdomain.WorkflowStep{RunID: run.ID, Index: 1, Action: steps[1].Action, Outcome: igdomain.WorkflowStepFailed, ErrorCode: "temporarily_unavailable", CompletedAt: &completed}
	testing_roundtrip.RequireFullyPopulated(t, failed)
	for _, step := range []igdomain.WorkflowStep{changed, failed} {
		if err := f.Runs.CheckpointStep(ctx, f.TenantA, run.ID, step); err != nil {
			t.Fatalf("CheckpointStep: %v", err)
		}
	}
	if err := f.Runs.CheckpointStep(ctx, f.TenantB, run.ID, igdomain.WorkflowStep{RunID: run.ID, Index: 0, Action: steps[0].Action, Outcome: igdomain.WorkflowStepCanceled}); err != nil {
		t.Fatalf("別のテナントの CheckpointStep: %v", err)
	}
	stored := listSteps(t, f, f.TenantA, run.ID)
	if len(stored) != 2 {
		t.Fatalf("ListSteps = %+v", stored)
	}
	testing_roundtrip.AssertEqual(t, changed, stored[0])
	testing_roundtrip.AssertEqual(t, failed, stored[1])
	if retried, err := f.Runs.RetryRun(ctx, f.TenantA, run.ID); err != nil || retried {
		t.Fatalf("実行中の RetryRun = (%v, %v)、false のはず", retried, err)
	}
	if err := f.Runs.CompleteRun(ctx, f.TenantA, run.ID, igdomain.WorkflowRunPartiallyFailed, f.Now); err != nil {
		t.Fatalf("CompleteRun: %v", err)
	}
	if retried, err := f.Runs.RetryRun(ctx, f.TenantB, run.ID); err != nil || retried {
		t.Fatalf("別のテナントの RetryRun = (%v, %v)", retried, err)
	}
	if retried, err := f.Runs.RetryRun(ctx, f.TenantA, run.ID); err != nil || !retried {
		t.Fatalf("RetryRun = (%v, %v)、true のはず", retried, err)
	}
	if got := findRun(t, f, f.TenantA, run.ID); got == nil || got.Status != igdomain.WorkflowRunQueued || got.JobID != nil {
		t.Fatalf("再試行した実行 = %+v、ジョブのない待機のはず", got)
	}
	stored = listSteps(t, f, f.TenantA, run.ID)
	testing_roundtrip.AssertEqual(t, changed, stored[0])
	if stored[1].Outcome != igdomain.WorkflowStepPending || stored[1].ErrorCode != "" || stored[1].CompletedAt != nil {
		t.Fatalf("再試行した失敗のステップ = %+v、待機へ戻るはず", stored[1])
	}
}

// runJobInput は、ディスパッチャーと同じ重複排除のキーを持つ実行の Job の投入である。種類は Jobs が登録済みのものを使う。
func runJobInput(tenantID, runID string) jobsports.EnqueueInput {
	dedup := "lifecycle-workflow-run:" + runID
	return jobsports.EnqueueInput{TenantID: tenantID, Kind: jobsdomain.KindNoopEcho, Params: []byte(`{}`), DedupKey: &dedup}
}

// runJobs は、キューを読み戻して tenantID の実行の Job を返す。
func runJobs(t *testing.T, f WorkflowRunFixture, tenantID string) []*jobsdomain.Job {
	t.Helper()
	jobs, err := f.JobRepo.ListByTenantAndKinds(context.Background(), tenantID, []jobsdomain.JobKind{jobsdomain.KindNoopEcho}, 0)
	if err != nil {
		t.Fatalf("ListByTenantAndKinds: %v", err)
	}
	return jobs
}

// workflowRunAttachJob は、ジョブのない待機中の実行を発火の古い順に返し、Job の投入と関連付けを待機中の実行へ一度だけ行い、
// 別のテナントと待機でない実行には Job を作らないことを、キューと実行の両方を読み戻して確かめる。
//
//spec:covers REQ-IDGOVERNANCE-004, REQ-IDGOVERNANCE-011: ジョブのない待機中の実行を発火の古い順に返し、Job は待機中の実行へ一度だけ投入して関連付け、取り消した実行には投入しないこと。
func workflowRunAttachJob(t *testing.T, f WorkflowRunFixture) {
	t.Helper()
	ctx := context.Background()
	// 一覧はテナントをまたぐので、ほかの検査の実行より古い時刻に置く。
	base := f.Now.Add(-24 * time.Hour)
	var mine []string
	for i := range 3 {
		run, steps := newWorkflowRun(f, f.WorkflowID, f.UserIDs[i], base.Add(time.Duration(2-i)*time.Minute))
		saveRun(t, f, run, steps)
		mine = append(mine, run.ID)
	}
	slices.Reverse(mine)
	pending, err := f.Runs.ListUnenqueuedRuns(ctx, 1000)
	if err != nil {
		t.Fatalf("ListUnenqueuedRuns: %v", err)
	}
	var order []string
	for _, run := range pending {
		if slices.Contains(mine, run.ID) {
			order = append(order, run.ID)
		}
	}
	if !slices.Equal(order, mine) {
		t.Fatalf("ListUnenqueuedRuns の順 = %v、発火の古い順 %v のはず", order, mine)
	}
	if attached, err := f.Jobs.EnqueueRunJob(ctx, f.TenantB, mine[0], runJobInput(f.TenantB, mine[0]), f.Now); err != nil || attached {
		t.Fatalf("別のテナントの EnqueueRunJob = (%v, %v)", attached, err)
	}
	if jobs := runJobs(t, f, f.TenantB); len(jobs) != 0 {
		t.Fatalf("別のテナントの Job = %d 件、0 件のはず", len(jobs))
	}
	if attached, err := f.Jobs.EnqueueRunJob(ctx, f.TenantA, mine[0], runJobInput(f.TenantA, mine[0]), f.Now); err != nil || !attached {
		t.Fatalf("EnqueueRunJob = (%v, %v)、true のはず", attached, err)
	}
	if attached, err := f.Jobs.EnqueueRunJob(ctx, f.TenantA, mine[0], runJobInput(f.TenantA, mine[0]), f.Now); err != nil || attached {
		t.Fatalf("二度目の EnqueueRunJob = (%v, %v)、false のはず", attached, err)
	}
	jobs := runJobs(t, f, f.TenantA)
	if len(jobs) != 1 {
		t.Fatalf("Job = %d 件、関連付けた 1 件のはず", len(jobs))
	}
	if got := findRun(t, f, f.TenantA, mine[0]); got == nil || got.JobID == nil || *got.JobID != jobs[0].ID {
		t.Fatalf("ジョブを割り当てた実行 = %+v、Job %s のはず", got, jobs[0].ID)
	}
	if err := f.Runs.CompleteRun(ctx, f.TenantA, mine[1], igdomain.WorkflowRunCanceled, f.Now); err != nil {
		t.Fatalf("CompleteRun: %v", err)
	}
	if attached, err := f.Jobs.EnqueueRunJob(ctx, f.TenantA, mine[1], runJobInput(f.TenantA, mine[1]), f.Now); err != nil || attached {
		t.Fatalf("取り消した実行の EnqueueRunJob = (%v, %v)、false のはず", attached, err)
	}
	if jobs := runJobs(t, f, f.TenantA); len(jobs) != 1 {
		t.Fatalf("取り消した実行への投入の後の Job = %d 件、1 件のままのはず", len(jobs))
	}
	if got := findRun(t, f, f.TenantA, mine[1]); got == nil || got.JobID != nil {
		t.Fatalf("取り消した実行 = %+v、ジョブを持たないはず", got)
	}
	pending, err = f.Runs.ListUnenqueuedRuns(ctx, 1000)
	if err != nil {
		t.Fatalf("ListUnenqueuedRuns: %v", err)
	}
	for _, run := range pending {
		if run.ID == mine[0] || run.ID == mine[1] {
			t.Fatalf("割り当て済みか取り消した実行 %s が一覧に残る", run.ID)
		}
	}
}

// workflowRunCancelQueued は、取り消しが指定したワークフローの待機中の実行だけを取り消し、取り消した実行の ID と対象の
// 利用者を返すことを確かめる。ワークフローの無効化は返した実行ごとに取り消しのイベントを発行する。
//
//spec:covers REQ-IDGOVERNANCE-011: 取り消しは指定したテナントとワークフローの待機中の実行だけを取り消し、取り消した実行の ID と対象の利用者を返し、実行中とほかのワークフローの実行を残すこと。
func workflowRunCancelQueued(t *testing.T, f WorkflowRunFixture) {
	t.Helper()
	ctx := context.Background()
	queued, queuedSteps := newWorkflowRun(f, f.WorkflowID, f.UserIDs[0], f.Now)
	running, runningSteps := newWorkflowRun(f, f.WorkflowID, f.UserIDs[1], f.Now)
	other, otherSteps := newWorkflowRun(f, f.OtherWorkflowID, f.UserIDs[2], f.Now)
	for _, pair := range []struct {
		run   *igdomain.WorkflowRun
		steps []igdomain.WorkflowStep
	}{{queued, queuedSteps}, {running, runningSteps}, {other, otherSteps}} {
		saveRun(t, f, pair.run, pair.steps)
	}
	startRun(t, f, running.ID)
	if canceled, err := f.Runs.CancelQueuedByWorkflow(ctx, f.TenantB, f.WorkflowID, f.Now); err != nil || len(canceled) != 0 {
		t.Fatalf("別のテナントの CancelQueuedByWorkflow = (%+v, %v)", canceled, err)
	}
	canceled, err := f.Runs.CancelQueuedByWorkflow(ctx, f.TenantA, f.WorkflowID, f.Now)
	if err != nil || len(canceled) != 1 || canceled[0].ID != queued.ID || canceled[0].TargetUserID != queued.TargetUserID {
		t.Fatalf("CancelQueuedByWorkflow = (%+v, %v)、待機中の 1 件のはず", canceled, err)
	}
	for id, want := range map[string]igdomain.WorkflowRunStatus{queued.ID: igdomain.WorkflowRunCanceled, running.ID: igdomain.WorkflowRunRunning, other.ID: igdomain.WorkflowRunQueued} {
		if got := findRun(t, f, f.TenantA, id); got == nil || got.Status != want {
			t.Fatalf("取り消しの後の実行 %s = %+v、%s のはず", id, got, want)
		}
	}
}
