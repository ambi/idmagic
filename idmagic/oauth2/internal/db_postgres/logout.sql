-- name: UpsertClientSession :exec
INSERT INTO oauth2_client_sessions (
  tenant_id, sid, client_id, first_issued_at, last_issued_at
) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (tenant_id, sid, client_id) DO UPDATE SET
  last_issued_at = EXCLUDED.last_issued_at;

-- name: ListClientSessionsBySid :many
SELECT tenant_id, sid, client_id, first_issued_at, last_issued_at
FROM oauth2_client_sessions
WHERE tenant_id = $1 AND sid = $2
ORDER BY client_id;

-- name: CreateLogoutNotification :exec
INSERT INTO oauth2_logout_notifications (
    id, tenant_id, sid, client_id, logout_token_jti, target_uri, state,
    attempts, last_error, job_id, created_at, delivered_at,
    subject, issuer, signing_algorithm
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15
);

-- name: LinkLogoutNotificationJob :execrows
-- 別の worker が先に関連付けた通知を変えない。
-- 主体はジョブの引数へ渡し終えたので、通知には残さない。
UPDATE oauth2_logout_notifications SET job_id = @job_id, subject = NULL
WHERE tenant_id = @tenant_id AND id = @id AND state = 'Pending' AND job_id IS NULL;

-- name: ListUndispatchedLogoutNotifications :many
-- 発行者を持たない通知は、ログアウトの要求の中でジョブを投入する旧バージョンが作ったものなので除く。
SELECT id, tenant_id, sid, client_id, logout_token_jti, target_uri, state,
       attempts, last_error, job_id, created_at, delivered_at,
       subject, issuer, signing_algorithm
FROM oauth2_logout_notifications
WHERE state = 'Pending' AND job_id IS NULL AND issuer IS NOT NULL
  AND (created_at, id) > (@after_created_at::timestamptz, @after_id::uuid)
ORDER BY created_at, id
LIMIT @page_limit;

-- name: RecordLogoutNotificationAttempt :execrows
-- 重なった配送が先に確定した結果を上書きしない。
UPDATE oauth2_logout_notifications
SET state = @state, attempts = @attempts, last_error = @last_error, delivered_at = @delivered_at
WHERE tenant_id = @tenant_id AND id = @id AND state = 'Pending';

-- name: FindLogoutNotificationByID :one
SELECT id, tenant_id, sid, client_id, logout_token_jti, target_uri, state,
       attempts, last_error, job_id, created_at, delivered_at,
       subject, issuer, signing_algorithm
FROM oauth2_logout_notifications
WHERE tenant_id = $1 AND id = $2;
