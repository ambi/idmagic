package ports

import (
	"context"
	"time"

	igdomain "github.com/ambi/idmagic/idmagic/idgovernance/internal/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
)

// LifecycleWorkflowRunRepository holds the durable handoff record. SaveRun
// reports false for an existing occurrence so callers can safely retry capture.
type LifecycleWorkflowRunRepository interface {
	SaveRun(ctx context.Context, run *igdomain.WorkflowRun, steps []igdomain.WorkflowStep) (created bool, err error)
	FindRun(ctx context.Context, tenantID, runID string) (*igdomain.WorkflowRun, error)
	ListRuns(ctx context.Context, tenantID, workflowID string, limit int) ([]*igdomain.WorkflowRun, error)
	ListUnenqueuedRuns(ctx context.Context, limit int) ([]*igdomain.WorkflowRun, error)
	ListSteps(ctx context.Context, tenantID, runID string) ([]igdomain.WorkflowStep, error)
	StartRun(ctx context.Context, tenantID, runID string, now time.Time) (started bool, err error)
	CheckpointStep(ctx context.Context, tenantID, runID string, step igdomain.WorkflowStep) error
	CompleteRun(ctx context.Context, tenantID, runID string, status igdomain.WorkflowRunStatus, now time.Time) error
	RetryRun(ctx context.Context, tenantID, runID string) (bool, error)
	// CancelQueuedByWorkflow cancels every queued run for the workflow and
	// returns the canceled runs so callers can emit LifecycleWorkflowRunCanceled
	// per run.
	CancelQueuedByWorkflow(ctx context.Context, tenantID, workflowID string, now time.Time) ([]*igdomain.WorkflowRun, error)
}

// LifecycleWorkflowRunJobQueue は、WorkflowRun が queued で Job を持たないことの確認、Job の投入、関連付けを
// 一つの確定にする。取り消しと投入は、どちらか先に確定した側に従う。
type LifecycleWorkflowRunJobQueue interface {
	// EnqueueRunJob は、WorkflowRun が queued で job_id を持たない間に限り input の Job を投入して関連付け、
	// true を返す。取り消し済みか関連付け済みなら、投入せずに false を返す。
	// 失敗したときは関連付けを残さない。PostgreSQL の実装は、投入した Job と使用量の加算も残さない。
	EnqueueRunJob(ctx context.Context, tenantID, runID string, input jobsports.EnqueueInput, now time.Time) (attached bool, err error)
}

// UserWorkflowCapture is the transaction boundary for a User mutation and its
// derived queued runs. Implementations must commit both or neither.
type UserWorkflowCapture interface {
	SaveUserAndRuns(ctx context.Context, user *userdomain.User, runs []*igdomain.WorkflowRun, steps [][]igdomain.WorkflowStep, changes ...userports.UserChange) error
}
