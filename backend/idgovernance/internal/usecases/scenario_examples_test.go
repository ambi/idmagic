package usecases_test

// IdGovernance の実行系の具体例を、User の変更は IdManagement のユースケース、実行は jobs の
// Runner またはハンドラーを通して観測する。WorkflowRun とステップの状態は保存先から読み直す。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/authentication"

	"github.com/ambi/idmagic/backend/idmanagement"

	"github.com/ambi/idmagic/backend/application"
	appdomain "github.com/ambi/idmagic/backend/application/domain"
	appports "github.com/ambi/idmagic/backend/application/ports"
	igmemory "github.com/ambi/idmagic/backend/idgovernance/internal/db_memory"
	igdomain "github.com/ambi/idmagic/backend/idgovernance/internal/domain"
	igports "github.com/ambi/idmagic/backend/idgovernance/internal/ports"
	igusecases "github.com/ambi/idmagic/backend/idgovernance/internal/usecases"
	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/backend/idmanagement/group/domain"
	groupports "github.com/ambi/idmagic/backend/idmanagement/group/ports"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/backend/idmanagement/user/ports"
	jobsmodule "github.com/ambi/idmagic/backend/jobs"
	jobsdomain "github.com/ambi/idmagic/backend/jobs/domain"
	jobsports "github.com/ambi/idmagic/backend/jobs/ports"
	"github.com/ambi/idmagic/backend/shared/notification/email_memory"
	"github.com/ambi/idmagic/backend/shared/notification/template"
	"github.com/ambi/idmagic/backend/shared/security/testing_passwords"
	"github.com/ambi/idmagic/backend/shared/spec"
)

// eventLog は Runner の goroutine から発行されるイベントを集める。
type eventLog struct {
	mu     sync.Mutex
	events []spec.DomainEvent
}

func (l *eventLog) emit(event spec.DomainEvent) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, event)
	return nil
}

func (l *eventLog) count(eventType string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, event := range l.events {
		if event.EventType() == eventType {
			n++
		}
	}
	return n
}

func (l *eventLog) len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.events)
}

// hookedUsers は User の保存のあとに差し込みを呼ぶ。ステップの実行中に管理者の操作が
// 割り込む状況と、保存の回数を観測するために使う。
type hookedUsers struct {
	userports.UserRepository
	mu     sync.Mutex
	saves  int
	onSave func()
}

func (u *hookedUsers) Save(ctx context.Context, user *userdomain.User) error {
	if err := u.UserRepository.Save(ctx, user); err != nil {
		return err
	}
	u.mu.Lock()
	u.saves++
	hook := u.onSave
	u.onSave = nil
	u.mu.Unlock()
	if hook != nil {
		hook()
	}
	return nil
}

func (u *hookedUsers) saveCount() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.saves
}

// timingOutGroups は最初の AddMember だけを保存先のタイムアウトとして失敗させる。
type timingOutGroups struct {
	groupports.GroupRepository
	mu      sync.Mutex
	timeout bool
}

func (g *timingOutGroups) AddMember(ctx context.Context, member *groupdomain.GroupMember) (bool, error) {
	g.mu.Lock()
	timeout := g.timeout
	g.timeout = false
	g.mu.Unlock()
	if timeout {
		return false, context.DeadlineExceeded
	}
	return g.GroupRepository.AddMember(ctx, member)
}

type governanceFixture struct {
	ctx         context.Context
	now         time.Time
	workflows   *igmemory.LifecycleWorkflowRepository
	runs        *igmemory.LifecycleWorkflowRunRepository
	users       *hookedUsers
	groups      *timingOutGroups
	apps        appports.ApplicationRepository
	assignments appports.AssignmentRepository
	jobs        jobsports.JobRepository
	sender      *email_memory.NoopEmailSender
	events      *eventLog
	// lifecycle は disable_user と enable_user の手順が呼ぶ操作である。nil なら worker と同じく
	// IdManagement へのアダプターを使う。
	lifecycle igports.UserLifecycle
}

func newGovernanceFixture(t *testing.T) *governanceFixture {
	t.Helper()
	return &governanceFixture{
		ctx: workflowContext(), now: time.Date(2026, 9, 22, 0, 0, 0, 0, time.UTC),
		workflows: igmemory.NewLifecycleWorkflowRepository(), runs: igmemory.NewLifecycleWorkflowRunRepository(),
		users:       &hookedUsers{UserRepository: idmanagement.NewMemoryModule().UserRepo},
		groups:      &timingOutGroups{GroupRepository: idmanagement.NewMemoryModule().GroupRepo},
		apps:        application.NewMemoryModule().Repo,
		assignments: application.NewMemoryModule().AssignmentRepo,
		jobs:        jobsmodule.NewJobRepository(), sender: &email_memory.NoopEmailSender{}, events: &eventLog{},
	}
}

func (f *governanceFixture) workflowDeps() igusecases.LifecycleWorkflowDeps {
	return igusecases.LifecycleWorkflowDeps{Repo: f.workflows, RunRepo: f.runs, GroupRepo: f.groups, ApplicationRepo: f.apps, Emit: f.events.emit}
}

func (f *governanceFixture) adminUsers() idmanagement.AdminUsers {
	return idmanagement.Module{
		UserRepo: f.users,
		UserMutationCommitter: igusecases.UserMutationCommitter{
			WorkflowRepo: f.workflows, RunRepo: f.runs, UserRepo: f.users,
			Capture: &igmemory.UserWorkflowCapture{Users: f.users.UserRepository, Runs: f.runs},
		},
	}.AdminUsers(idmanagement.LifecycleDeps{
		ValidateInitialPassword: authentication.ValidateInitialPassword, UserCredentials: authentication.Module{}.UserCredentials(), PasswordHasher: testing_passwords.NewHasher(), PasswordHistoryRepo: authentication.NewMemoryModule(nil).PasswordHistoryRepo,
	}, nil, ignoreRevocation{})
}

// executor は worker が組み立てるのと同じ依存を渡す。
func (f *governanceFixture) executor() igusecases.LifecycleWorkflowExecutorDeps {
	return igusecases.LifecycleWorkflowExecutorDeps{
		RunRepo: f.runs, WorkflowRepo: f.workflows, UserRepo: f.users, GroupRepo: f.groups,
		ApplicationRepo: f.apps, AssignmentRepo: f.assignments,
		ApplicationAssignments: desiredStateAssignments(f.apps, f.assignments, f.users, f.groups, f.events.emit),
		UserLifecycle:          f.userLifecycle(),
		GroupMembership:        idmanagement.Module{UserRepo: f.users, GroupRepo: f.groups}.GroupMembershipCommands(f.events.emit, "lifecycle-workflow"),
		UserRequiredActions:    idmanagement.Module{UserRepo: f.users}.UserLifecycleCommands(idmanagement.LifecycleDeps{}, f.events.emit, ignoreRevocation{}, "lifecycle-workflow"),
		Notifier:               &template.Notifier{Sender: f.sender, SystemDefaultLocale: "en"},
		Emit:                   f.events.emit,
	}
}

func (f *governanceFixture) userLifecycle() igports.UserLifecycle {
	if f.lifecycle != nil {
		return f.lifecycle
	}
	return idmanagement.Module{UserRepo: f.users}.UserLifecycleCommands(idmanagement.LifecycleDeps{}, f.events.emit, ignoreRevocation{}, "lifecycle-workflow")
}

// recordingUserLifecycle は手順が呼んだ User の操作を記録し、User を変えない。
type recordingUserLifecycle struct {
	calls []string
}

