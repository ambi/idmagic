-- name: ListSsfStreamsByTenant :many
SELECT id,tenant_id,direction,event_types,status,created_at,updated_at,audit_event_types,consecutive_failures,first_failure_at,
status_changed_by,status_reason,client_id,events_requested,description,last_verification_at
FROM ssf_streams WHERE tenant_id=$1 ORDER BY created_at;

-- name: FindSsfStreamByID :one
SELECT id,tenant_id,direction,event_types,status,created_at,updated_at,audit_event_types,consecutive_failures,first_failure_at,
status_changed_by,status_reason,client_id,events_requested,description,last_verification_at
FROM ssf_streams WHERE tenant_id=$1 AND id=$2;

-- name: CreateSsfStream :exec
INSERT INTO ssf_streams (id,tenant_id,direction,event_types,status,created_at,updated_at,audit_event_types,
 status_changed_by,status_reason,client_id,events_requested,description)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13);

-- name: LockSsfStream :one
SELECT id FROM ssf_streams WHERE tenant_id=$1 AND id=$2 FOR UPDATE;

-- name: UpdateSsfStreamSettings :exec
UPDATE ssf_streams SET event_types = @event_types,updated_at = @updated_at,audit_event_types = @audit_event_types,
 events_requested = @events_requested,description = @description
WHERE tenant_id = @tenant_id AND id = @id;

-- name: DeleteSsfStream :execrows
DELETE FROM ssf_streams WHERE tenant_id=$1 AND id=$2;

-- name: DeleteSsfStreamUnlessHeld :execrows
DELETE FROM ssf_streams WHERE tenant_id=$1 AND id=$2
  AND NOT (status='disabled' AND status_changed_by IS NOT DISTINCT FROM 'admin');

-- name: ChangeSsfStreamStatus :one
WITH prior AS (
  SELECT p.id,p.status FROM ssf_streams p WHERE p.tenant_id=sqlc.arg(tenant_id) AND p.id=sqlc.arg(id) FOR UPDATE
), changed AS (
  UPDATE ssf_streams s SET
    status=sqlc.arg(status)::text,status_changed_by=sqlc.arg(actor)::text,status_reason=sqlc.arg(reason)::text,
    updated_at=sqlc.arg(now)::timestamptz,
    consecutive_failures=CASE WHEN sqlc.arg(status)::text='enabled' THEN 0 ELSE s.consecutive_failures END,
    first_failure_at=CASE WHEN sqlc.arg(status)::text='enabled' THEN NULL ELSE s.first_failure_at END
  FROM prior
  WHERE s.id=prior.id AND (sqlc.arg(actor)::text='admin'
    OR NOT (s.status='disabled' AND s.status_changed_by IS NOT DISTINCT FROM 'admin'))
  RETURNING s.id,prior.status AS previous_status
), discarded AS (
  DELETE FROM security_event_deliveries d USING changed
  WHERE d.stream_id=changed.id AND sqlc.arg(status)::text='disabled'
    AND d.status IN ('pending','failed') AND NOT (d.set_payload ? 'stream_update')
), resumed AS (
  UPDATE security_event_deliveries d SET next_attempt_at=NULL FROM changed
  WHERE d.stream_id=changed.id AND sqlc.arg(status)::text='enabled' AND changed.previous_status<>'enabled'
    AND d.status IN ('pending','failed')
)
SELECT prior.status AS previous_status,EXISTS (SELECT 1 FROM changed)::boolean AS applied FROM prior;

-- name: ReserveSsfStreamVerification :execrows
UPDATE ssf_streams SET last_verification_at=sqlc.arg(now)::timestamptz
WHERE tenant_id=sqlc.arg(tenant_id) AND id=sqlc.arg(id)
  AND (last_verification_at IS NULL OR last_verification_at<=sqlc.arg(not_after)::timestamptz);

-- name: CountSsfStreamDeliveryFailure :one
UPDATE ssf_streams SET
  consecutive_failures=consecutive_failures+1,
  first_failure_at=COALESCE(first_failure_at,sqlc.arg(now)::timestamptz)
WHERE tenant_id=sqlc.arg(tenant_id) AND id=sqlc.arg(id)
RETURNING (status='enabled' AND consecutive_failures>=sqlc.arg(threshold)::int
  AND sqlc.arg(now)::timestamptz-first_failure_at>=make_interval(secs=>sqlc.arg(min_elapsed_seconds)::float8))::boolean AS exhausted;

-- name: PauseFailingSsfStream :execrows
UPDATE ssf_streams SET
  status='paused',status_changed_by='system',status_reason=sqlc.arg(reason)::text,updated_at=sqlc.arg(now)::timestamptz
WHERE tenant_id=sqlc.arg(tenant_id) AND id=sqlc.arg(id)
  AND status='enabled' AND consecutive_failures>=sqlc.arg(threshold)::int;

-- name: ClearSsfStreamDeliveryFailures :exec
UPDATE ssf_streams SET consecutive_failures=0,first_failure_at=NULL WHERE tenant_id=$1 AND id=$2;
