-- name: GetWAGSettings :one
SELECT * FROM workload_wag_settings WHERE tenant_id = $1;

-- name: EnsureWAGSettings :exec
INSERT INTO workload_wag_settings (tenant_id) VALUES ($1) ON CONFLICT DO NOTHING;

-- name: LockWAGSettingsForProviderCreation :exec
SELECT 1 FROM workload_wag_settings WHERE tenant_id = $1 FOR NO KEY UPDATE;

-- name: ShareWAGSettings :one
SELECT * FROM workload_wag_settings WHERE tenant_id = $1 FOR SHARE;

-- name: SetWAGSettings :one
INSERT INTO workload_wag_settings (tenant_id, enabled, revision)
VALUES ($1, $2, 1)
ON CONFLICT (tenant_id) DO UPDATE SET
    enabled = excluded.enabled,
    revision = workload_wag_settings.revision + (workload_wag_settings.enabled <> excluded.enabled)::integer
RETURNING *;

-- name: ListWAGProviders :many
SELECT * FROM workload_wag_providers WHERE tenant_id = $1 ORDER BY id;

-- name: FindWAGProvidersByIssuer :many
SELECT * FROM workload_wag_providers WHERE tenant_id = $1 AND issuer = $2 ORDER BY id;

-- name: FindWAGProvider :one
SELECT * FROM workload_wag_providers WHERE tenant_id = $1 AND id = $2;

-- name: ShareWAGProvider :one
SELECT * FROM workload_wag_providers WHERE tenant_id = $1 AND id = $2 FOR SHARE;

-- name: CreateWAGProvider :exec
INSERT INTO workload_wag_providers (id, tenant_id, name, issuer, profile, issuer_partition, audience_tenant, jwks, jwks_uri, identity_claim, enabled, revision)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12);

-- name: UpdateWAGProvider :execrows
UPDATE workload_wag_providers
SET name = $1, jwks = $2, jwks_uri = $3, enabled = $4, revision = revision + 1
WHERE tenant_id = $5 AND id = $6 AND revision = $7;

-- name: AdvanceWAGProviderRevision :execrows
UPDATE workload_wag_providers SET revision = revision + 1 WHERE tenant_id = $1 AND id = $2;

-- name: AdvanceWAGProviderRevisionByLink :execrows
UPDATE workload_wag_providers SET revision = revision + 1
WHERE id = (SELECT l.provider_id FROM workload_wag_agent_links AS l WHERE l.tenant_id = $1 AND l.id = $2);

-- name: ListWAGAgentLinks :many
SELECT * FROM workload_wag_agent_links
WHERE tenant_id = $1
    AND (sqlc.narg(provider_id)::uuid IS NULL OR provider_id = sqlc.narg(provider_id))
    AND (sqlc.narg(agent_id)::uuid IS NULL OR agent_id = sqlc.narg(agent_id))
ORDER BY created_at, id;

-- name: ListWAGAgentLinksForSubject :many
SELECT * FROM workload_wag_agent_links
WHERE tenant_id = $1 AND provider_id = $2 AND (subject = sqlc.arg(external_subject)::text OR claims IS NOT NULL);

-- name: CreateWAGAgentLink :exec
INSERT INTO workload_wag_agent_links (id, tenant_id, provider_id, agent_id, subject, claims, match_key, enabled, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: UpdateWAGAgentLink :one
UPDATE workload_wag_agent_links
SET agent_id = COALESCE(sqlc.narg(agent_id), agent_id), enabled = COALESCE(sqlc.narg(enabled), enabled), updated_at = $3
WHERE tenant_id = $1 AND id = $2
RETURNING *;

-- name: DeleteWAGAgentLink :one
DELETE FROM workload_wag_agent_links WHERE tenant_id = $1 AND id = $2 RETURNING *;

-- name: ReserveWAGRedemption :execrows
INSERT INTO workload_wag_redemptions (tenant_id, replay_key, expires_at)
VALUES ($1, $2, $3)
ON CONFLICT (tenant_id, replay_key) DO UPDATE SET expires_at = excluded.expires_at
WHERE workload_wag_redemptions.expires_at <= sqlc.arg(checked_at);

-- name: DeleteExpiredWAGRedemptions :execrows
DELETE FROM workload_wag_redemptions AS r
WHERE (r.tenant_id, r.replay_key) IN (
    SELECT d.tenant_id, d.replay_key FROM workload_wag_redemptions AS d
    WHERE d.expires_at <= sqlc.arg(cutoff)
    ORDER BY d.expires_at LIMIT sqlc.arg(batch_limit)
    FOR UPDATE SKIP LOCKED
);
