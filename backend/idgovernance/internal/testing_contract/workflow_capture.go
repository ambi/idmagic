package testing_contract

import (
	"context"
	"errors"
	"testing"
	"time"

	igdomain "github.com/ambi/idmagic/backend/idgovernance/internal/domain"
	igports "github.com/ambi/idmagic/backend/idgovernance/internal/ports"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/backend/idmanagement/user/ports"
	"github.com/ambi/idmagic/backend/shared/kernel"
)

// CaptureFixture の User は呼び出しごとに新しい保存済みの利用者で、WorkflowID は同じテナントの保存済みのワークフローである。
// Runs は Capture が書く実行の保存先、Users は Capture が書く利用者の保存先である。
type CaptureFixture struct {
	Capture    igports.UserWorkflowCapture
	Users      userports.UserRepository
	Runs       igports.LifecycleWorkflowRunRepository
	User       *userdomain.User
	WorkflowID string
	Now        time.Time
	NewID      func() string
}

// RunUserWorkflowCapture は、利用者の変更とワークフローの実行を同じ確定で保存する境界の約束を検査する。
func RunUserWorkflowCapture(t *testing.T, newFixture func(*testing.T) CaptureFixture) {
	t.Helper()
	for _, p := range []struct {
		name  string
		check func(*testing.T, CaptureFixture)
	}{
		{"利用者と実行の確定", captureCommitsTogether},
		{"変更の適用", captureAppliesChange},
		{"条件の拒否", captureRefusedChange},
		{"実行の保存の失敗", captureInvalidRun},
		{"再配信の収束", captureRedelivery},
	} {
		t.Run(p.name, func(t *testing.T) { p.check(t, newFixture(t)) })
	}
}

// plannedRun は同じ発火の実行を作る。発火元が同じなので、二度目の保存は既存の実行に収束する。
func plannedRun(f CaptureFixture) (*igdomain.WorkflowRun, []igdomain.WorkflowStep) {
	actions := []igdomain.WorkflowAction{{Kind: igdomain.WorkflowActionDisableUser}, {Kind: igdomain.WorkflowActionSendEmail, TemplateKey: "welcome"}}
	run := &igdomain.WorkflowRun{
		ID: f.NewID(), TenantID: f.User.TenantID, WorkflowID: f.WorkflowID, Revision: 1, SourceOccurrenceID: "occurrence-1", TargetUserID: f.User.ID,
		TriggerKind: igdomain.WorkflowTriggerUserCreated, Actions: actions, Status: igdomain.WorkflowRunQueued, TriggeredAt: f.Now,
	}
	steps := []igdomain.WorkflowStep{
		{RunID: run.ID, Index: 0, Action: actions[0], Outcome: igdomain.WorkflowStepPending},
		{RunID: run.ID, Index: 1, Action: actions[1], Outcome: igdomain.WorkflowStepPending},
	}
	return run, steps
}

func storedUsername(t *testing.T, f CaptureFixture) string {
	t.Helper()
	got, err := f.Users.FindBySub(context.Background(), f.User.ID)
	if err != nil || got == nil {
		t.Fatalf("FindBySub = (%+v, %v)", got, err)
	}
	return got.PreferredUsername
}

func capturedRun(t *testing.T, f CaptureFixture, runID string) *igdomain.WorkflowRun {
	t.Helper()
	got, err := f.Runs.FindRun(context.Background(), f.User.TenantID, runID)
	if err != nil {
		t.Fatalf("FindRun: %v", err)
	}
	return got
}

// captureCommitsTogether は、利用者の保存と、待機中の実行と待機のステップを一緒に確定することを確かめる。
//
//spec:covers REQ-IDGOVERNANCE-004, EX-IDGOVERNANCE-004-01: 利用者の変更と、ジョブのない待機中の実行と待機のステップを一緒に保存すること。
func captureCommitsTogether(t *testing.T, f CaptureFixture) {
	t.Helper()
	renamed := *f.User
	renamed.PreferredUsername = f.User.PreferredUsername + "-renamed"
	run, steps := plannedRun(f)
	if err := f.Capture.SaveUserAndRuns(context.Background(), &renamed, []*igdomain.WorkflowRun{run}, [][]igdomain.WorkflowStep{steps}); err != nil {
		t.Fatalf("SaveUserAndRuns: %v", err)
	}
	if got := storedUsername(t, f); got != renamed.PreferredUsername {
		t.Fatalf("確定の後の利用者名 = %q、%q のはず", got, renamed.PreferredUsername)
	}
	if got := capturedRun(t, f, run.ID); got == nil || got.Status != igdomain.WorkflowRunQueued || got.JobID != nil {
		t.Fatalf("確定した実行 = %+v、ジョブのない待機のはず", got)
	}
	persisted, err := f.Runs.ListSteps(context.Background(), f.User.TenantID, run.ID)
	if err != nil || len(persisted) != 2 || persisted[0].Outcome != igdomain.WorkflowStepPending || persisted[1].Outcome != igdomain.WorkflowStepPending {
		t.Fatalf("確定したステップ = (%+v, %v)、待機の 2 件のはず", persisted, err)
	}
}

