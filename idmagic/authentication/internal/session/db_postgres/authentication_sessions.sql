-- name: CreateAuthenticationSession :exec
INSERT INTO authentication_sessions (
    id, tenant_id, user_id, auth_time, amr, acr, authentication_pending,
    pending_purpose, enrollment_deadline, enrollment_bypass_id, step_up_at,
    sign_in_risk_level, sign_in_risk_signals, expires_at, last_seen_at, updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, now(), now()
);

-- name: UpdateAuthenticationSession :exec
-- サインインのリスクは一次認証の時点の値で、セッションの寿命の間変えないので更新しない。失効は
-- RevokeAuthenticationSession だけが書く。
UPDATE authentication_sessions SET
    amr = sqlc.arg(amr),
    acr = sqlc.arg(acr),
    authentication_pending = sqlc.arg(authentication_pending),
    pending_purpose = sqlc.arg(pending_purpose),
    enrollment_deadline = sqlc.arg(enrollment_deadline),
    enrollment_bypass_id = sqlc.arg(enrollment_bypass_id),
    step_up_at = sqlc.arg(step_up_at),
    expires_at = sqlc.arg(expires_at),
    updated_at = now()
WHERE id = sqlc.arg(id) AND tenant_id = sqlc.arg(tenant_id);

-- name: FindActiveAuthenticationSession :one
-- 認証解決用の fail-closed lookup。tenant_id / revoked_at / expires_at を DB 層で検証し、
-- 別 tenant または失効・期限切れの行を返さない。
SELECT id, tenant_id, user_id, auth_time, amr, acr, authentication_pending,
       pending_purpose, enrollment_deadline, enrollment_bypass_id, step_up_at,
       sign_in_risk_level, sign_in_risk_signals, expires_at, last_seen_at, revoked_at, revoke_reason
FROM authentication_sessions
WHERE id = $1 AND tenant_id = $2 AND revoked_at IS NULL AND expires_at > $3;

-- name: FindActiveAuthenticationSessionForUpdate :one
SELECT id, tenant_id, user_id, auth_time, amr, acr, authentication_pending,
       pending_purpose, enrollment_deadline, enrollment_bypass_id, step_up_at,
       sign_in_risk_level, sign_in_risk_signals, expires_at, last_seen_at, revoked_at, revoke_reason
FROM authentication_sessions
WHERE id = $1 AND tenant_id = $2 AND revoked_at IS NULL AND expires_at > $3
FOR UPDATE;

-- name: FindOwnedAuthenticationSession :one
-- revoked/expired を含む所有者確認用 lookup。self-service revoke の idempotency 判定に使う。
SELECT id, tenant_id, user_id, auth_time, amr, acr, authentication_pending,
       pending_purpose, enrollment_deadline, enrollment_bypass_id, step_up_at,
       sign_in_risk_level, sign_in_risk_signals, expires_at, last_seen_at, revoked_at, revoke_reason
FROM authentication_sessions
WHERE id = $1 AND tenant_id = $2 AND user_id = $3;

-- name: RevokeAuthenticationSession :execrows
-- revoked_at / revoke_reason は初回だけ確定する idempotent tombstone。更新した行数で、
-- この呼び出しが失効させたかを返す。並行の失効は行の更新で直列になり、一つだけが 1 を受け取る。
UPDATE authentication_sessions
SET revoked_at = $4,
    revoke_reason = $3,
    updated_at = now()
WHERE id = $1 AND tenant_id = $2 AND revoked_at IS NULL;

-- name: CountActiveAuthenticationSessions :one
-- active_sessions の再集計。authentication_sessions_active_tenant_idx を使う。
SELECT count(*) FROM authentication_sessions
WHERE tenant_id = $1 AND revoked_at IS NULL AND expires_at > $2;

-- name: TouchAuthenticationSession :exec
-- LoginSessionTouchInterval 未満の再 touch は更新しない粗粒度な条件更新。
UPDATE authentication_sessions
SET last_seen_at = $3,
    updated_at = now()
WHERE id = $1 AND tenant_id = $2 AND last_seen_at < $4;

-- name: ListActiveAuthenticationSessionsByUser :many
-- 一覧は全件を返す。index (tenant_id, user_id, auth_time DESC, id DESC) を使う。
SELECT id, tenant_id, user_id, auth_time, amr, acr, authentication_pending,
       pending_purpose, enrollment_deadline, enrollment_bypass_id, step_up_at,
       sign_in_risk_level, sign_in_risk_signals, expires_at, last_seen_at, revoked_at, revoke_reason
FROM authentication_sessions
WHERE tenant_id = $1 AND user_id = $2 AND revoked_at IS NULL
  AND expires_at > $3 AND authentication_pending = FALSE
ORDER BY auth_time DESC, id DESC;

-- name: ListAuthenticationSessionsToRevoke :many
-- 一括の失効が次に終わらせる分。残すセッションを件数で切る前に除くので、0 件は終わりを表す。
SELECT id, tenant_id, user_id, auth_time, amr, acr, authentication_pending,
       pending_purpose, enrollment_deadline, enrollment_bypass_id, step_up_at,
       sign_in_risk_level, sign_in_risk_signals, expires_at, last_seen_at, revoked_at, revoke_reason
FROM authentication_sessions
WHERE tenant_id = sqlc.arg(tenant_id) AND user_id = sqlc.arg(user_id) AND revoked_at IS NULL
  AND expires_at > sqlc.arg(expires_at) AND authentication_pending = FALSE
  AND (sqlc.narg(keep_id)::uuid IS NULL OR id <> sqlc.narg(keep_id)::uuid)
ORDER BY auth_time DESC, id DESC
LIMIT sqlc.arg(batch_size);

-- name: DeleteAllAuthenticationSessionsForUser :exec
-- anonymize cascade から呼ばれる物理削除 (tombstone ではなく erasure)。
DELETE FROM authentication_sessions WHERE tenant_id = $1 AND user_id = $2;

-- name: DeleteExpiredAuthenticationSessionsBatch :execrows
-- housekeeping cleanup。primary key を選んで小 batch で削除する。
DELETE FROM authentication_sessions AS outer_row
WHERE outer_row.id IN (
    SELECT s.id FROM authentication_sessions AS s WHERE s.expires_at < $1 LIMIT $2
);
