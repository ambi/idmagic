-- name: InsertJob :one
-- ON CONFLICT matches the jobs_tenant_dedup_key_active_idx partial unique index
-- (JobHandlerIdempotency). DO NOTHING means no rows are returned when an active
-- Job with the same (tenant_id, dedup_key) already exists; the caller then looks
-- it up with FindActiveJobByDedupKey. lane is derived by the usecase
-- from kind's registration, never chosen by the enqueue caller.
INSERT INTO jobs (id, tenant_id, kind, lane, status, params, attempts, max_attempts, dedup_key, run_at, created_at, updated_at, trace_parent)
VALUES ($1, $2, $3, $4, 'queued', $5, 0, $6, $7, $8, $9, $9, $10)
ON CONFLICT (tenant_id, dedup_key) WHERE dedup_key IS NOT NULL AND status IN ('queued', 'running')
DO NOTHING
RETURNING id, tenant_id, kind, lane, status, params, result, error, attempts, max_attempts, dedup_key, lease_owner, lease_expires_at, run_at, created_at, updated_at, trace_parent;

-- name: FindActiveJobByDedupKey :one
SELECT id, tenant_id, kind, lane, status, params, result, error, attempts, max_attempts, dedup_key, lease_owner, lease_expires_at, run_at, created_at, updated_at, trace_parent
FROM jobs
WHERE tenant_id = $1 AND dedup_key = $2 AND status IN ('queued', 'running');

-- name: ClaimJobs :many
-- Claimable is either a StatusQueued job whose run_at is due, or a StatusRunning
-- job whose lease already expired (a crashed/drained worker's job, reclaimed for
-- a new attempt without changing its status), restricted to a single lane
-- (lane isolation: a lane's worker never claims another lane's backlog).
-- Both cases increment attempts.
--
-- Free slots go to the tenant with the fewest live leases in the lane
-- (REQ-JOBS-016): share is the number of jobs the tenant would be running once
-- this candidate is claimed, so ordering by it deals the slots out one at a time.
-- claimable repeats the claimable condition because, after a concurrent claim
-- commits, PostgreSQL rechecks only the locked row's own predicates, not ranked.
WITH active AS (
    SELECT leased.tenant_id, count(*) AS running FROM jobs AS leased
    WHERE leased.lane = $2 AND leased.status = 'running' AND leased.lease_expires_at >= $1
    GROUP BY leased.tenant_id
), ranked AS (
    SELECT candidate.id,
        COALESCE(active.running, 0) + row_number() OVER (
            PARTITION BY candidate.tenant_id ORDER BY candidate.run_at, candidate.id
        ) AS share
    FROM jobs AS candidate
    LEFT JOIN active ON active.tenant_id = candidate.tenant_id
    WHERE candidate.lane = $2
      AND ((candidate.status = 'queued' AND candidate.run_at <= $1)
       OR (candidate.status = 'running' AND candidate.lease_expires_at < $1))
), claimable AS (
    SELECT due.id FROM jobs AS due
    JOIN ranked ON ranked.id = due.id
    WHERE due.lane = $2
      AND ((due.status = 'queued' AND due.run_at <= $1)
       OR (due.status = 'running' AND due.lease_expires_at < $1))
    ORDER BY ranked.share, due.run_at, due.id
    FOR UPDATE OF due SKIP LOCKED
    LIMIT $3
)
UPDATE jobs SET
    status = 'running',
    attempts = jobs.attempts + 1,
    lease_owner = $4,
    lease_expires_at = $5,
    updated_at = $1
FROM claimable
WHERE jobs.id = claimable.id
RETURNING jobs.id, jobs.tenant_id, jobs.kind, jobs.lane, jobs.status, jobs.params, jobs.result, jobs.error, jobs.attempts, jobs.max_attempts, jobs.dedup_key, jobs.lease_owner, jobs.lease_expires_at, jobs.run_at, jobs.created_at, jobs.updated_at, jobs.trace_parent;

-- name: HeartbeatJob :one
UPDATE jobs SET lease_expires_at = $4, updated_at = $3
WHERE id = $1 AND lease_owner = $2 AND status = 'running' AND lease_expires_at >= $3
RETURNING lease_expires_at;

-- name: CompleteJob :one
UPDATE jobs SET status = 'succeeded', result = $4, lease_owner = NULL, lease_expires_at = NULL, updated_at = $3
WHERE id = $1 AND lease_owner = $2 AND status = 'running' AND lease_expires_at >= $3
RETURNING id, tenant_id, kind, lane, status, params, result, error, attempts, max_attempts, dedup_key, lease_owner, lease_expires_at, run_at, created_at, updated_at, trace_parent;

