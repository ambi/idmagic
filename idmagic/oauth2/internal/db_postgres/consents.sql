-- name: GetConsent :one
SELECT user_id, client_id, scopes, created_at, updated_at, granted_at, expires_at, revoked_at
FROM consents
WHERE user_id = sqlc.arg(user_id) AND client_id = sqlc.arg(client_id)
  AND tenant_id = sqlc.arg(tenant_id);

-- name: ListConsentsByTenant :many
SELECT c.user_id, c.client_id, c.scopes, c.created_at, c.updated_at, c.granted_at, c.expires_at, c.revoked_at
FROM consents c
JOIN users u ON c.user_id = u.id
WHERE u.tenant_id = $1 AND c.client_id IS NOT NULL
ORDER BY c.user_id, c.client_id;

-- name: ListConsentsByTenantPage :many
-- First page of ListAdminConsents keyset pagination: the
-- (user_id, client_id) unique index already backs this range scan.
SELECT c.user_id, c.client_id, c.scopes, c.created_at, c.updated_at, c.granted_at, c.expires_at, c.revoked_at
FROM consents c
JOIN users u ON c.user_id = u.id
WHERE u.tenant_id = $1 AND c.client_id IS NOT NULL
ORDER BY c.user_id, c.client_id
LIMIT sqlc.arg(page_limit);

-- name: ListConsentsByTenantPageBefore :many
SELECT c.user_id, c.client_id, c.scopes, c.created_at, c.updated_at, c.granted_at, c.expires_at, c.revoked_at
FROM consents c
JOIN users u ON c.user_id = u.id
WHERE u.tenant_id = $1 AND c.client_id IS NOT NULL
  AND (c.user_id, c.client_id) < (sqlc.arg(before_user_id)::uuid, sqlc.arg(before_client_id)::text)
ORDER BY c.user_id DESC, c.client_id DESC
LIMIT sqlc.arg(page_limit);

-- name: ListConsentsByTenantPageAfter :many
-- Continuation page: resumes strictly after the (user_id, client_id) keyset
-- of the last row the caller saw.
SELECT c.user_id, c.client_id, c.scopes, c.created_at, c.updated_at, c.granted_at, c.expires_at, c.revoked_at
FROM consents c
JOIN users u ON c.user_id = u.id
WHERE u.tenant_id = $1 AND c.client_id IS NOT NULL
  AND (c.user_id, c.client_id) > (sqlc.arg(after_user_id)::uuid, sqlc.arg(after_client_id)::text)
ORDER BY c.user_id, c.client_id
LIMIT sqlc.arg(page_limit);

-- name: GrantConsent :execrows
-- 撤回していない行があれば書かない。使用量を予約した付与だけが、行を新しく占める。
INSERT INTO consents (user_id, client_id, scopes, granted_at, expires_at, revoked_at, tenant_id)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (user_id, client_id) WHERE client_id IS NOT NULL DO UPDATE SET
  scopes = EXCLUDED.scopes,
  granted_at = EXCLUDED.granted_at,
  expires_at = EXCLUDED.expires_at,
  revoked_at = EXCLUDED.revoked_at,
  updated_at = now()
WHERE consents.revoked_at IS NOT NULL;

-- name: RenewConsent :execrows
UPDATE consents SET scopes = @scopes, granted_at = @granted_at, expires_at = @expires_at, updated_at = now()
WHERE user_id = @user_id AND client_id = @client_id AND tenant_id = @tenant_id AND revoked_at IS NULL;

-- name: RevokeConsent :execrows
UPDATE consents SET revoked_at = sqlc.arg(revoked_at), updated_at = sqlc.arg(revoked_at)
WHERE user_id = sqlc.arg(user_id) AND client_id = sqlc.arg(client_id) AND revoked_at IS NULL
  AND tenant_id = sqlc.arg(tenant_id);

-- name: DeleteConsentsForSub :one
-- 本人の同意と Agent への代行を消し、消した行のうち撤回していない行の件数を返す。
WITH deleted AS (
  DELETE FROM consents WHERE user_id = $1 RETURNING revoked_at
)
SELECT count(*) FILTER (WHERE revoked_at IS NULL)::int AS unrevoked FROM deleted;

