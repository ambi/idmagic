// Package postgres is the PostgreSQL JobRepository implementation:
// claim uses `FOR UPDATE SKIP LOCKED` inside a single atomic
// `UPDATE ... FROM (SELECT ... FOR UPDATE SKIP LOCKED) RETURNING` statement, so
// no explicit transaction is needed.
package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"time"

	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// JobRepository は、プールまたは呼び出し側の Tx で同じジョブの操作を実行する。
// 個々の操作は一つの SQL で状態を変更するため、トランザクションの開始は要求しない。
type JobRepository struct{ Pool DBTX }

var _ jobsports.JobRepository = (*JobRepository)(nil)

func textOrNil(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func nilIfEmpty(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

func timePtrOrNil(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	tt := t.Time
	return &tt
}

func jobFromRow(row *Job) *jobsdomain.Job {
	return &jobsdomain.Job{
		ID:             row.ID,
		TenantID:       row.TenantID,
		Kind:           jobsdomain.JobKind(row.Kind),
		Lane:           jobsdomain.ExecutionLane(row.Lane),
		Status:         jobsdomain.JobStatus(row.Status),
		Params:         json.RawMessage(row.Params),
		Result:         json.RawMessage(row.Result),
		Error:          nilIfEmpty(row.Error),
		Attempts:       int(row.Attempts),
		MaxAttempts:    int(row.MaxAttempts),
		DedupKey:       nilIfEmpty(row.DedupKey),
		LeaseOwner:     nilIfEmpty(row.LeaseOwner),
		LeaseExpiresAt: timePtrOrNil(row.LeaseExpiresAt),
		RunAt:          row.RunAt,
		CreatedAt:      row.CreatedAt,
		UpdatedAt:      row.UpdatedAt,
		TraceParent:    row.TraceParent.String,
	}
}

func (r *JobRepository) Enqueue(ctx context.Context, input jobsports.EnqueueInput) (*jobsdomain.Job, bool, error) {
	id, err := spec.NewUUIDv4()
	if err != nil {
		return nil, false, err
	}
	now := input.Now
	if now.IsZero() {
		return nil, false, jobsports.ErrEnqueueTimeRequired
	}
	runAt := input.RunAt
	if runAt.IsZero() {
		runAt = now
	}
	dedup := textOrNil(input.DedupKey)

	row, err := New(r.Pool).InsertJob(ctx, InsertJobParams{
		ID:          id,
		TenantID:    input.TenantID,
		Kind:        string(input.Kind),
		Lane:        string(input.Lane),
		Params:      []byte(input.Params),
		MaxAttempts: int32(input.MaxAttempts), //nolint:gosec // G115: MaxAttempts is a small retry budget, well under int32 max
		DedupKey:    dedup,
		RunAt:       runAt,
		CreatedAt:   now,
		TraceParent: pgtype.Text{String: input.TraceParent, Valid: input.TraceParent != ""},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// ON CONFLICT DO NOTHING: an active Job already holds this dedup key.
		existing, findErr := New(r.Pool).FindActiveJobByDedupKey(ctx, FindActiveJobByDedupKeyParams{
			TenantID: input.TenantID, DedupKey: dedup,
		})
		if findErr != nil {
			return nil, false, findErr
		}
		return jobFromRow(existing), false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return jobFromRow(row), true, nil
}

func (r *JobRepository) ClaimBatch(ctx context.Context, workerID string, lane jobsdomain.ExecutionLane, batchSize int, leaseDuration time.Duration, now time.Time) ([]*jobsdomain.Job, error) {
	if batchSize <= 0 {
		return nil, nil
	}
	rows, err := New(r.Pool).ClaimJobs(ctx, ClaimJobsParams{
		UpdatedAt:      now,
		Lane:           string(lane),
		Limit:          int32(batchSize), //nolint:gosec // G115: batchSize is a worker's concurrency slot count, well under int32 max
		LeaseOwner:     pgtype.Text{String: workerID, Valid: true},
		LeaseExpiresAt: pgtype.Timestamptz{Time: now.Add(leaseDuration), Valid: true},
	})
	if err != nil {
		return nil, err
	}
	claimed := make([]*jobsdomain.Job, 0, len(rows))
	for _, row := range rows {
		claimed = append(claimed, jobFromRow(row))
	}
	return claimed, nil
}

func (r *JobRepository) Heartbeat(ctx context.Context, jobID, workerID string, leaseDuration time.Duration, now time.Time) (time.Time, error) {
	expiresAt, err := New(r.Pool).HeartbeatJob(ctx, HeartbeatJobParams{
		ID:             jobID,
		LeaseOwner:     pgtype.Text{String: workerID, Valid: true},
		UpdatedAt:      now,
		LeaseExpiresAt: pgtype.Timestamptz{Time: now.Add(leaseDuration), Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, r.leaseLostOrNotFound(ctx, jobID)
	}
	if err != nil {
		return time.Time{}, err
	}
	return expiresAt.Time, nil
}

func (r *JobRepository) Complete(ctx context.Context, jobID, workerID string, result json.RawMessage, now time.Time) (*jobsdomain.Job, error) {
	row, err := New(r.Pool).CompleteJob(ctx, CompleteJobParams{
		ID:         jobID,
		LeaseOwner: pgtype.Text{String: workerID, Valid: true},
		UpdatedAt:  now,
		Result:     []byte(result),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, r.leaseLostOrNotFound(ctx, jobID)
	}
	if err != nil {
		return nil, err
	}
	return jobFromRow(row), nil
}

func (r *JobRepository) Fail(ctx context.Context, jobID, workerID string, outcome jobsports.FailOutcome, now time.Time) (*jobsdomain.Job, error) {
	row, err := New(r.Pool).FailJob(ctx, FailJobParams{
		ID:         jobID,
		LeaseOwner: pgtype.Text{String: workerID, Valid: true},
		UpdatedAt:  now,
		Status:     string(outcome.NextStatus),
		Error:      pgtype.Text{String: outcome.Error, Valid: true},
		RunAt:      outcome.RunAt,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, r.leaseLostOrNotFound(ctx, jobID)
	}
	if err != nil {
		return nil, err
	}
	return jobFromRow(row), nil
}

func (r *JobRepository) Cancel(ctx context.Context, jobID string, now time.Time) (*jobsdomain.Job, error) {
	if !sharedpg.IsUUIDText(jobID) {
		return nil, jobsports.ErrJobNotFound
	}
	row, err := New(r.Pool).CancelJob(ctx, CancelJobParams{ID: jobID, UpdatedAt: now})
	if errors.Is(err, pgx.ErrNoRows) {
		if _, getErr := New(r.Pool).GetJob(ctx, jobID); errors.Is(getErr, pgx.ErrNoRows) {
			return nil, jobsports.ErrJobNotFound
		}
		return nil, jobsports.ErrJobAlreadyTerminal
	}
	if err != nil {
		return nil, err
	}
	return jobFromRow(row), nil
}

func (r *JobRepository) LaneDepths(ctx context.Context) ([]jobsports.LaneDepth, error) {
	rows, err := New(r.Pool).LaneDepths(ctx)
	if err != nil {
		return nil, err
	}
	depths := make([]jobsports.LaneDepth, 0, len(rows))
	for _, row := range rows {
		depths = append(depths, jobsports.LaneDepth{Lane: jobsdomain.ExecutionLane(row.Lane), Queued: int(row.Queued), Running: int(row.Running)})
	}
	return depths, nil
}

func (r *JobRepository) ListByTenantAndKinds(ctx context.Context, tenantID string, kinds []jobsdomain.JobKind, limit int) ([]*jobsdomain.Job, error) {
	if len(kinds) == 0 {
		return nil, nil
	}
	kindStrs := make([]string, len(kinds))
	for i, k := range kinds {
		kindStrs[i] = string(k)
	}
	// NULLIF($3, 0) treats 0 as "no cap"; clamp out-of-range limits to 0 so an
	// overflowing int32 conversion can't silently flip the cap.
	limit32 := int32(0)
	if limit > 0 && limit <= math.MaxInt32 {
		limit32 = int32(limit)
	}
	rows, err := New(r.Pool).ListJobsByTenantAndKinds(ctx, ListJobsByTenantAndKindsParams{
		TenantID: tenantID,
		Column2:  kindStrs,
		Column3:  limit32,
	})
	if err != nil {
		return nil, err
	}
	jobs := make([]*jobsdomain.Job, len(rows))
	for i, row := range rows {
		jobs[i] = jobFromRow(row)
	}
	return jobs, nil
}

// ListForAdmin は管理コンソールの一覧を 1 ページ返す。
func (r *JobRepository) ListForAdmin(ctx context.Context, filter jobsports.AdminJobFilter) ([]*jobsdomain.Job, error) {
	if filter.TenantID == "" && !filter.AllTenants {
		return nil, jobsports.ErrAdminJobFilterUnscoped
	}
	limit := filter.Limit
	if limit <= 0 || limit > math.MaxInt32 {
		limit = defaultAdminJobPageSize
	}
	params := ListJobsForAdminParams{
		Lane:      pgtype.Text{String: string(filter.Lane), Valid: filter.Lane != ""},
		PageLimit: int32(limit),
	}
	if !filter.AllTenants {
		params.TenantID = pgtype.Text{String: filter.TenantID, Valid: true}
	}
	// 空の配列は条件を外す NULL ではなく「どれにも一致しない」になるので、指定があるときだけ渡す。
	for _, s := range filter.Statuses {
		params.Statuses = append(params.Statuses, string(s))
	}
	for _, k := range filter.Kinds {
		params.Kinds = append(params.Kinds, string(k))
	}
	var rows []*Job
	var err error
	if filter.Backward {
		beforeParams := ListJobsForAdminBeforeParams{
			Statuses: params.Statuses, Kinds: params.Kinds, Lane: params.Lane,
			TenantID: params.TenantID, PageLimit: params.PageLimit,
		}
		if !filter.BeforeCreatedAt.IsZero() || filter.BeforeID != "" {
			beforeParams.AfterCreatedAt = pgtype.Timestamptz{Time: filter.BeforeCreatedAt, Valid: true}
			beforeParams.AfterID = pgtype.Text{String: filter.BeforeID, Valid: true}
		}
		rows, err = New(r.Pool).ListJobsForAdminBefore(ctx, beforeParams)
		if err == nil {
			slices.Reverse(rows)
		}
	} else {
		if !filter.BeforeCreatedAt.IsZero() || filter.BeforeID != "" {
			params.BeforeCreatedAt = pgtype.Timestamptz{Time: filter.BeforeCreatedAt, Valid: true}
			params.BeforeID = pgtype.Text{String: filter.BeforeID, Valid: true}
		}
		rows, err = New(r.Pool).ListJobsForAdmin(ctx, params)
	}
	if err != nil {
		return nil, err
	}
	var jobs []*jobsdomain.Job
	for _, row := range rows {
		jobs = append(jobs, jobFromRow(row))
	}
	return jobs, nil
}

// defaultAdminJobPageSize は Limit を与えられなかった場合の上限。usecases が既定を
// 決めるので通常は使われないが、無制限に読むより閉じた値へ倒す。
const defaultAdminJobPageSize = 50

func (r *JobRepository) Get(ctx context.Context, jobID string) (*jobsdomain.Job, error) {
	if !sharedpg.IsUUIDText(jobID) {
		return nil, jobsports.ErrJobNotFound
	}
	row, err := New(r.Pool).GetJob(ctx, jobID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, jobsports.ErrJobNotFound
	}
	if err != nil {
		return nil, err
	}
	return jobFromRow(row), nil
}

// leaseLostOrNotFound distinguishes ErrJobNotFound from ErrJobLeaseLost after a
// conditional Heartbeat/Complete/Fail UPDATE affects zero rows: both look the
// same to the UPDATE (0 rows RETURNING), so a follow-up GetJob tells them apart.
func (r *JobRepository) leaseLostOrNotFound(ctx context.Context, jobID string) error {
	_, err := New(r.Pool).GetJob(ctx, jobID)
	if errors.Is(err, pgx.ErrNoRows) {
		return jobsports.ErrJobNotFound
	}
	if err != nil {
		return err
	}
	return jobsports.ErrJobLeaseLost
}