-- name: FailJob :one
-- $4 (next_status) is 'queued' (retry) or 'failed' (dead-letter), decided by the
-- caller (usecases.Runner.fail); $6 (next_run_at) is only applied on retry.
UPDATE jobs SET
    status = $4,
    error = $5,
    run_at = CASE WHEN $4 = 'queued' THEN $6 ELSE run_at END,
    lease_owner = NULL,
    lease_expires_at = NULL,
    updated_at = $3
WHERE id = $1 AND lease_owner = $2 AND status = 'running' AND lease_expires_at >= $3
RETURNING id, tenant_id, kind, lane, status, params, result, error, attempts, max_attempts, dedup_key, lease_owner, lease_expires_at, run_at, created_at, updated_at, trace_parent;

-- name: CancelJob :one
UPDATE jobs SET status = 'canceled', lease_owner = NULL, lease_expires_at = NULL, updated_at = $2
WHERE id = $1 AND status IN ('queued', 'running')
RETURNING id, tenant_id, kind, lane, status, params, result, error, attempts, max_attempts, dedup_key, lease_owner, lease_expires_at, run_at, created_at, updated_at, trace_parent;

-- name: GetJob :one
SELECT id, tenant_id, kind, lane, status, params, result, error, attempts, max_attempts, dedup_key, lease_owner, lease_expires_at, run_at, created_at, updated_at, trace_parent
FROM jobs WHERE id = $1;

-- name: ListJobsByTenantAndKinds :many
-- a tenant-scoped, kind-filtered listing for feature consumers that
-- surface their own JobKind's rows to admins (DataExport). Newest first.
-- NULLIF($3, 0) makes a zero limit mean "no cap".
SELECT id, tenant_id, kind, lane, status, params, result, error, attempts, max_attempts, dedup_key, lease_owner, lease_expires_at, run_at, created_at, updated_at, trace_parent
FROM jobs
WHERE tenant_id = $1 AND kind = ANY($2::text[])
ORDER BY created_at DESC
LIMIT NULLIF($3::int, 0);

-- name: LaneDepths :many
-- point-in-time queued/running row counts per lane, for the
-- worker's periodic queue-depth/active gauge sampling. Lanes with zero rows
-- of both statuses are simply absent (no GROUP BY output row), matching
-- ports.JobRepository.LaneDepths' documented contract.
SELECT
    lane,
    count(*) FILTER (WHERE status = 'queued')::bigint AS queued,
    count(*) FILTER (WHERE status = 'running')::bigint AS running
FROM jobs
WHERE status IN ('queued', 'running')
GROUP BY lane;

-- name: ListJobsForAdmin :many
-- 絞り込みはすべて省略でき、NULL の引数はその条件を外す。管理コンソールの一覧は頻度が低いので、
-- 条件の組み合わせごとに文を分けず 1 文にする。id を継続の組に含めるのは、同じ瞬間に投入された
-- 2 件がページの境目で落ちたり重複したりしないようにするためである。
SELECT id, tenant_id, kind, lane, status, params, result, error, attempts, max_attempts, dedup_key,
  lease_owner, lease_expires_at, run_at, created_at, updated_at, trace_parent
FROM jobs
WHERE (sqlc.narg(tenant_id)::text IS NULL OR tenant_id = sqlc.narg(tenant_id)::text::uuid)
  AND (sqlc.narg(statuses)::text[] IS NULL OR status = ANY(sqlc.narg(statuses)::text[]))
  AND (sqlc.narg(kinds)::text[] IS NULL OR kind = ANY(sqlc.narg(kinds)::text[]))
  AND (sqlc.narg(lane)::text IS NULL OR lane = sqlc.narg(lane)::text)
  AND (sqlc.narg(before_created_at)::timestamptz IS NULL
    OR (created_at, id) < (sqlc.narg(before_created_at)::timestamptz, sqlc.narg(before_id)::text::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_limit);

-- name: ListJobsForAdminBefore :many
-- prev ページは、基準点より新しい側を古い順の逆走査で limit+1 件だけ読み、呼び出し側が逆順に戻す。
SELECT id, tenant_id, kind, lane, status, params, result, error, attempts, max_attempts, dedup_key,
  lease_owner, lease_expires_at, run_at, created_at, updated_at, trace_parent
FROM jobs
WHERE (sqlc.narg(tenant_id)::text IS NULL OR tenant_id = sqlc.narg(tenant_id)::text::uuid)
  AND (sqlc.narg(statuses)::text[] IS NULL OR status = ANY(sqlc.narg(statuses)::text[]))
  AND (sqlc.narg(kinds)::text[] IS NULL OR kind = ANY(sqlc.narg(kinds)::text[]))
  AND (sqlc.narg(lane)::text IS NULL OR lane = sqlc.narg(lane)::text)
  AND (sqlc.narg(after_created_at)::timestamptz IS NULL
    OR (created_at, id) > (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::text::uuid))
ORDER BY created_at ASC, id ASC
LIMIT sqlc.arg(page_limit);