func (r *recordingUserLifecycle) SetUserDisabled(_ context.Context, tenantID, userID string, disabled bool, _ time.Time) (bool, error) {
	r.calls = append(r.calls, fmt.Sprintf("%s/%s disabled=%v", tenantID, userID, disabled))
	return true, nil
}

// desiredStateAssignments は worker と同じく Application の Module から割り当て操作を組み立てる。
func desiredStateAssignments(apps appports.ApplicationRepository, assignments appports.AssignmentRepository, users userports.UserRepository, groups groupports.GroupRepository, emit func(spec.DomainEvent) error) igports.ApplicationAssignments {
	return application.Module{Repo: apps, AssignmentRepo: assignments}.DesiredStateAssignments(users, groups, func(event spec.DomainEvent) {
		if emit != nil {
			_ = emit(event)
		}
	}, "lifecycle-workflow")
}

func (f *governanceFixture) seedGroup(t *testing.T, tenantID, id string) {
	t.Helper()
	if err := f.groups.Save(f.ctx, &groupdomain.Group{ID: id, TenantID: tenantID, Name: id, MembershipType: groupdomain.GroupMembershipManual, CreatedAt: f.now, UpdatedAt: f.now}); err != nil {
		t.Fatal(err)
	}
}

func (f *governanceFixture) seedApplication(t *testing.T, id string) {
	t.Helper()
	if err := f.apps.Save(f.ctx, &appdomain.Application{TenantID: "tenant-a", ID: id, Name: id, Kind: appdomain.ApplicationWeblink, Status: appdomain.ApplicationActive, CreatedAt: f.now, UpdatedAt: f.now}); err != nil {
		t.Fatal(err)
	}
}

func (f *governanceFixture) enabledWorkflow(t *testing.T, trigger igdomain.WorkflowTrigger, actions ...igdomain.WorkflowAction) *igdomain.LifecycleWorkflow {
	t.Helper()
	workflow, err := igusecases.CreateLifecycleWorkflow(f.ctx, f.workflowDeps(), igusecases.CreateLifecycleWorkflowInput{Name: "workflow-" + string(trigger.Kind), Trigger: trigger, Actions: actions, Now: f.now})
	if err != nil {
		t.Fatal(err)
	}
	if workflow, err = igusecases.EnableLifecycleWorkflow(f.ctx, f.workflowDeps(), workflow.ID, workflow.CurrentRevision, "admin", f.now); err != nil {
		t.Fatal(err)
	}
	return workflow
}

func (f *governanceFixture) createUser(t *testing.T, username string) *userdomain.User {
	t.Helper()
	user, err := f.adminUsers().CreateUser(f.ctx, idmanagement.CreateUserInput{ActorUserID: "admin", PreferredUsername: username, Password: "initial-password-9182", Now: f.now})
	if err != nil {
		t.Fatal(err)
	}
	return user
}

func (f *governanceFixture) setDepartment(t *testing.T, userID, department string) {
	t.Helper()
	attributes := map[string]userdomain.AttributeValue{"department": {Type: idmdomain.AttributeTypeString, String: &department}}
	if _, err := f.adminUsers().UpdateUser(f.ctx, idmanagement.UpdateUserInput{Sub: userID, Attributes: &attributes, Now: f.now}); err != nil {
		t.Fatal(err)
	}
}

func (f *governanceFixture) runsOf(t *testing.T, workflowID string) []*igdomain.WorkflowRun {
	t.Helper()
	runs, err := f.runs.ListRuns(f.ctx, "tenant-a", workflowID, 0)
	if err != nil {
		t.Fatal(err)
	}
	return runs
}

func (f *governanceFixture) outcomes(t *testing.T, runID string) []igdomain.WorkflowStepOutcome {
	t.Helper()
	steps, err := f.runs.ListSteps(f.ctx, "tenant-a", runID)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]igdomain.WorkflowStepOutcome, len(steps))
	for i, step := range steps {
		out[i] = step.Outcome
	}
	return out
}

// runWorker は dispatcher で Job を投入し、worker と同じ Runner に、その Job が終わるまで
// 実行させる。バックオフは再試行を待たずに観測できるよう短くする。
// dispatch は、runs から未投入の実行を一覧し、f.jobs へ Job を投入して関連付ける。
func (f *governanceFixture) dispatch(runs igports.LifecycleWorkflowRunRepository) error {
	return igusecases.DispatchQueuedLifecycleWorkflowRuns(f.ctx, igusecases.LifecycleWorkflowDispatcherDeps{RunRepo: runs, Jobs: testRunJobQueue(f.runs, f.jobs)}, 10, f.now)
}

func (f *governanceFixture) runWorker(t *testing.T, run *igdomain.WorkflowRun) *jobsdomain.Job {
	t.Helper()
	if err := f.dispatch(f.runs); err != nil {
		t.Fatal(err)
	}
	stored, err := f.runs.FindRun(f.ctx, "tenant-a", run.ID)
	if err != nil || stored.JobID == nil {
		t.Fatalf("run job attachment = %+v, %v", stored, err)
	}
	handlers := jobsmodule.NewHandlerRegistry()
	handlers.Register(igusecases.LifecycleWorkflowRunJobKind, igusecases.LifecycleWorkflowRunHandler(f.executor()))
	runner := jobsmodule.NewRunner(
		jobsmodule.RunnerConfig{WorkerID: "worker-1", Lane: jobsdomain.LaneDefault, PollInterval: 2 * time.Millisecond, LeaseDuration: time.Minute, BackoffBase: time.Millisecond, BackoffCap: time.Millisecond},
		jobsmodule.RunnerDeps{Repo: f.jobs, Handlers: handlers},
	)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runner.Run(ctx) }()
	var job *jobsdomain.Job
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		if job, err = f.jobs.Get(context.Background(), *stored.JobID); err != nil || jobFinished(job) {
			break
		}
	}
	cancel()
	<-done
	if err != nil || !jobFinished(job) {
		t.Fatalf("job = %+v, %v; want it to finish", job, err)
	}
	return job
}

