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
INSERT INTO workload_wag_providers (id, tenant_id, name, issuer, issuer_partition, audience_tenant, jwks, policies, enabled, revision)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: UpdateWAGProvider :execrows
UPDATE workload_wag_providers
SET name = $1, jwks = $2, policies = $3, enabled = $4, revision = revision + 1
WHERE tenant_id = $5 AND id = $6 AND revision = $7;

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
