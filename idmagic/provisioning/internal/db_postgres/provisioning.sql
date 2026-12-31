-- name: InsertProvisioningConnection :one
INSERT INTO provisioning_connections (
  application_id, tenant_id, status, base_url, credential_id, auth_method, credential_secret,
  credential_oauth2_token_url, credential_oauth2_client_id, credential_oauth2_scope,
  credential_created_at, credential_rotated_at, capabilities, feature_flags, scope, group_push,
  attribute_mappings, matching, deprovision_policy, rate_limit_per_minute, max_attempts,
  notification_email, quarantine_after_consecutive_failures, health, consecutive_failure_count,
  last_full_sync_at, quarantined_at, quarantine_reason, created_at, updated_at
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,$30)
ON CONFLICT (application_id) DO NOTHING
RETURNING application_id;

-- name: UpdateProvisioningConnectionWithSecret :exec
UPDATE provisioning_connections SET
  status=$3, base_url=$4, credential_id=$5, auth_method=$6, credential_secret=$7,
  credential_oauth2_token_url=$8, credential_oauth2_client_id=$9, credential_oauth2_scope=$10,
  credential_rotated_at=$11, capabilities=$12, feature_flags=$13, scope=$14, group_push=$15,
  attribute_mappings=$16, matching=$17, deprovision_policy=$18, rate_limit_per_minute=$19,
  max_attempts=$20, notification_email=$21, quarantine_after_consecutive_failures=$22, health=$23,
  consecutive_failure_count=$24, last_full_sync_at=$25, quarantined_at=$26, quarantine_reason=$27,
  updated_at=$28
WHERE tenant_id=$1 AND application_id=$2;

-- name: UpdateProvisioningConnection :exec
UPDATE provisioning_connections SET
  status=$3, base_url=$4, capabilities=$5, feature_flags=$6, scope=$7, group_push=$8,
  attribute_mappings=$9, matching=$10, deprovision_policy=$11, rate_limit_per_minute=$12,
  max_attempts=$13, notification_email=$14, quarantine_after_consecutive_failures=$15, health=$16,
  consecutive_failure_count=$17, last_full_sync_at=$18, quarantined_at=$19, quarantine_reason=$20,
  updated_at=$21
WHERE tenant_id=$1 AND application_id=$2;

-- name: LockProvisioningConnection :one
SELECT application_id FROM provisioning_connections WHERE tenant_id=$1 AND application_id=$2 FOR UPDATE;

-- name: FindProvisioningConnection :one
SELECT application_id, tenant_id, status, base_url, credential_id, auth_method,
credential_oauth2_token_url, credential_oauth2_client_id, credential_oauth2_scope,
credential_created_at, credential_rotated_at, capabilities, feature_flags, scope, group_push,
attribute_mappings, matching, deprovision_policy, rate_limit_per_minute, max_attempts,
notification_email, quarantine_after_consecutive_failures, health, consecutive_failure_count,
last_full_sync_at, quarantined_at, quarantine_reason, created_at, updated_at
FROM provisioning_connections WHERE tenant_id=$1 AND application_id=$2;

-- name: GetProvisioningConnectionSecret :one
SELECT credential_secret FROM provisioning_connections WHERE tenant_id=$1 AND application_id=$2;

-- name: DeleteProvisioningConnection :exec
DELETE FROM provisioning_connections WHERE tenant_id=$1 AND application_id=$2;

-- name: ListTenantsWithActiveProvisioningConnections :many
SELECT DISTINCT tenant_id FROM provisioning_connections WHERE status='active' ORDER BY tenant_id;

-- name: ListProvisioningConnectionsByTenant :many
SELECT application_id, tenant_id, status, base_url, credential_id, auth_method,
credential_oauth2_token_url, credential_oauth2_client_id, credential_oauth2_scope,
credential_created_at, credential_rotated_at, capabilities, feature_flags, scope, group_push,
attribute_mappings, matching, deprovision_policy, rate_limit_per_minute, max_attempts,
notification_email, quarantine_after_consecutive_failures, health, consecutive_failure_count,
last_full_sync_at, quarantined_at, quarantine_reason, created_at, updated_at
FROM provisioning_connections WHERE tenant_id=$1 ORDER BY application_id;