// captureAppliesChange は、変更を最新の利用者に当てて保存し、保存した利用者を呼び出し側へ返すことを確かめる。
//
//spec:covers REQ-IDGOVERNANCE-004: 変更を渡した確定は、最新の利用者に変更を当てて実行と一緒に保存し、保存した利用者を呼び出し側の値へ返すこと。
func captureAppliesChange(t *testing.T, f CaptureFixture) {
	t.Helper()
	ctx := context.Background()
	run, steps := plannedRun(f)
	stale := *f.User
	stale.PreferredUsername = "stale-value"
	want := f.User.PreferredUsername + "-changed"
	if err := f.Capture.SaveUserAndRuns(ctx, &stale, []*igdomain.WorkflowRun{run}, [][]igdomain.WorkflowStep{steps}, func(current *userdomain.User) (bool, error) {
		current.PreferredUsername = want
		return true, nil
	}); err != nil {
		t.Fatalf("SaveUserAndRuns: %v", err)
	}
	if got := storedUsername(t, f); got != want {
		t.Fatalf("確定の後の利用者名 = %q、変更を当てた %q のはず", got, want)
	}
	if stale.PreferredUsername != want {
		t.Fatalf("呼び出し側の利用者名 = %q、保存した %q のはず", stale.PreferredUsername, want)
	}
	if got := capturedRun(t, f, run.ID); got == nil {
		t.Fatal("変更と一緒に保存した実行がない")
	}
}

// captureRefusedChange は、変更の条件が拒まれれば、利用者も実行も保存しないことを確かめる。
//
//spec:covers REQ-SYSTEM-037: 条件が一致しない利用者の変更は ErrPreconditionFailed を返し、利用者も派生する実行も保存しないこと。
func captureRefusedChange(t *testing.T, f CaptureFixture) {
	t.Helper()
	before := storedUsername(t, f)
	run, steps := plannedRun(f)
	renamed := *f.User
	renamed.PreferredUsername = "after"
	err := f.Capture.SaveUserAndRuns(context.Background(), &renamed, []*igdomain.WorkflowRun{run}, [][]igdomain.WorkflowStep{steps}, func(*userdomain.User) (bool, error) {
		return false, kernel.ErrPreconditionFailed
	})
	if !errors.Is(err, kernel.ErrPreconditionFailed) {
		t.Fatalf("拒まれた SaveUserAndRuns = %v、ErrPreconditionFailed のはず", err)
	}
	if got := capturedRun(t, f, run.ID); got != nil {
		t.Fatalf("拒まれた確定の実行が残る: %+v", got)
	}
	if got := storedUsername(t, f); got != before {
		t.Fatalf("拒まれた確定の後の利用者名 = %q、%q のままのはず", got, before)
	}
}

// captureInvalidRun は、実行を保存できなければ利用者の変更も残さないことを確かめる。
//
//spec:covers EX-IDGOVERNANCE-004-01: 実行の保存が失敗すれば、利用者の変更も残らないこと。
func captureInvalidRun(t *testing.T, f CaptureFixture) {
	t.Helper()
	before := storedUsername(t, f)
	run, steps := plannedRun(f)
	renamed := *f.User
	renamed.PreferredUsername = before + "-renamed"
	if err := f.Capture.SaveUserAndRuns(context.Background(), &renamed, []*igdomain.WorkflowRun{run}, [][]igdomain.WorkflowStep{steps[:1]}); err == nil {
		t.Fatal("アクションと数の合わないステップの確定を受け入れた")
	}
	if got := storedUsername(t, f); got != before {
		t.Fatalf("失敗した確定の後の利用者名 = %q、%q のままのはず", got, before)
	}
	if got := capturedRun(t, f, run.ID); got != nil {
		t.Fatalf("失敗した確定の実行が残る: %+v", got)
	}
}

// captureRedelivery は、同じ発火の再配信が既存の実行に収束し、実行とステップを増やさないことを確かめる。
//
//spec:covers EX-IDGOVERNANCE-004-01: 同じ発火の再配信は既存の実行に収束し、新しい実行とステップを作らないこと。
func captureRedelivery(t *testing.T, f CaptureFixture) {
	t.Helper()
	ctx := context.Background()
	first, firstSteps := plannedRun(f)
	if err := f.Capture.SaveUserAndRuns(ctx, f.User, []*igdomain.WorkflowRun{first}, [][]igdomain.WorkflowStep{firstSteps}); err != nil {
		t.Fatalf("SaveUserAndRuns: %v", err)
	}
	again, againSteps := plannedRun(f)
	if err := f.Capture.SaveUserAndRuns(ctx, f.User, []*igdomain.WorkflowRun{again}, [][]igdomain.WorkflowStep{againSteps}); err != nil {
		t.Fatalf("再配信の SaveUserAndRuns: %v", err)
	}
	if listed, err := f.Runs.ListRuns(ctx, f.User.TenantID, f.WorkflowID, 10); err != nil || len(listed) != 1 || listed[0].ID != first.ID {
		t.Fatalf("再配信の後の実行 = (%+v, %v)、最初の 1 件のはず", listed, err)
	}
	if persisted, err := f.Runs.ListSteps(ctx, f.User.TenantID, again.ID); err != nil || len(persisted) != 0 {
		t.Fatalf("再配信のステップ = (%+v, %v)、作らないはず", persisted, err)
	}
}