//spec:covers REQ-IDGOVERNANCE-003, REQ-IDGOVERNANCE-005, REQ-IDMANAGEMENT-047: 必須操作は所有者のコマンドを通り、付与と解除のイベントを各一回発行する。未接続の手順は失敗し、直接保存へ迂回しない。
func TestLifecycleWorkflowRequiredActionsUseOwnerCommands(t *testing.T) {
	for _, wired := range []bool{false, true} {
		t.Run(fmt.Sprintf("wired=%v", wired), func(t *testing.T) {
			f := newGovernanceFixture(t)
			set := igdomain.WorkflowAction{Kind: igdomain.WorkflowActionSetRequiredAction, RequiredAction: idmdomain.RequiredActionUpdatePassword}
			clearAction := igdomain.WorkflowAction{Kind: igdomain.WorkflowActionClearRequiredAction, RequiredAction: idmdomain.RequiredActionUpdatePassword}
			workflow := f.enabledWorkflow(t, igdomain.WorkflowTrigger{Kind: igdomain.WorkflowTriggerUserCreated}, set, set, clearAction, clearAction)
			user := f.createUser(t, "alice")
			run := onlyRun(t, f.runsOf(t, workflow.ID))
			deps := f.executor()
			if !wired {
				deps.UserRequiredActions = nil
			}
			params, err := json.Marshal(map[string]string{"run_id": run.ID})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := igusecases.LifecycleWorkflowRunHandler(deps)(f.ctx, &jobsdomain.Job{TenantID: "tenant-a", Params: params, Attempts: 1, MaxAttempts: 1}); err != nil {
				t.Fatal(err)
			}
			want := []igdomain.WorkflowStepOutcome{igdomain.WorkflowStepFailed, igdomain.WorkflowStepFailed, igdomain.WorkflowStepNoop, igdomain.WorkflowStepNoop}
			count := 0
			if wired {
				want = []igdomain.WorkflowStepOutcome{igdomain.WorkflowStepChanged, igdomain.WorkflowStepNoop, igdomain.WorkflowStepChanged, igdomain.WorkflowStepNoop}
				count = 1
			}
			if got := f.outcomes(t, run.ID); !slices.Equal(got, want) {
				t.Fatalf("outcomes = %v, want %v", got, want)
			}
			if f.events.count("UserRequiredActionSet") != count || f.events.count("UserRequiredActionCleared") != count {
				t.Fatalf("required action event counts = %d/%d", f.events.count("UserRequiredActionSet"), f.events.count("UserRequiredActionCleared"))
			}
			stored, err := f.users.FindBySub(f.ctx, user.ID)
			if err != nil || len(stored.Lifecycle.RequiredActions) != 0 {
				t.Fatalf("user = %+v, %v", stored, err)
			}
			if runs := f.runsOf(t, workflow.ID); len(runs) != 1 {
				t.Fatalf("workflow recursively triggered: %d runs", len(runs))
			}
		})
	}
}

func onlyRun(t *testing.T, runs []*igdomain.WorkflowRun) *igdomain.WorkflowRun {
	t.Helper()
	if len(runs) != 1 {
		t.Fatalf("runs = %d, want exactly one", len(runs))
	}
	return runs[0]
}

//spec:covers EX-IDGOVERNANCE-003-01: department の変更が changed_fields=["department"] を保持する WorkflowRun を作り、worker の実行で add_group_member と assign_application が changed、WorkflowRun が succeeded になり、LifecycleWorkflowRunSucceeded が発行され、メンバーシップと割り当てが実際に作られることを固定する。
func TestDepartmentChangeRunsTheWorkflowToItsDeclaredEffects(t *testing.T) {
	f := newGovernanceFixture(t)
	f.seedGroup(t, "tenant-a", "engineering")
	f.seedApplication(t, "engineering-portal")
	alice := f.createUser(t, "alice")
	f.setDepartment(t, alice.ID, "Sales")
	workflow := f.enabledWorkflow(t,
		igdomain.WorkflowTrigger{Kind: igdomain.WorkflowTriggerUserAttributesChanged, WatchedAttributes: []string{"department"}},
		igdomain.WorkflowAction{Kind: igdomain.WorkflowActionAddGroupMember, GroupID: "engineering"},
		igdomain.WorkflowAction{Kind: igdomain.WorkflowActionAssignApplication, ApplicationID: "engineering-portal"},
	)

	f.setDepartment(t, alice.ID, "Engineering")
	run := onlyRun(t, f.runsOf(t, workflow.ID))
	if !slices.Equal(run.ChangedFields, []string{"department"}) {
		t.Fatalf("changed_fields = %v, want [department]", run.ChangedFields)
	}
	f.runWorker(t, run)

	if got := f.outcomes(t, run.ID); !slices.Equal(got, []igdomain.WorkflowStepOutcome{igdomain.WorkflowStepChanged, igdomain.WorkflowStepChanged}) {
		t.Fatalf("step outcomes = %v, want [changed changed]", got)
	}
	if stored, err := f.runs.FindRun(f.ctx, "tenant-a", run.ID); err != nil || stored.Status != igdomain.WorkflowRunSucceeded {
		t.Fatalf("run = %+v, %v; want succeeded", stored, err)
	}
	if n := f.events.count("LifecycleWorkflowRunSucceeded"); n != 1 {
		t.Fatalf("LifecycleWorkflowRunSucceeded emitted %d times, want 1", n)
	}
	if members, err := f.groups.ListMembersByGroup(f.ctx, "tenant-a", "engineering"); err != nil || len(members) != 1 || members[0].UserID != alice.ID {
		t.Fatalf("members = %+v, %v", members, err)
	}
	if assigned, err := f.assignments.ListBySubjects(f.ctx, "tenant-a", []appports.SubjectRef{{Type: appdomain.AssignmentSubjectUser, ID: alice.ID}}); err != nil || len(assigned) != 1 {
		t.Fatalf("assignments = %+v, %v", assigned, err)
	}
}

//spec:covers EX-IDGOVERNANCE-004-01: 一致する User の変更が、重複排除キーの各要素を持つ queued の WorkflowRun と pending のステップを捕捉し、同じ発火事象の再配信は既存の WorkflowRun に収束してステップを増やさず、dispatcher が投入した lifecycle_workflow_run の Job が WorkflowRun に関連付けられることを固定する。同一トランザクションであることは db_postgres のテストが観測する。
func TestUserMutationCapturesARunThatConvergesOnRedeliveryAndGetsAJob(t *testing.T) {
	f := newGovernanceFixture(t)
	workflow := f.enabledWorkflow(t, igdomain.WorkflowTrigger{Kind: igdomain.WorkflowTriggerUserCreated},
		igdomain.WorkflowAction{Kind: igdomain.WorkflowActionDisableUser},
		igdomain.WorkflowAction{Kind: igdomain.WorkflowActionSendEmail, TemplateKey: "welcome"},
	)
	alice := f.createUser(t, "alice")

	run := onlyRun(t, f.runsOf(t, workflow.ID))
	if run.Status != igdomain.WorkflowRunQueued || run.JobID != nil || run.TenantID != "tenant-a" || run.WorkflowID != workflow.ID || run.Revision != 1 || run.SourceOccurrenceID == "" || run.TargetUserID != alice.ID {
		t.Fatalf("captured run = %+v, want a queued run carrying the whole dedup key", run)
	}
	if got := f.outcomes(t, run.ID); !slices.Equal(got, []igdomain.WorkflowStepOutcome{igdomain.WorkflowStepPending, igdomain.WorkflowStepPending}) {
		t.Fatalf("steps = %v, want two pending steps", got)
	}

	redelivered := *run
	redelivered.ID = "redelivered-run"
	created, err := f.runs.SaveRun(f.ctx, &redelivered, []igdomain.WorkflowStep{
		{RunID: redelivered.ID, Index: 0, Action: run.Actions[0], Outcome: igdomain.WorkflowStepPending},
		{RunID: redelivered.ID, Index: 1, Action: run.Actions[1], Outcome: igdomain.WorkflowStepPending},
	})
	if err != nil || created {
		t.Fatalf("redelivery SaveRun = %v, %v; want it to converge on the existing run", created, err)
	}
	onlyRun(t, f.runsOf(t, workflow.ID))
	if steps, err := f.runs.ListSteps(f.ctx, "tenant-a", redelivered.ID); err != nil || len(steps) != 0 {
		t.Fatalf("redelivered steps = %d, %v; want none", len(steps), err)
	}

	if err := igusecases.DispatchQueuedLifecycleWorkflowRuns(f.ctx, igusecases.LifecycleWorkflowDispatcherDeps{RunRepo: f.runs, Jobs: testRunJobQueue(f.runs, f.jobs)}, 10, f.now); err != nil {
		t.Fatal(err)
	}
	stored, err := f.runs.FindRun(f.ctx, "tenant-a", run.ID)
	if err != nil || stored.JobID == nil {
		t.Fatalf("run after dispatch = %+v, %v", stored, err)
	}
	if job, err := f.jobs.Get(f.ctx, *stored.JobID); err != nil || job.Kind != igusecases.LifecycleWorkflowRunJobKind {
		t.Fatalf("attached job = %+v, %v", job, err)
	}
}

