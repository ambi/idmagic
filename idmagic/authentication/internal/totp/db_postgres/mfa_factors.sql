-- name: ListMfaFactorsBySub :many
SELECT user_id, type, secret, secret_key_version, secret_ciphertext, label, created_at, last_used_at, last_used_step
FROM mfa_factors
WHERE user_id = $1
ORDER BY created_at;

-- name: GetMfaFactor :one
SELECT user_id, type, secret, secret_key_version, secret_ciphertext, label, created_at, last_used_at, last_used_step
FROM mfa_factors
WHERE user_id = $1 AND type = $2;

-- name: UpsertMfaFactor :exec
INSERT INTO mfa_factors (user_id, type, secret, secret_key_version, secret_ciphertext, label, created_at, last_used_at, last_used_step)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (user_id, type) DO UPDATE SET
    secret = EXCLUDED.secret,
    secret_key_version = EXCLUDED.secret_key_version,
    secret_ciphertext = EXCLUDED.secret_ciphertext,
    label = EXCLUDED.label,
    last_used_at = EXCLUDED.last_used_at,
    last_used_step = EXCLUDED.last_used_step,
    updated_at = now();

-- name: ConsumeTOTPStep :execrows
-- 比較と記録を一つの文で行い、並行する提示のうち一つだけを成立させる。
UPDATE mfa_factors
SET last_used_step = @step::bigint, last_used_at = @used_at::timestamptz, updated_at = now()
WHERE user_id = @user_id AND type = @type
  AND (last_used_step IS NULL OR last_used_step < @step::bigint);

-- name: DeleteMfaFactor :exec
DELETE FROM mfa_factors WHERE user_id = $1 AND type = $2;

-- name: DeleteMfaFactorsForSub :exec
DELETE FROM mfa_factors WHERE user_id = $1;
