-- name: GetRefreshTokenByHash :one
SELECT r.id::text AS id, r.hash, r.family_id::text AS family_id, COALESCE(r.parent_id::text, '') AS parent_id, r.client_id, r.user_id,
  r.scopes, r.issued_at, r.expires_at, r.absolute_expires_at, r.revoked, r.rotated, r.sender_constraint,
  COALESCE(r.sid::text, '') AS sid, r.resource, r.auth_time, r.amr, r.acr, r.tenant_id
FROM refresh_tokens r
WHERE r.hash = $1;

-- name: InsertRefreshToken :exec
INSERT INTO refresh_tokens (
  id, hash, family_id, parent_id, client_id, user_id, scopes, issued_at,
  expires_at, absolute_expires_at, revoked, rotated, sender_constraint, sid, resource,
  auth_time, amr, acr, tenant_id
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, NULLIF($13, 'null')::jsonb, $14, $15,
  $16, $17, $18, $19
);

-- name: RevokeRefreshTokensBySid :execrows
UPDATE refresh_tokens
SET revoked = TRUE, updated_at = now()
WHERE tenant_id = $1 AND sid = $2 AND revoked = FALSE;

-- name: GetRefreshTokenRotationState :one
SELECT rotated, revoked
FROM refresh_tokens
WHERE id = $1
FOR UPDATE;

-- name: MarkRefreshTokenRotated :exec
UPDATE refresh_tokens
SET rotated = TRUE, updated_at = now()
WHERE id = $1;

-- name: RevokeRefreshTokenFamily :many
-- revoked = FALSE の行だけを対象にし、この呼び出しで新たに失効させた id を返す。
-- 既に revoked だった行を対象から外すことで、繰り返し呼んでも同じ id を返さない。
UPDATE refresh_tokens
SET revoked = TRUE, updated_at = now()
WHERE family_id = $1 AND revoked = FALSE
RETURNING id::text;

-- name: RevokeRefreshTokensForGrant :many
UPDATE refresh_tokens
SET revoked = TRUE, updated_at = now()
WHERE tenant_id = $1 AND user_id = $2 AND client_id = $3 AND revoked = FALSE
RETURNING id::text;

-- name: DeleteRefreshTokensForSub :exec
DELETE FROM refresh_tokens
WHERE user_id = $1;