//spec:covers EX-IDGOVERNANCE-004-02: 捕捉した WorkflowRun の投入が一時的に失敗すると job_id 未設定の queued のまま残り、定期ディスパッチャーの再走査が Job を関連付け、重ねて走査しても Job が 1 件のままであることを固定する。
func TestTransientEnqueueFailureLeavesTheRunForTheDispatcher(t *testing.T) {
	f := newGovernanceFixture(t)
	workflow := f.enabledWorkflow(t, igdomain.WorkflowTrigger{Kind: igdomain.WorkflowTriggerUserCreated}, igdomain.WorkflowAction{Kind: igdomain.WorkflowActionDisableUser})
	f.createUser(t, "alice")
	run := onlyRun(t, f.runsOf(t, workflow.ID))

	failing := &failOnceJobRepository{JobRepository: f.jobs, fail: true}
	if err := igusecases.DispatchQueuedLifecycleWorkflowRuns(f.ctx, igusecases.LifecycleWorkflowDispatcherDeps{RunRepo: f.runs, Jobs: testRunJobQueue(f.runs, failing)}, 10, f.now); err == nil {
		t.Fatal("the failed enqueue must surface")
	}
	if stored, err := f.runs.FindRun(f.ctx, "tenant-a", run.ID); err != nil || stored.Status != igdomain.WorkflowRunQueued || stored.JobID != nil {
		t.Fatalf("run after the failed enqueue = %+v, %v; want queued without job_id", stored, err)
	}
	for range 2 {
		if err := igusecases.DispatchQueuedLifecycleWorkflowRuns(f.ctx, igusecases.LifecycleWorkflowDispatcherDeps{RunRepo: f.runs, Jobs: testRunJobQueue(f.runs, failing)}, 10, f.now); err != nil {
			t.Fatal(err)
		}
	}
	stored, err := f.runs.FindRun(f.ctx, "tenant-a", run.ID)
	if err != nil || stored.JobID == nil {
		t.Fatalf("run after the rescan = %+v, %v", stored, err)
	}
	jobs, err := f.jobs.ListByTenantAndKinds(f.ctx, "tenant-a", []jobsdomain.JobKind{igusecases.LifecycleWorkflowRunJobKind}, 0)
	if err != nil || len(jobs) != 1 || jobs[0].ID != *stored.JobID {
		t.Fatalf("jobs = %d, %v; want only the attached job", len(jobs), err)
	}
}

// cancelAfterListing は、未投入の実行を一覧した直後、ディスパッチャーが Job を投入する前に cancel を確定させる。
type cancelAfterListing struct {
	igports.LifecycleWorkflowRunRepository
	cancel func()
}

func (c cancelAfterListing) ListUnenqueuedRuns(ctx context.Context, limit int) ([]*igdomain.WorkflowRun, error) {
	runs, err := c.LifecycleWorkflowRunRepository.ListUnenqueuedRuns(ctx, limit)
	c.cancel()
	return runs, err
}

//spec:covers EX-IDGOVERNANCE-004-03: ディスパッチャーが走査した後、Job の投入より先に無効化で WorkflowRun が canceled になると、lifecycle_workflow_run の Job はキューに作られず、WorkflowRun は job_id のない canceled のまま残ることを、一覧と投入の間に取り消しを確定させて固定する。
func TestARunCanceledAfterTheScanGetsNoJob(t *testing.T) {
	f := newGovernanceFixture(t)
	workflow := f.enabledWorkflow(t, igdomain.WorkflowTrigger{Kind: igdomain.WorkflowTriggerUserCreated}, igdomain.WorkflowAction{Kind: igdomain.WorkflowActionDisableUser})
	f.createUser(t, "alice")
	run := onlyRun(t, f.runsOf(t, workflow.ID))

	racing := cancelAfterListing{LifecycleWorkflowRunRepository: f.runs, cancel: func() {
		if _, err := igusecases.DisableLifecycleWorkflow(f.ctx, f.workflowDeps(), workflow.ID, workflow.CurrentRevision, "admin", f.now); err != nil {
			t.Errorf("disable: %v", err)
		}
	}}
	if err := f.dispatch(racing); err != nil {
		t.Fatal(err)
	}

	jobs, err := f.jobs.ListByTenantAndKinds(f.ctx, "tenant-a", []jobsdomain.JobKind{igusecases.LifecycleWorkflowRunJobKind}, 0)
	if err != nil || len(jobs) != 0 {
		t.Fatalf("jobs = %d, %v; want none for a run canceled before the enqueue", len(jobs), err)
	}
	if stored, err := f.runs.FindRun(f.ctx, "tenant-a", run.ID); err != nil || stored.Status != igdomain.WorkflowRunCanceled || stored.JobID != nil {
		t.Fatalf("run = %+v, %v; want canceled without job_id", stored, err)
	}
}

//spec:covers EX-IDGOVERNANCE-006-01: department に同じ値を指定した更新は WorkflowRun を作らず、異なる値への更新なら作ることを対照として固定する。動的グループの拒否は handlers_http のテストが観測する。
func TestUnchangedAttributeValueDoesNotTriggerTheWorkflow(t *testing.T) {
	f := newGovernanceFixture(t)
	alice := f.createUser(t, "alice")
	f.setDepartment(t, alice.ID, "Engineering")
	workflow := f.enabledWorkflow(t, igdomain.WorkflowTrigger{Kind: igdomain.WorkflowTriggerUserAttributesChanged, WatchedAttributes: []string{"department"}}, igdomain.WorkflowAction{Kind: igdomain.WorkflowActionDisableUser})

	f.setDepartment(t, alice.ID, "Engineering")
	if runs := f.runsOf(t, workflow.ID); len(runs) != 0 {
		t.Fatalf("runs = %d, want none for an unchanged value", len(runs))
	}
	f.setDepartment(t, alice.ID, "Sales")
	onlyRun(t, f.runsOf(t, workflow.ID))
}

