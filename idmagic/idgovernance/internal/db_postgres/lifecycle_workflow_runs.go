package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	igdomain "github.com/ambi/idmagic/idmagic/idgovernance/internal/domain"
	igports "github.com/ambi/idmagic/idmagic/idgovernance/internal/ports"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type LifecycleWorkflowRunRepository struct{ Pool sharedpg.DB }

var _ igports.LifecycleWorkflowRunRepository = (*LifecycleWorkflowRunRepository)(nil)

func (r *LifecycleWorkflowRunRepository) SaveRun(ctx context.Context, run *igdomain.WorkflowRun, steps []igdomain.WorkflowStep) (bool, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	created, err := saveWorkflowRun(ctx, tx, run, steps)
	if err != nil {
		return false, err
	}
	if !created {
		return false, tx.Commit(ctx)
	}
	return true, tx.Commit(ctx)
}

func saveWorkflowRun(ctx context.Context, tx pgx.Tx, run *igdomain.WorkflowRun, steps []igdomain.WorkflowStep) (bool, error) {
	if err := run.Validate(); err != nil {
		return false, err
	}
	if len(steps) != len(run.Actions) {
		return false, errors.New("workflow steps must match actions")
	}
	actions, err := json.Marshal(run.Actions)
	if err != nil {
		return false, err
	}
	changed, err := json.Marshal(run.ChangedFields)
	if err != nil {
		return false, err
	}

	q := New(tx)
	_, err = q.InsertLifecycleWorkflowRun(ctx, InsertLifecycleWorkflowRunParams{
		ID:                 run.ID,
		TenantID:           run.TenantID,
		WorkflowID:         run.WorkflowID,
		Revision:           run.Revision,
		SourceOccurrenceID: run.SourceOccurrenceID,
		TargetUserID:       run.TargetUserID,
		TriggerKind:        string(run.TriggerKind),
		ChangedFields:      changed,
		Actions:            actions,
		Status:             string(run.Status),
		TriggeredAt:        run.TriggeredAt,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, err
	}

	for _, step := range steps {
		if err := step.Validate(); err != nil {
			return false, err
		}
		action, marshalErr := json.Marshal(step.Action)
		if marshalErr != nil {
			return false, marshalErr
		}
		err = q.InsertLifecycleWorkflowStep(ctx, InsertLifecycleWorkflowStepParams{
			RunID:     run.ID,
			StepIndex: int32(step.Index), //nolint:gosec // safe downcast
			Action:    action,
			Outcome:   string(step.Outcome),
		})
		if err != nil {
			return false, err
		}
	}
	return true, nil
}

func (r *LifecycleWorkflowRunRepository) FindRun(ctx context.Context, tenantID, runID string) (*igdomain.WorkflowRun, error) {
	row, err := New(r.Pool).FindLifecycleWorkflowRun(ctx, FindLifecycleWorkflowRunParams{
		TenantID: tenantID,
		ID:       runID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	run := &igdomain.WorkflowRun{
		ID:                 row.ID,
		TenantID:           row.TenantID,
		WorkflowID:         row.WorkflowID,
		Revision:           row.Revision,
		SourceOccurrenceID: row.SourceOccurrenceID,
		TargetUserID:       row.TargetUserID,
		TriggerKind:        igdomain.WorkflowTriggerKind(row.TriggerKind),
		Status:             igdomain.WorkflowRunStatus(row.Status),
		TriggeredAt:        row.TriggeredAt,
	}
	if err := json.Unmarshal(row.ChangedFields, &run.ChangedFields); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(row.Actions, &run.Actions); err != nil {
		return nil, err
	}
	if row.JobID.Valid {
		value := row.JobID.String()
		run.JobID = &value
	}
	return run, run.Validate()
}

func (r *LifecycleWorkflowRunRepository) ListRuns(ctx context.Context, tenantID, workflowID string, limit int) ([]*igdomain.WorkflowRun, error) {
	if limit < 1 || limit > math.MaxInt32 {
		return nil, errors.New("invalid workflow run limit")
	}
	rows, err := New(r.Pool).ListLifecycleWorkflowRuns(ctx, ListLifecycleWorkflowRunsParams{TenantID: tenantID, WorkflowID: workflowID, Limit: int32(limit)})
	if err != nil {
		return nil, err
	}
	out := make([]*igdomain.WorkflowRun, 0, len(rows))
	for _, row := range rows {
		run := &igdomain.WorkflowRun{ID: row.ID, TenantID: row.TenantID, WorkflowID: row.WorkflowID, Revision: row.Revision, SourceOccurrenceID: row.SourceOccurrenceID, TargetUserID: row.TargetUserID, TriggerKind: igdomain.WorkflowTriggerKind(row.TriggerKind), Status: igdomain.WorkflowRunStatus(row.Status), TriggeredAt: row.TriggeredAt}
		if err := json.Unmarshal(row.ChangedFields, &run.ChangedFields); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(row.Actions, &run.Actions); err != nil {
			return nil, err
		}
		if row.JobID.Valid {
			value := row.JobID.String()
			run.JobID = &value
		}
		out = append(out, run)
	}
	return out, nil
}

func (r *LifecycleWorkflowRunRepository) RetryRun(ctx context.Context, tenantID, runID string) (bool, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := New(tx)
	affected, err := q.RetryLifecycleWorkflowRun(ctx, RetryLifecycleWorkflowRunParams{TenantID: tenantID, ID: runID})
	if err != nil || affected != 1 {
		return false, err
	}
	if err := q.ResetFailedLifecycleWorkflowSteps(ctx, runID); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

func (r *LifecycleWorkflowRunRepository) CancelQueuedByWorkflow(ctx context.Context, tenantID, workflowID string, _ time.Time) ([]*igdomain.WorkflowRun, error) {
	rows, err := New(r.Pool).CancelQueuedLifecycleWorkflowRuns(ctx, CancelQueuedLifecycleWorkflowRunsParams{TenantID: tenantID, WorkflowID: workflowID})
	if err != nil {
		return nil, err
	}
	canceled := make([]*igdomain.WorkflowRun, 0, len(rows))
	for _, row := range rows {
		canceled = append(canceled, &igdomain.WorkflowRun{ID: row.ID, TenantID: tenantID, WorkflowID: workflowID, TargetUserID: row.TargetUserID})
	}
	return canceled, nil
}

func (r *LifecycleWorkflowRunRepository) ListUnenqueuedRuns(ctx context.Context, limit int) ([]*igdomain.WorkflowRun, error) {
	rows, err := New(r.Pool).ListUnenqueuedLifecycleWorkflowRuns(ctx, int32(limit)) //nolint:gosec // safe downcast
	if err != nil {
		return nil, err
	}
	out := make([]*igdomain.WorkflowRun, 0, len(rows))
	for _, row := range rows {
		run := &igdomain.WorkflowRun{
			ID:                 row.ID,
			TenantID:           row.TenantID,
			WorkflowID:         row.WorkflowID,
			Revision:           row.Revision,
			SourceOccurrenceID: row.SourceOccurrenceID,
			TargetUserID:       row.TargetUserID,
			TriggerKind:        igdomain.WorkflowTriggerKind(row.TriggerKind),
			Status:             igdomain.WorkflowRunStatus(row.Status),
			TriggeredAt:        row.TriggeredAt,
		}
		if err := json.Unmarshal(row.ChangedFields, &run.ChangedFields); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(row.Actions, &run.Actions); err != nil {
			return nil, err
		}
		if row.JobID.Valid {
			value := row.JobID.String()
			run.JobID = &value
		}
		if err := run.Validate(); err != nil {
			return nil, err
		}
		out = append(out, run)
	}
	return out, nil
}

// RunJobQueue は、実行の行をロックして待機中を確かめ、Jobs の投入と関連付けを同じ Tx で確定する。
// 取り消しは同じ行を更新するので、取り消しと投入は先に確定した側に従う。
type RunJobQueue struct {
	Pool sharedpg.DB
	// EnqueuerInTx は、tx で投入し、使用量も同じ tx で加算し、イベントを emit に預ける Jobs の投入器を返す。
	EnqueuerInTx func(tx pgx.Tx, emit func(spec.DomainEvent)) jobsports.Enqueuer
	Emit         func(spec.DomainEvent)
}

var _ igports.LifecycleWorkflowRunJobQueue = RunJobQueue{}

func (q RunJobQueue) EnqueueRunJob(ctx context.Context, tenantID, runID string, input jobsports.EnqueueInput, now time.Time) (bool, error) {
	tx, err := q.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	var events []spec.DomainEvent
	committed := false
	defer func() {
		_ = tx.Rollback(ctx)
		for _, event := range events {
			// ロールバックした投入の JobEnqueued は捨て、使用量の拒否の通知だけを発行する。
			if _, refused := event.(*tenancydomain.QuotaExceeded); committed || refused {
				q.Emit(event)
			}
		}
	}()
	queries := New(tx)
	if _, err := queries.LockUnenqueuedLifecycleWorkflowRun(ctx, LockUnenqueuedLifecycleWorkflowRunParams{TenantID: tenantID, ID: runID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	job, err := q.EnqueuerInTx(tx, func(event spec.DomainEvent) { events = append(events, event) }).Enqueue(ctx, input, now)
	if err != nil {
		return false, err
	}
	var jobID pgtype.UUID
	if err := jobID.Scan(job.ID); err != nil {
		return false, err
	}
	affected, err := queries.AttachLifecycleWorkflowRunJob(ctx, AttachLifecycleWorkflowRunJobParams{TenantID: tenantID, ID: runID, JobID: jobID})
	if err != nil {
		return false, err
	}
	if affected != 1 {
		return false, fmt.Errorf("lifecycle workflow run %s changed while its row was locked", runID)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	committed = true
	return true, nil
}

func (r *LifecycleWorkflowRunRepository) ListSteps(ctx context.Context, tenantID, runID string) ([]igdomain.WorkflowStep, error) {
	rows, err := New(r.Pool).ListLifecycleWorkflowSteps(ctx, ListLifecycleWorkflowStepsParams{
		TenantID: tenantID,
		RunID:    runID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]igdomain.WorkflowStep, 0, len(rows))
	for _, row := range rows {
		step := igdomain.WorkflowStep{
			RunID:     runID,
			Index:     int(row.StepIndex),
			Outcome:   igdomain.WorkflowStepOutcome(row.Outcome),
			ErrorCode: row.ErrorCode,
		}
		if err := json.Unmarshal(row.Action, &step.Action); err != nil {
			return nil, err
		}
		if row.CompletedAt.Valid {
			v := row.CompletedAt.Time
			step.CompletedAt = &v
		}
		out = append(out, step)
	}
	return out, nil
}

func (r *LifecycleWorkflowRunRepository) StartRun(ctx context.Context, tenantID, runID string, _ time.Time) (bool, error) {
	affected, err := New(r.Pool).StartLifecycleWorkflowRun(ctx, StartLifecycleWorkflowRunParams{
		TenantID: tenantID,
		ID:       runID,
	})
	return affected == 1, err
}

func (r *LifecycleWorkflowRunRepository) CheckpointStep(ctx context.Context, tenantID, runID string, step igdomain.WorkflowStep) error {
	completedAt := pgtype.Timestamptz{}
	if step.CompletedAt != nil {
		completedAt = pgtype.Timestamptz{Time: *step.CompletedAt, Valid: true}
	}
	return New(r.Pool).CheckpointLifecycleWorkflowStep(ctx, CheckpointLifecycleWorkflowStepParams{
		RunID:       runID,
		StepIndex:   int32(step.Index), //nolint:gosec // safe downcast
		Outcome:     string(step.Outcome),
		Column4:     step.ErrorCode,
		CompletedAt: completedAt,
		TenantID:    tenantID,
	})
}

func (r *LifecycleWorkflowRunRepository) CompleteRun(ctx context.Context, tenantID, runID string, status igdomain.WorkflowRunStatus, _ time.Time) error {
	return New(r.Pool).CompleteLifecycleWorkflowRun(ctx, CompleteLifecycleWorkflowRunParams{
		TenantID: tenantID,
		ID:       runID,
		Status:   string(status),
	})
}
