-- name: InsertRiskySignIn :exec
INSERT INTO risky_sign_ins (id, tenant_id, user_id, session_id, detected_at, risk_level, risk_signals, ip, user_agent,
  device_hash, network_hash, country_hash, asn_hash, country_code)
VALUES (sqlc.arg(id), sqlc.arg(tenant_id), sqlc.arg(user_id), sqlc.arg(session_id), sqlc.arg(detected_at),
  sqlc.arg(risk_level), sqlc.arg(risk_signals), sqlc.arg(ip), sqlc.arg(user_agent), sqlc.arg(device_hash), sqlc.arg(network_hash),
  sqlc.arg(country_hash), sqlc.arg(asn_hash), sqlc.arg(country_code));

-- name: FindRiskySignIn :one
SELECT * FROM risky_sign_ins WHERE tenant_id = sqlc.arg(tenant_id) AND id = sqlc.arg(id);

-- name: FindRiskySignInForUpdate :one
-- 並行する確認を直列にし、状態と見慣れた性質が別々の確認の結果にならないようにする。
SELECT * FROM risky_sign_ins WHERE tenant_id = sqlc.arg(tenant_id) AND id = sqlc.arg(id) FOR UPDATE;

-- name: ListRiskySignIns :many
SELECT * FROM risky_sign_ins
WHERE tenant_id = sqlc.arg(tenant_id)
  AND (sqlc.narg(state)::text IS NULL OR state = sqlc.narg(state)::text)
  AND (sqlc.narg(after_detected_at)::timestamptz IS NULL
    OR (detected_at, id) < (sqlc.narg(after_detected_at)::timestamptz, sqlc.narg(after_id)::text::uuid))
ORDER BY detected_at DESC, id DESC
LIMIT sqlc.arg(page_limit);

-- name: ListRiskySignInsBefore :many
-- 基準点より新しい側を古い順の逆走査で読み、呼び出し側が逆順に戻す。
SELECT * FROM risky_sign_ins
WHERE tenant_id = sqlc.arg(tenant_id)
  AND (sqlc.narg(state)::text IS NULL OR state = sqlc.narg(state)::text)
  AND (sqlc.narg(before_detected_at)::timestamptz IS NULL
    OR (detected_at, id) > (sqlc.narg(before_detected_at)::timestamptz, sqlc.narg(before_id)::text::uuid))
ORDER BY detected_at ASC, id ASC
LIMIT sqlc.arg(page_limit);

-- name: CountRiskySignIns :one
SELECT count(*) FROM risky_sign_ins
WHERE tenant_id = sqlc.arg(tenant_id)
  AND (sqlc.narg(state)::text IS NULL OR state = sqlc.narg(state)::text);

-- name: ReviewRiskySignIn :one
UPDATE risky_sign_ins
SET state = sqlc.arg(state), reviewed_by_user_id = sqlc.arg(reviewer_id)::text::uuid, reviewed_at = sqlc.arg(reviewed_at)::timestamptz
WHERE tenant_id = sqlc.arg(tenant_id) AND id = sqlc.arg(id)
RETURNING *;

-- name: DeleteFamiliarProperty :exec
DELETE FROM familiar_sign_in_properties
WHERE tenant_id = sqlc.arg(tenant_id) AND user_id = sqlc.arg(user_id) AND kind = sqlc.arg(kind) AND value_hash = sqlc.arg(value_hash);

-- name: DeleteRiskySignInsForUser :exec
DELETE FROM risky_sign_ins WHERE user_id = sqlc.arg(user_id);

-- name: DeleteRiskySignInsDetectedBefore :execrows
DELETE FROM risky_sign_ins WHERE detected_at < sqlc.arg(cutoff);
