-- name: FindUserRisk :one
SELECT * FROM user_risks WHERE tenant_id = sqlc.arg(tenant_id) AND user_id = sqlc.arg(user_id);

-- name: RaiseUserRisk :one
-- 水準の最大と理由の和を一つの文で取り、並行する検出のどちらの理由も失わない。変わらなければ行を返さない。
INSERT INTO user_risks AS current (user_id, tenant_id, level, reasons, updated_at)
VALUES (sqlc.arg(user_id), sqlc.arg(tenant_id), sqlc.arg(level), sqlc.arg(reasons), sqlc.arg(updated_at))
ON CONFLICT (user_id) DO UPDATE
SET level = CASE
      WHEN array_position(ARRAY['low', 'medium', 'high'], EXCLUDED.level) > array_position(ARRAY['low', 'medium', 'high'], current.level)
      THEN EXCLUDED.level ELSE current.level END,
    reasons = ARRAY(SELECT DISTINCT reason FROM unnest(current.reasons || EXCLUDED.reasons) AS reason ORDER BY reason),
    updated_at = EXCLUDED.updated_at
WHERE current.tenant_id = EXCLUDED.tenant_id
  AND (array_position(ARRAY['low', 'medium', 'high'], EXCLUDED.level) > array_position(ARRAY['low', 'medium', 'high'], current.level)
    OR NOT EXCLUDED.reasons <@ current.reasons)
RETURNING *;

-- name: ClearUserRisk :one
DELETE FROM user_risks WHERE tenant_id = sqlc.arg(tenant_id) AND user_id = sqlc.arg(user_id) RETURNING *;

-- name: DeleteUserRisk :exec
DELETE FROM user_risks WHERE user_id = sqlc.arg(user_id);