-- name: GetAgentDelegation :one
SELECT user_id, agent_id, scopes, granted_at, expires_at, revoked_at, last_used_at
FROM consents
WHERE user_id = sqlc.arg(user_id) AND agent_id = sqlc.arg(agent_id)
  AND tenant_id = sqlc.arg(tenant_id);

-- name: ListAgentDelegationsForUser :many
SELECT user_id, agent_id, scopes, granted_at, expires_at, revoked_at, last_used_at
FROM consents
WHERE user_id = sqlc.arg(user_id) AND agent_id IS NOT NULL
  AND tenant_id = sqlc.arg(tenant_id)
ORDER BY agent_id;

-- name: ListDelegationsForAgent :many
SELECT c.user_id, c.agent_id, c.scopes, c.granted_at, c.expires_at, c.revoked_at, c.last_used_at
FROM consents c
JOIN users u ON c.user_id = u.id
JOIN agents a ON c.agent_id = a.id
WHERE a.tenant_id = sqlc.arg(tenant_id) AND u.tenant_id = sqlc.arg(tenant_id)
  AND c.agent_id = sqlc.arg(agent_id)
ORDER BY c.user_id;

-- name: ListAgentDelegationsByTenantPage :many
SELECT c.user_id, c.agent_id, c.scopes, c.granted_at, c.expires_at, c.revoked_at, c.last_used_at
FROM consents c
JOIN users u ON c.user_id = u.id
WHERE u.tenant_id = $1 AND c.agent_id IS NOT NULL
ORDER BY c.user_id, c.agent_id
LIMIT sqlc.arg(page_limit);

-- name: ListAgentDelegationsByTenantPageAfter :many
SELECT c.user_id, c.agent_id, c.scopes, c.granted_at, c.expires_at, c.revoked_at, c.last_used_at
FROM consents c
JOIN users u ON c.user_id = u.id
WHERE u.tenant_id = $1 AND c.agent_id IS NOT NULL
  AND (c.user_id, c.agent_id) > (sqlc.arg(after_user_id)::uuid, sqlc.arg(after_agent_id)::uuid)
ORDER BY c.user_id, c.agent_id
LIMIT sqlc.arg(page_limit);

-- name: ListAgentDelegationsByTenantPageBefore :many
SELECT c.user_id, c.agent_id, c.scopes, c.granted_at, c.expires_at, c.revoked_at, c.last_used_at
FROM consents c
JOIN users u ON c.user_id = u.id
WHERE u.tenant_id = $1 AND c.agent_id IS NOT NULL
  AND (c.user_id, c.agent_id) < (sqlc.arg(before_user_id)::uuid, sqlc.arg(before_agent_id)::uuid)
ORDER BY c.user_id DESC, c.agent_id DESC
LIMIT sqlc.arg(page_limit);

-- name: GrantAgentDelegation :execrows
-- 撤回していない行があれば書かない。使用量を予約した付与だけが、行を新しく占める。
INSERT INTO consents (user_id, agent_id, scopes, granted_at, expires_at, revoked_at, tenant_id)
VALUES ($1, $2, $3, $4, $5, NULL, $6)
ON CONFLICT (user_id, agent_id) WHERE agent_id IS NOT NULL DO UPDATE SET
  scopes = EXCLUDED.scopes,
  granted_at = EXCLUDED.granted_at,
  expires_at = EXCLUDED.expires_at,
  revoked_at = NULL,
  updated_at = now()
WHERE consents.revoked_at IS NOT NULL;

-- name: RenewAgentDelegation :execrows
UPDATE consents SET scopes = @scopes, granted_at = @granted_at, expires_at = @expires_at, updated_at = now()
WHERE user_id = @user_id AND agent_id = @agent_id AND tenant_id = @tenant_id AND revoked_at IS NULL;

-- name: RevokeAgentDelegation :execrows
UPDATE consents SET revoked_at = sqlc.arg(revoked_at), updated_at = sqlc.arg(revoked_at)
WHERE user_id = sqlc.arg(user_id) AND agent_id = sqlc.arg(agent_id) AND revoked_at IS NULL
  AND tenant_id = sqlc.arg(tenant_id);

-- name: TouchAgentDelegation :exec
UPDATE consents SET last_used_at = sqlc.arg(last_used_at)
WHERE user_id = sqlc.arg(user_id) AND agent_id = sqlc.arg(agent_id)
  AND tenant_id = sqlc.arg(tenant_id);