//spec:covers EX-IDGOVERNANCE-008-01: 退職を表す属性の変化で作られた WorkflowRun は、検証済みメールアドレスが無くても disable_user と remove_group_member を changed にして実際にアクセスを剥奪し、send_email はブロックされた失敗、WorkflowRun は partially_failed になり、LifecycleWorkflowRunPartiallyFailed と LifecycleWorkflowStepFailed が発行されることを固定する。
func TestLeaverWorkflowRevokesAccessEvenWhenTheNotificationIsBlocked(t *testing.T) {
	f := newGovernanceFixture(t)
	f.seedGroup(t, "tenant-a", "payroll")
	alice := f.createUser(t, "alice")
	if ok, err := f.groups.AddMember(f.ctx, &groupdomain.GroupMember{GroupID: "payroll", UserID: alice.ID, CreatedAt: f.now}); err != nil || !ok {
		t.Fatalf("seed membership = %v, %v", ok, err)
	}
	// 退職は属性の変化で表す。User を Active のまま残す状態の変化はないので、状態の変化を契機にすると
	// disable_user が止める User がいない。
	workflow := f.enabledWorkflow(t,
		igdomain.WorkflowTrigger{Kind: igdomain.WorkflowTriggerUserAttributesChanged, WatchedAttributes: []string{"department"}},
		igdomain.WorkflowAction{Kind: igdomain.WorkflowActionDisableUser},
		igdomain.WorkflowAction{Kind: igdomain.WorkflowActionRemoveGroupMember, GroupID: "payroll"},
		igdomain.WorkflowAction{Kind: igdomain.WorkflowActionSendEmail, TemplateKey: "farewell"},
	)

	f.setDepartment(t, alice.ID, "Leavers")
	run := onlyRun(t, f.runsOf(t, workflow.ID))
	f.runWorker(t, run)

	if got := f.outcomes(t, run.ID); !slices.Equal(got, []igdomain.WorkflowStepOutcome{igdomain.WorkflowStepChanged, igdomain.WorkflowStepChanged, igdomain.WorkflowStepFailed}) {
		t.Fatalf("step outcomes = %v, want [changed changed failed]", got)
	}
	steps, err := f.runs.ListSteps(f.ctx, "tenant-a", run.ID)
	if err != nil || steps[2].ErrorCode != "notification_unavailable" {
		t.Fatalf("send_email step = %+v, %v; want the blocked notification_unavailable failure", steps, err)
	}
	if stored, err := f.runs.FindRun(f.ctx, "tenant-a", run.ID); err != nil || stored.Status != igdomain.WorkflowRunPartiallyFailed {
		t.Fatalf("run = %+v, %v; want partially_failed", stored, err)
	}
	if f.events.count("LifecycleWorkflowRunPartiallyFailed") != 1 || f.events.count("LifecycleWorkflowStepFailed") == 0 {
		t.Fatalf("events: partially_failed=%d step_failed=%d", f.events.count("LifecycleWorkflowRunPartiallyFailed"), f.events.count("LifecycleWorkflowStepFailed"))
	}
	if user, err := f.users.FindBySub(f.ctx, alice.ID); err != nil || user.Lifecycle.Status != idmdomain.UserStatusDisabled {
		t.Fatalf("user = %+v, %v; want disabled", user, err)
	}
	if members, err := f.groups.ListMembersByGroup(f.ctx, "tenant-a", "payroll"); err != nil || len(members) != 0 {
		t.Fatalf("members = %+v, %v; want the membership removed", members, err)
	}
	if len(f.sender.Sent) != 0 {
		t.Fatalf("sent = %d, want no email", len(f.sender.Sent))
	}
}

// 試行が残っている間は、失敗したステップがあっても WorkflowRun を終端にせず Jobs へエラーを返す。
func TestFailedStepKeepsTheRunRunningWhileAttemptsRemain(t *testing.T) {
	f := newGovernanceFixture(t)
	f.seedGroup(t, "tenant-a", "engineering")
	f.groups.timeout = true
	workflow := f.enabledWorkflow(t, igdomain.WorkflowTrigger{Kind: igdomain.WorkflowTriggerUserCreated}, igdomain.WorkflowAction{Kind: igdomain.WorkflowActionAddGroupMember, GroupID: "engineering"})
	f.createUser(t, "alice")
	run := onlyRun(t, f.runsOf(t, workflow.ID))
	params, err := json.Marshal(map[string]string{"run_id": run.ID})
	if err != nil {
		t.Fatal(err)
	}
	handler := igusecases.LifecycleWorkflowRunHandler(f.executor())
	if _, err := handler(f.ctx, &jobsdomain.Job{TenantID: "tenant-a", Params: params, Attempts: 1, MaxAttempts: 3}); err == nil {
		t.Fatal("a failed step on a non-final attempt must be returned to Jobs for retry")
	}
	if stored, err := f.runs.FindRun(f.ctx, "tenant-a", run.ID); err != nil || stored.Status != igdomain.WorkflowRunRunning {
		t.Fatalf("run = %+v, %v; want it still running", stored, err)
	}
	if f.events.count("LifecycleWorkflowRunFailed") != 0 {
		t.Fatal("the run must not report a terminal failure while attempts remain")
	}
}

//spec:covers EX-IDGOVERNANCE-009-01: 1 回目の試行で保存先がタイムアウトすると Jobs がバックオフ後に同じ Job を再試行し、再試行は changed のステップを再実行せず failed のステップだけを実行して、WorkflowRun の詳細が succeeded になることを固定する。
func TestTransientTimeoutIsRetriedWithoutRepeatingCompletedSteps(t *testing.T) {
	f := newGovernanceFixture(t)
	f.seedGroup(t, "tenant-a", "engineering")
	workflow := f.enabledWorkflow(t, igdomain.WorkflowTrigger{Kind: igdomain.WorkflowTriggerUserCreated},
		igdomain.WorkflowAction{Kind: igdomain.WorkflowActionDisableUser},
		igdomain.WorkflowAction{Kind: igdomain.WorkflowActionAddGroupMember, GroupID: "engineering"},
	)
	alice := f.createUser(t, "alice")
	run := onlyRun(t, f.runsOf(t, workflow.ID))
	f.groups.timeout = true
	savesBefore := f.users.saveCount()

	job := f.runWorker(t, run)

	if job.Status != jobsdomain.StatusSucceeded || job.Attempts != 2 {
		t.Fatalf("job status=%s attempts=%d, want succeeded on the second attempt", job.Status, job.Attempts)
	}
	if saves := f.users.saveCount() - savesBefore; saves != 1 {
		t.Fatalf("disable_user saved the user %d times, want once (the retry must skip the changed step)", saves)
	}
	view, err := igusecases.GetLifecycleWorkflowRun(f.ctx, f.workflowDeps(), run.ID)
	if err != nil || view.Run.Status != igdomain.WorkflowRunSucceeded {
		t.Fatalf("run detail = %+v, %v; want succeeded", view, err)
	}
	if got := f.outcomes(t, run.ID); !slices.Equal(got, []igdomain.WorkflowStepOutcome{igdomain.WorkflowStepChanged, igdomain.WorkflowStepChanged}) {
		t.Fatalf("step outcomes = %v", got)
	}
	if f.events.count("LifecycleWorkflowRunStarted") != 1 || f.events.count("LifecycleWorkflowStepFailed") != 1 || f.events.count("LifecycleWorkflowRunSucceeded") != 1 {
		t.Fatalf("events started=%d step_failed=%d succeeded=%d", f.events.count("LifecycleWorkflowRunStarted"), f.events.count("LifecycleWorkflowStepFailed"), f.events.count("LifecycleWorkflowRunSucceeded"))
	}
	if members, err := f.groups.ListMembersByGroup(f.ctx, "tenant-a", "engineering"); err != nil || len(members) != 1 || members[0].UserID != alice.ID {
		t.Fatalf("members = %+v, %v", members, err)
	}
}