-- name: FindRemoteResourceLink :one
SELECT connection_id,tenant_id,source_type,source_id,remote_id,external_id,etag,active,last_synced_version,updated_at
FROM provisioning_remote_links WHERE connection_id=$1 AND source_type=$2 AND source_id=$3;

-- name: ListRemoteResourceLinksByConnection :many
SELECT connection_id,tenant_id,source_type,source_id,remote_id,external_id,etag,active,last_synced_version,updated_at
FROM provisioning_remote_links WHERE tenant_id=$1 AND connection_id=$2 AND source_type=$3 ORDER BY source_id;

-- name: ListRemoteResourceLinksByUser :many
SELECT connection_id,tenant_id,source_type,source_id,remote_id,external_id,etag,active,last_synced_version,updated_at
FROM provisioning_remote_links
WHERE tenant_id=sqlc.arg(tenant_id) AND connection_id = ANY(sqlc.arg(connection_ids)::text[]::uuid[])
  AND source_type='user' AND source_id=sqlc.arg(user_id);

-- name: DeleteRemoteResourceLink :exec
DELETE FROM provisioning_remote_links WHERE connection_id=$1 AND source_type=$2 AND source_id=$3;

-- name: UpsertRemoteResourceLink :exec
INSERT INTO provisioning_remote_links (connection_id, tenant_id, source_type, source_id, remote_id, external_id, etag, active, last_synced_version, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
ON CONFLICT (connection_id, source_type, source_id) DO UPDATE SET
  remote_id=EXCLUDED.remote_id, external_id=EXCLUDED.external_id, etag=EXCLUDED.etag, active=EXCLUDED.active,
  last_synced_version=EXCLUDED.last_synced_version, updated_at=EXCLUDED.updated_at
WHERE provisioning_remote_links.last_synced_version < EXCLUDED.last_synced_version;

-- name: InsertProvisioningTask :one
INSERT INTO provisioning_tasks (id, tenant_id, connection_id, source_type, source_id, source_version, operation, status, job_id, last_error, created_at, updated_at, completed_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
ON CONFLICT (tenant_id, connection_id, source_type, source_id, source_version) DO NOTHING
RETURNING id;

-- name: FindProvisioningTask :one
SELECT id, tenant_id, connection_id, source_type, source_id, source_version, operation, status, job_id, last_error, created_at, updated_at, completed_at
FROM provisioning_tasks WHERE tenant_id=$1 AND id=$2;

-- name: ListProvisioningTasksByConnectionAndStatus :many
SELECT id, tenant_id, connection_id, source_type, source_id, source_version, operation, status, job_id, last_error, created_at, updated_at, completed_at
FROM provisioning_tasks WHERE tenant_id=$1 AND connection_id=$2 AND status=$3 ORDER BY created_at DESC LIMIT $4;

-- name: ListProvisioningTasksByConnection :many
SELECT id, tenant_id, connection_id, source_type, source_id, source_version, operation, status, job_id, last_error, created_at, updated_at, completed_at
FROM provisioning_tasks WHERE tenant_id=$1 AND connection_id=$2 ORDER BY created_at DESC LIMIT $3;

-- name: ListProvisioningTasksByConnectionPage :many
-- First page of ListProvisioningTasks keyset pagination.
-- Empty status/source_type arguments disable that filter.
SELECT id, tenant_id, connection_id, source_type, source_id, source_version, operation, status, job_id, last_error, created_at, updated_at, completed_at
FROM provisioning_tasks
WHERE tenant_id=sqlc.arg(tenant_id) AND connection_id=sqlc.arg(connection_id)
  AND (sqlc.arg(filter_status)::text = '' OR status=sqlc.arg(filter_status)::text)
  AND (sqlc.arg(filter_source_type)::text = '' OR source_type=sqlc.arg(filter_source_type)::text)
ORDER BY created_at DESC, id DESC LIMIT sqlc.arg(page_limit);

-- name: ListProvisioningTasksByConnectionPageAfter :many
-- Continuation page: resumes strictly after the (created_at, id) keyset of
-- the last row the caller saw.
SELECT id, tenant_id, connection_id, source_type, source_id, source_version, operation, status, job_id, last_error, created_at, updated_at, completed_at
FROM provisioning_tasks WHERE tenant_id=$1 AND connection_id=$2
  AND (sqlc.arg(filter_status)::text = '' OR status=sqlc.arg(filter_status)::text)
  AND (sqlc.arg(filter_source_type)::text = '' OR source_type=sqlc.arg(filter_source_type)::text)
  AND (created_at, id) < (sqlc.arg(after_created_at)::timestamptz, sqlc.arg(after_id)::uuid)
ORDER BY created_at DESC, id DESC LIMIT sqlc.arg(page_limit);

-- name: ListProvisioningTasksByConnectionPageBefore :many
SELECT id, tenant_id, connection_id, source_type, source_id, source_version, operation, status, job_id, last_error, created_at, updated_at, completed_at
FROM provisioning_tasks WHERE tenant_id=$1 AND connection_id=$2
  AND (sqlc.arg(filter_status)::text = '' OR status=sqlc.arg(filter_status)::text)
  AND (sqlc.arg(filter_source_type)::text = '' OR source_type=sqlc.arg(filter_source_type)::text)
  AND (created_at, id) > (sqlc.arg(before_created_at)::timestamptz, sqlc.arg(before_id)::uuid)
ORDER BY created_at ASC, id ASC LIMIT sqlc.arg(page_limit);

-- name: ListUnenqueuedProvisioningTasks :many
SELECT id, tenant_id, connection_id, source_type, source_id, source_version, operation, status, job_id, last_error, created_at, updated_at, completed_at
FROM provisioning_tasks WHERE status='pending'
  AND (sqlc.narg(after_created_at)::timestamptz IS NULL OR (created_at, id) > (sqlc.narg(after_created_at)::timestamptz, sqlc.arg(after_id)::uuid))
ORDER BY created_at ASC, id ASC LIMIT sqlc.arg(page_limit);

-- name: AttachProvisioningTaskJob :execrows
UPDATE provisioning_tasks SET job_id=$3,status='in_flight',updated_at=now()
WHERE tenant_id=$1 AND id=$2 AND status='pending'
  AND job_id IS NOT DISTINCT FROM sqlc.narg(previous_job_id)::uuid;

-- name: SuspendProvisioningTask :execrows
UPDATE provisioning_tasks SET status='pending',updated_at=now()
WHERE tenant_id=$1 AND id=$2 AND job_id=$3 AND status='in_flight';

-- name: UpdateProvisioningTaskStatus :execrows
UPDATE provisioning_tasks SET status=$3, last_error=$4, updated_at=now(),
  completed_at = CASE WHEN $3 IN ('succeeded','dead_letter') THEN now() ELSE completed_at END
WHERE tenant_id=$1 AND id=$2 AND status NOT IN ('succeeded','dead_letter');

-- name: RetryDeadLetterProvisioningTask :execrows
UPDATE provisioning_tasks SET status='pending', last_error=NULL, updated_at=now()
WHERE tenant_id=$1 AND id=$2 AND status='dead_letter';

-- name: InsertProvisioningScheduledDeprovision :execrows
INSERT INTO provisioning_scheduled_deprovisions (id, tenant_id, connection_id, user_id, source_version, due_at, status, task_id, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,'scheduled',NULL,$7,$8)
ON CONFLICT (tenant_id, connection_id, user_id) WHERE status = 'scheduled' DO NOTHING;

-- name: CancelProvisioningScheduledDeprovisions :execrows
UPDATE provisioning_scheduled_deprovisions SET status='cancelled', updated_at=sqlc.arg(now)
WHERE tenant_id=sqlc.arg(tenant_id) AND connection_id=sqlc.arg(connection_id) AND user_id=sqlc.arg(user_id)
  AND status='scheduled' AND source_version < sqlc.arg(before_version);

-- name: ListDueProvisioningScheduledDeprovisions :many
SELECT id, tenant_id, connection_id, user_id, source_version, due_at, status, task_id, created_at, updated_at
FROM provisioning_scheduled_deprovisions
WHERE status='scheduled' AND due_at <= sqlc.arg(now)
ORDER BY due_at LIMIT sqlc.arg(page_limit);

-- name: MaterializeProvisioningScheduledDeprovision :one
-- 予約の遷移とプロビジョニングタスクの挿入を一文で行い、取消と競合したときにプロビジョニングタスクだけが残らないようにする。
-- 結果は遷移した予約の件数（0 または 1）である。
WITH materialized AS (
  UPDATE provisioning_scheduled_deprovisions AS s SET status='materialized', task_id=sqlc.arg(task_id), updated_at=sqlc.arg(now)
  WHERE s.tenant_id=sqlc.arg(tenant_id) AND s.id=sqlc.arg(id) AND s.status='scheduled'
  RETURNING s.tenant_id, s.connection_id, s.user_id, s.source_version
), inserted AS (
  INSERT INTO provisioning_tasks (id, tenant_id, connection_id, source_type, source_id, source_version, operation, status, created_at, updated_at)
  SELECT sqlc.arg(task_id), m.tenant_id, m.connection_id, 'user', m.user_id, m.source_version, 'delete', 'pending', sqlc.arg(now), sqlc.arg(now)
  FROM materialized m
  ON CONFLICT ON CONSTRAINT provisioning_tasks_idempotency_unique DO NOTHING
)
SELECT count(*) FROM materialized;

-- name: ListUnsettledProvisioningTasksByConnection :many
-- インクリメンタル同期が User ごとに読む、確定していないか失敗したプロビジョニングタスク。
SELECT id, tenant_id, connection_id, source_type, source_id, source_version, operation, status, job_id, last_error, created_at, updated_at, completed_at
FROM provisioning_tasks
WHERE tenant_id=$1 AND connection_id=$2 AND source_type=$3 AND status <> 'succeeded'
ORDER BY source_id, created_at;

-- name: ListLatestUserStopTasks :many
-- The latest deactivate or delete task of a user per connection, at or after since_version.
SELECT DISTINCT ON (connection_id)
  id, tenant_id, connection_id, source_type, source_id, source_version, operation, status, job_id, last_error, created_at, updated_at, completed_at
FROM provisioning_tasks
WHERE tenant_id=sqlc.arg(tenant_id) AND connection_id = ANY(sqlc.arg(connection_ids)::text[]::uuid[])
  AND source_type='user' AND source_id=sqlc.arg(user_id)
  AND source_version >= sqlc.arg(since_version) AND operation IN ('deactivate','delete')
ORDER BY connection_id, source_version DESC;

-- name: InsertProvisioningFullResync :exec
INSERT INTO provisioning_full_resyncs (id, tenant_id, connection_id, status, total_tasks, succeeded_count, failed_count, started_at, completed_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9);

-- name: InsertProvisioningFullResyncTask :execrows
-- プロビジョニングタスクの挿入とフル同期への関連付けを一文で行う。冪等キーで挿入しなかったときは関連付けもしない。
WITH inserted AS (
  INSERT INTO provisioning_tasks (id, tenant_id, connection_id, source_type, source_id, source_version, operation, status, created_at, updated_at)
  VALUES (sqlc.arg(id), sqlc.arg(tenant_id), sqlc.arg(connection_id), sqlc.arg(source_type), sqlc.arg(source_id), sqlc.arg(source_version),
          sqlc.arg(operation), sqlc.arg(status), sqlc.arg(created_at), sqlc.arg(updated_at))
  ON CONFLICT ON CONSTRAINT provisioning_tasks_idempotency_unique DO NOTHING
  RETURNING id
)
INSERT INTO provisioning_full_resync_tasks (task_id, full_resync_id)
SELECT inserted.id, sqlc.arg(full_resync_id) FROM inserted;

-- name: FindProvisioningFullResyncByTask :one
SELECT r.id, r.tenant_id, r.connection_id, r.status, r.total_tasks, r.succeeded_count, r.failed_count, r.started_at, r.completed_at
FROM provisioning_full_resyncs r
JOIN provisioning_full_resync_tasks m ON m.full_resync_id = r.id
WHERE r.tenant_id=$1 AND m.task_id=$2;

-- name: TallyProvisioningFullResync :one
SELECT count(*) FILTER (WHERE t.status='succeeded')::int AS succeeded,
       count(*) FILTER (WHERE t.status='dead_letter')::int AS failed
FROM provisioning_full_resync_tasks m
JOIN provisioning_tasks t ON t.id = m.task_id
WHERE t.tenant_id=$1 AND m.full_resync_id=$2;

-- name: CompleteProvisioningFullResync :execrows
-- running のときだけ成立させ、同時に完了を判定した呼び出しのうち一つだけが発行する。
UPDATE provisioning_full_resyncs SET status='completed', succeeded_count=$3, failed_count=$4, completed_at=$5
WHERE tenant_id=$1 AND id=$2 AND status='running';