//spec:covers EX-IDGOVERNANCE-010-01: 同じ対象ユーザーの後続の WorkflowRun は先行が終端になるまでアクションを始めず、各アクションの直前にリソースを同一テナントで再取得し、削除済みのグループと別テナントにしか無いグループを参照するステップは、識別子を含まないエラーコードと failed をチェックポイントに記録し、別テナントのグループには触れないことを固定する。
func TestRunsOfOneUserAreSerializedAndRevalidatedBeforeEachAction(t *testing.T) {
	f := newGovernanceFixture(t)
	f.seedGroup(t, "tenant-a", "first")
	f.seedGroup(t, "tenant-a", "doomed")
	f.seedGroup(t, "tenant-b", "foreign")
	alice := f.createUser(t, "alice")
	queue := func(id string, at time.Time, groups ...string) *igdomain.WorkflowRun {
		actions := []igdomain.WorkflowAction{}
		steps := []igdomain.WorkflowStep{}
		for i, group := range groups {
			action := igdomain.WorkflowAction{Kind: igdomain.WorkflowActionAddGroupMember, GroupID: group}
			actions = append(actions, action)
			steps = append(steps, igdomain.WorkflowStep{RunID: id, Index: i, Action: action, Outcome: igdomain.WorkflowStepPending})
		}
		run := &igdomain.WorkflowRun{ID: id, TenantID: "tenant-a", WorkflowID: "workflow-" + id, Revision: 1, SourceOccurrenceID: "occurrence-" + id, TargetUserID: alice.ID, TriggerKind: igdomain.WorkflowTriggerUserCreated, Actions: actions, Status: igdomain.WorkflowRunQueued, TriggeredAt: at}
		if created, err := f.runs.SaveRun(f.ctx, run, steps); err != nil || !created {
			t.Fatalf("SaveRun = %v, %v", created, err)
		}
		return run
	}
	earlier := queue("earlier", f.now, "first")
	later := queue("later", f.now.Add(time.Second), "doomed", "foreign")
	// WorkflowRepo を渡さないのは、この 2 件がワークフローの定義を持たない保存済みの実行だからである。
	executor := f.executor()
	executor.WorkflowRepo = nil
	handler := igusecases.LifecycleWorkflowRunHandler(executor)
	job := func(run *igdomain.WorkflowRun) *jobsdomain.Job {
		params, err := json.Marshal(map[string]string{"run_id": run.ID})
		if err != nil {
			t.Fatal(err)
		}
		return &jobsdomain.Job{TenantID: "tenant-a", Params: params, Attempts: 1, MaxAttempts: 1}
	}

	if _, err := handler(f.ctx, job(later)); err == nil {
		t.Fatal("the later run must wait for the earlier run of the same user")
	}
	if got := f.outcomes(t, later.ID); !slices.Equal(got, []igdomain.WorkflowStepOutcome{igdomain.WorkflowStepPending, igdomain.WorkflowStepPending}) {
		t.Fatalf("later steps before the earlier run ended = %v, want untouched", got)
	}
	if _, err := handler(f.ctx, job(earlier)); err != nil {
		t.Fatal(err)
	}
	if err := f.groups.Delete(f.ctx, "tenant-a", "doomed"); err != nil {
		t.Fatal(err)
	}
	if _, err := handler(f.ctx, job(later)); err != nil {
		t.Fatal(err)
	}

	steps, err := f.runs.ListSteps(f.ctx, "tenant-a", later.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range steps {
		if step.Outcome != igdomain.WorkflowStepFailed || step.ErrorCode != "resource_not_found" || strings.Contains(step.ErrorCode, step.Action.GroupID) {
			t.Fatalf("step %d = %+v, want failed with a code that names no identifier", step.Index, step)
		}
	}
	if members, err := f.groups.ListMembersByGroup(f.ctx, "tenant-b", "foreign"); err != nil || len(members) != 0 {
		t.Fatalf("foreign members = %+v, %v; want the other tenant untouched", members, err)
	}
}

//spec:covers EX-IDGOVERNANCE-011-01: 無効化で queued の WorkflowRun は直ちに canceled になり、running の WorkflowRun は実行中のステップをチェックポイントした後、次のステップの前に canceled になって次のアクションの効果を残さず、無効化の後の User の変更は WorkflowRun を作らないことを固定する。
func TestDisablingStopsARunningRunAtTheNextStepBoundary(t *testing.T) {
	f := newGovernanceFixture(t)
	f.seedGroup(t, "tenant-a", "engineering")
	workflow := f.enabledWorkflow(t, igdomain.WorkflowTrigger{Kind: igdomain.WorkflowTriggerUserCreated},
		igdomain.WorkflowAction{Kind: igdomain.WorkflowActionDisableUser},
		igdomain.WorkflowAction{Kind: igdomain.WorkflowActionAddGroupMember, GroupID: "engineering"},
	)
	alice := f.createUser(t, "alice")
	bob := f.createUser(t, "bob")
	var running, queued *igdomain.WorkflowRun
	for _, run := range f.runsOf(t, workflow.ID) {
		switch run.TargetUserID {
		case alice.ID:
			running = run
		case bob.ID:
			queued = run
		}
	}
	// disable_user が alice を保存した直後、つまり 1 つ目のステップの実行中に管理者が無効化する。
	f.users.onSave = func() {
		if _, err := igusecases.DisableLifecycleWorkflow(f.ctx, f.workflowDeps(), workflow.ID, workflow.CurrentRevision, "admin", f.now); err != nil {
			t.Errorf("disable: %v", err)
		}
	}
	params, err := json.Marshal(map[string]string{"run_id": running.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := igusecases.LifecycleWorkflowRunHandler(f.executor())(f.ctx, &jobsdomain.Job{TenantID: "tenant-a", Params: params, Attempts: 1, MaxAttempts: 5}); err != nil {
		t.Fatal(err)
	}

	if stored, err := f.runs.FindRun(f.ctx, "tenant-a", queued.ID); err != nil || stored.Status != igdomain.WorkflowRunCanceled {
		t.Fatalf("queued run = %+v, %v; want canceled", stored, err)
	}
	if got := f.outcomes(t, running.ID); !slices.Equal(got, []igdomain.WorkflowStepOutcome{igdomain.WorkflowStepChanged, igdomain.WorkflowStepCanceled}) {
		t.Fatalf("running run steps = %v, want [changed canceled]", got)
	}
	if stored, err := f.runs.FindRun(f.ctx, "tenant-a", running.ID); err != nil || stored.Status != igdomain.WorkflowRunCanceled {
		t.Fatalf("running run = %+v, %v; want canceled", stored, err)
	}
	if members, err := f.groups.ListMembersByGroup(f.ctx, "tenant-a", "engineering"); err != nil || len(members) != 0 {
		t.Fatalf("members = %+v, %v; want the step after the boundary never to run", members, err)
	}
	if n := f.events.count("LifecycleWorkflowRunCanceled"); n != 2 {
		t.Fatalf("LifecycleWorkflowRunCanceled emitted %d times, want 2", n)
	}
	f.createUser(t, "carol")
	if runs := f.runsOf(t, workflow.ID); len(runs) != 2 {
		t.Fatalf("runs = %d, want no run for a trigger after the disable", len(runs))
	}
}

//spec:covers EX-IDGOVERNANCE-011-02: 再試行を受け付けた後に無効化が競合しても、worker は無効化済みワークフローの WorkflowRun で新しいステップを始めず、WorkflowRun を canceled で終えることを固定する。無効化の後の再試行要求が InvalidRequestError になることは handlers_http のテストが観測する。
func TestARetriedRunOfADisabledWorkflowStartsNoStep(t *testing.T) {
	f := newGovernanceFixture(t)
	f.seedGroup(t, "tenant-a", "engineering")
	workflow := f.enabledWorkflow(t, igdomain.WorkflowTrigger{Kind: igdomain.WorkflowTriggerUserCreated}, igdomain.WorkflowAction{Kind: igdomain.WorkflowActionAddGroupMember, GroupID: "engineering"})
	f.createUser(t, "alice")
	run := onlyRun(t, f.runsOf(t, workflow.ID))
	f.groups.timeout = true
	params, err := json.Marshal(map[string]string{"run_id": run.ID})
	if err != nil {
		t.Fatal(err)
	}
	handler := igusecases.LifecycleWorkflowRunHandler(f.executor())
	if _, err := handler(f.ctx, &jobsdomain.Job{TenantID: "tenant-a", Params: params, Attempts: 1, MaxAttempts: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := igusecases.RetryLifecycleWorkflowRun(f.ctx, f.workflowDeps(), run.ID); err != nil {
		t.Fatalf("retry while enabled: %v", err)
	}
	// 再試行の Job が取得された後に無効化が届いた状態を作る。queued の取り消しは既に過ぎている。
	stored, err := f.workflows.Find(f.ctx, "tenant-a", workflow.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := stored.Disable(f.now); err != nil {
		t.Fatal(err)
	}
	if err := f.workflows.Save(f.ctx, stored); err != nil {
		t.Fatal(err)
	}

	if _, err := handler(f.ctx, &jobsdomain.Job{TenantID: "tenant-a", Params: params, Attempts: 1, MaxAttempts: 5}); err != nil {
		t.Fatal(err)
	}
	if members, err := f.groups.ListMembersByGroup(f.ctx, "tenant-a", "engineering"); err != nil || len(members) != 0 {
		t.Fatalf("members = %+v, %v; want no new step", members, err)
	}
	if got := f.outcomes(t, run.ID); !slices.Equal(got, []igdomain.WorkflowStepOutcome{igdomain.WorkflowStepCanceled}) {
		t.Fatalf("steps = %v, want [canceled]", got)
	}
	if after, err := f.runs.FindRun(f.ctx, "tenant-a", run.ID); err != nil || after.Status != igdomain.WorkflowRunCanceled {
		t.Fatalf("run = %+v, %v; want canceled", after, err)
	}
	if _, err := igusecases.RetryLifecycleWorkflowRun(f.ctx, f.workflowDeps(), run.ID); err == nil {
		t.Fatal("retrying a run of a disabled workflow must be refused")
	}
}

//spec:covers EX-IDGOVERNANCE-011-03: Job を関連付けた後で無効化により canceled になった WorkflowRun の Job を worker が取り出すと、アクションを始めず、ステップを pending のまま残し、イベントを発行せずに Job を成功で終えることを固定する。
func TestTheJobOfARunCanceledAfterDispatchSucceedsWithoutActions(t *testing.T) {
	f := newGovernanceFixture(t)
	f.seedGroup(t, "tenant-a", "engineering")
	workflow := f.enabledWorkflow(t, igdomain.WorkflowTrigger{Kind: igdomain.WorkflowTriggerUserCreated}, igdomain.WorkflowAction{Kind: igdomain.WorkflowActionAddGroupMember, GroupID: "engineering"})
	f.createUser(t, "alice")
	run := onlyRun(t, f.runsOf(t, workflow.ID))
	if err := f.dispatch(f.runs); err != nil {
		t.Fatal(err)
	}
	if _, err := igusecases.DisableLifecycleWorkflow(f.ctx, f.workflowDeps(), workflow.ID, workflow.CurrentRevision, "admin", f.now); err != nil {
		t.Fatal(err)
	}
	eventsBefore := f.events.len()

	job := f.runWorker(t, run)
	if job.Status != jobsdomain.StatusSucceeded || job.Attempts != 1 {
		t.Fatalf("job = status %q after %d attempt(s), want succeeded on the first attempt", job.Status, job.Attempts)
	}
	if got := f.outcomes(t, run.ID); !slices.Equal(got, []igdomain.WorkflowStepOutcome{igdomain.WorkflowStepPending}) {
		t.Fatalf("steps = %v, want [pending]", got)
	}
	if members, err := f.groups.ListMembersByGroup(f.ctx, "tenant-a", "engineering"); err != nil || len(members) != 0 {
		t.Fatalf("members = %+v, %v; want no action", members, err)
	}
	if after := f.events.len(); after != eventsBefore {
		t.Fatalf("events = %d after the worker, want %d", after, eventsBefore)
	}
	if stored, err := f.runs.FindRun(f.ctx, "tenant-a", run.ID); err != nil || stored.Status != igdomain.WorkflowRunCanceled {
		t.Fatalf("run = %+v, %v; want canceled", stored, err)
	}
}

//spec:covers EX-IDGOVERNANCE-013-01: プレビューは対象 User のメンバーシップ、割り当て、必須操作、メール検証状態を実際に読んで no_op、would_change、blocked と理由を返し、WorkflowRun、Job、メンバーシップ、割り当て、必須操作、ステータスを一切変えないことを固定する。
func TestDryRunReadsTheCurrentStateAndChangesNothing(t *testing.T) {
	f := newGovernanceFixture(t)
	f.seedGroup(t, "tenant-a", "engineering")
	f.seedGroup(t, "tenant-a", "doomed")
	f.seedApplication(t, "portal")
	alice := f.createUser(t, "alice")
	if ok, err := f.groups.AddMember(f.ctx, &groupdomain.GroupMember{GroupID: "engineering", UserID: alice.ID, CreatedAt: f.now}); err != nil || !ok {
		t.Fatalf("seed membership = %v, %v", ok, err)
	}
	workflow := f.enabledWorkflow(t, igdomain.WorkflowTrigger{Kind: igdomain.WorkflowTriggerUserCreated},
		igdomain.WorkflowAction{Kind: igdomain.WorkflowActionAddGroupMember, GroupID: "engineering"},
		igdomain.WorkflowAction{Kind: igdomain.WorkflowActionAssignApplication, ApplicationID: "portal"},
		igdomain.WorkflowAction{Kind: igdomain.WorkflowActionSetRequiredAction, RequiredAction: idmdomain.RequiredActionUpdatePassword},
		igdomain.WorkflowAction{Kind: igdomain.WorkflowActionAddGroupMember, GroupID: "doomed"},
		igdomain.WorkflowAction{Kind: igdomain.WorkflowActionSendEmail, TemplateKey: "welcome"},
	)
	if err := f.groups.Delete(f.ctx, "tenant-a", "doomed"); err != nil {
		t.Fatal(err)
	}
	runsBefore := len(f.runsOf(t, workflow.ID))
	before, err := f.users.FindBySub(f.ctx, alice.ID)
	if err != nil {
		t.Fatal(err)
	}

	result, err := igusecases.DryRunLifecycleWorkflow(f.ctx, igusecases.DryRunLifecycleWorkflowDeps{
		Repo: f.workflows, UserRepo: f.users, GroupRepo: f.groups, ApplicationRepo: f.apps, AssignmentRepo: f.assignments,
		Notifier: &template.Notifier{Sender: f.sender, SystemDefaultLocale: "en"},
	}, workflow.ID, alice.ID, f.now)
	if err != nil {
		t.Fatal(err)
	}
	want := []igusecases.LifecycleWorkflowDryRunStepResult{
		{ActionKind: igdomain.WorkflowActionAddGroupMember, Outcome: igdomain.WorkflowActionNoOp},
		{ActionKind: igdomain.WorkflowActionAssignApplication, Outcome: igdomain.WorkflowActionWouldChange},
		{ActionKind: igdomain.WorkflowActionSetRequiredAction, Outcome: igdomain.WorkflowActionWouldChange},
		{ActionKind: igdomain.WorkflowActionAddGroupMember, Outcome: igdomain.WorkflowActionBlocked, Reason: "resource_not_found"},
		{ActionKind: igdomain.WorkflowActionSendEmail, Outcome: igdomain.WorkflowActionBlocked, Reason: "notification_unavailable"},
	}
	if !slices.Equal(result.Steps, want) {
		t.Fatalf("steps = %+v, want %+v", result.Steps, want)
	}

	if runs := f.runsOf(t, workflow.ID); len(runs) != runsBefore {
		t.Fatalf("runs = %d, want %d", len(runs), runsBefore)
	}
	if jobs, err := f.jobs.ListByTenantAndKinds(f.ctx, "tenant-a", []jobsdomain.JobKind{igusecases.LifecycleWorkflowRunJobKind}, 0); err != nil || len(jobs) != 0 {
		t.Fatalf("jobs = %d, %v; want none", len(jobs), err)
	}
	if members, err := f.groups.ListMembersByGroup(f.ctx, "tenant-a", "engineering"); err != nil || len(members) != 1 {
		t.Fatalf("members = %+v, %v; want only the seeded membership", members, err)
	}
	if assigned, err := f.assignments.ListBySubjects(f.ctx, "tenant-a", []appports.SubjectRef{{Type: appdomain.AssignmentSubjectUser, ID: alice.ID}}); err != nil || len(assigned) != 0 {
		t.Fatalf("assignments = %+v, %v; want none", assigned, err)
	}
	after, err := f.users.FindBySub(f.ctx, alice.ID)
	if err != nil || !after.UpdatedAt.Equal(before.UpdatedAt) || len(after.Lifecycle.RequiredActions) != 0 || after.Lifecycle.Status != before.Lifecycle.Status || after.EmailVerified != before.EmailVerified {
		t.Fatalf("user after dry-run = %+v, %v; want it unchanged", after, err)
	}
	if len(f.sender.Sent) != 0 {
		t.Fatalf("sent = %d, want no email", len(f.sender.Sent))
	}
}

func jobFinished(job *jobsdomain.Job) bool {
	return job.Status == jobsdomain.StatusSucceeded || job.Status == jobsdomain.StatusFailed || job.Status == jobsdomain.StatusCanceled
}

// 保存と有効化は、フィルターのフィールドとアクションの参照先をワークフローと同じテナントで照合する。
func TestSavingValidatesReferencesInTheWorkflowsTenant(t *testing.T) {
	f := newGovernanceFixture(t)
	f.seedGroup(t, "tenant-a", "manual")
	f.seedGroup(t, "tenant-b", "foreign")
	if err := f.groups.Save(f.ctx, &groupdomain.Group{ID: "dynamic", TenantID: "tenant-a", Name: "dynamic", MembershipType: groupdomain.GroupMembershipDynamic, CreatedAt: f.now, UpdatedAt: f.now}); err != nil {
		t.Fatal(err)
	}
	f.seedApplication(t, "portal")
	schemas := idmanagement.NewMemoryModule().AttrSchemaRepo
	if err := schemas.Save(f.ctx, &userdomain.TenantUserAttributeSchema{TenantID: "tenant-a", Attributes: []userdomain.UserAttributeDef{{Key: "badge_color", Type: idmdomain.AttributeTypeString}}, CreatedAt: f.now, UpdatedAt: f.now}); err != nil {
		t.Fatal(err)
	}
	deps := f.workflowDeps()
	deps.AttrSchemaRepo = schemas
	filter := func(field string) igdomain.WorkflowTrigger {
		return igdomain.WorkflowTrigger{Kind: igdomain.WorkflowTriggerUserCreated, Filters: []igdomain.WorkflowFilter{{Field: field, Operator: igdomain.WorkflowFilterExists}}}
	}
	disable := igdomain.WorkflowAction{Kind: igdomain.WorkflowActionDisableUser}
	for _, tc := range []struct {
		name    string
		trigger igdomain.WorkflowTrigger
		action  igdomain.WorkflowAction
		valid   bool
	}{
		{"core field", filter("email"), disable, true},
		{"builtin attribute", filter("department"), disable, true},
		{"tenant schema attribute", filter("badge_color"), disable, true},
		{"unknown field", filter("favorite_color"), disable, false},
		{"manual group", filter("email"), igdomain.WorkflowAction{Kind: igdomain.WorkflowActionRemoveGroupMember, GroupID: "manual"}, true},
		{"dynamic group", filter("email"), igdomain.WorkflowAction{Kind: igdomain.WorkflowActionAddGroupMember, GroupID: "dynamic"}, false},
		{"other tenant's group", filter("email"), igdomain.WorkflowAction{Kind: igdomain.WorkflowActionAddGroupMember, GroupID: "foreign"}, false},
		{"application", filter("email"), igdomain.WorkflowAction{Kind: igdomain.WorkflowActionUnassignApplication, ApplicationID: "portal"}, true},
		{"missing application", filter("email"), igdomain.WorkflowAction{Kind: igdomain.WorkflowActionAssignApplication, ApplicationID: "missing"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := igusecases.CreateLifecycleWorkflow(f.ctx, deps, igusecases.CreateLifecycleWorkflowInput{Name: tc.name, Trigger: tc.trigger, Actions: []igdomain.WorkflowAction{tc.action}, Now: f.now})
			if tc.valid && err != nil {
				t.Fatalf("create = %v, want it accepted", err)
			}
			if !tc.valid && !errors.Is(err, igusecases.ErrLifecycleWorkflowInvalidReference) {
				t.Fatalf("create = %v, want ErrLifecycleWorkflowInvalidReference", err)
			}
		})
	}
	unwired := f.workflowDeps()
	unwired.GroupRepo, unwired.ApplicationRepo = nil, nil
	for _, action := range []igdomain.WorkflowAction{
		{Kind: igdomain.WorkflowActionAddGroupMember, GroupID: "manual"},
		{Kind: igdomain.WorkflowActionAssignApplication, ApplicationID: "portal"},
	} {
		if _, err := igusecases.CreateLifecycleWorkflow(f.ctx, unwired, igusecases.CreateLifecycleWorkflowInput{Name: "unwired-" + string(action.Kind), Trigger: filter("email"), Actions: []igdomain.WorkflowAction{action}, Now: f.now}); !errors.Is(err, igusecases.ErrLifecycleWorkflowInvalidReference) {
			t.Fatalf("create without a %s repository = %v, want it refused", action.Kind, err)
		}
	}
}

// REQ-IDMANAGEMENT-081 の主要な使い方のうち、ワークフローの経路。disable_user の手順が User を直接保存すると、
// IdManagement のイベントと所有する Agent の無効化を迂回する。
//
//spec:covers EX-IDMANAGEMENT-081-02: disable_user の手順が User を直接保存せず、IdManagement の操作として無効化を要求すること。
func TestDisableUserActionGoesThroughTheUserLifecyclePort(t *testing.T) {
	f := newGovernanceFixture(t)
	recorder := &recordingUserLifecycle{}
	f.lifecycle = recorder
	workflow := f.enabledWorkflow(t, igdomain.WorkflowTrigger{Kind: igdomain.WorkflowTriggerUserCreated}, igdomain.WorkflowAction{Kind: igdomain.WorkflowActionDisableUser})
	alice := f.createUser(t, "alice")
	f.runWorker(t, onlyRun(t, f.runsOf(t, workflow.ID)))

	if want := []string{"tenant-a/" + alice.ID + " disabled=true"}; !slices.Equal(recorder.calls, want) {
		t.Fatalf("calls=%v, want %v", recorder.calls, want)
	}
	stored, err := f.users.FindBySub(f.ctx, alice.ID)
	if err != nil || stored.Lifecycle.EffectiveStatus() != idmdomain.UserStatusActive {
		t.Fatalf("手順が User を直接保存した: %+v, %v", stored, err)
	}
}
