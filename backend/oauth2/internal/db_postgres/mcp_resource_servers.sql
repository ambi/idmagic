-- name: GetMcpResourceServer :one
SELECT tenant_id, id, resource, name, scopes, access_rules, state, created_at, updated_at, scope_hints, ai_application_ids, access_token_ttl_seconds, dpop_bound_access_tokens_required
FROM mcp_resource_servers
WHERE tenant_id = $1 AND id = $2;

-- name: GetMcpResourceServerByResource :one
SELECT tenant_id, id, resource, name, scopes, access_rules, state, created_at, updated_at, scope_hints, ai_application_ids, access_token_ttl_seconds, dpop_bound_access_tokens_required
FROM mcp_resource_servers
WHERE tenant_id = $1 AND resource = $2;

-- name: ListMcpResourceServersByTenant :many
SELECT tenant_id, id, resource, name, scopes, access_rules, state, created_at, updated_at, scope_hints, ai_application_ids, access_token_ttl_seconds, dpop_bound_access_tokens_required
FROM mcp_resource_servers
WHERE tenant_id = $1
ORDER BY resource;

-- name: UpsertMcpResourceServer :exec
INSERT INTO mcp_resource_servers (tenant_id, id, resource, name, scopes, access_rules, state, created_at, updated_at, scope_hints, ai_application_ids, access_token_ttl_seconds, dpop_bound_access_tokens_required)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
ON CONFLICT (id) DO UPDATE SET
  name = EXCLUDED.name,
  scopes = EXCLUDED.scopes,
  scope_hints = EXCLUDED.scope_hints,
  access_rules = EXCLUDED.access_rules,
  ai_application_ids = EXCLUDED.ai_application_ids,
  access_token_ttl_seconds = EXCLUDED.access_token_ttl_seconds,
  dpop_bound_access_tokens_required = EXCLUDED.dpop_bound_access_tokens_required,
  state = EXCLUDED.state,
  updated_at = EXCLUDED.updated_at;

-- name: DeleteMcpResourceServer :exec
DELETE FROM mcp_resource_servers WHERE tenant_id = $1 AND id = $2;

-- name: UpdateMcpResourceServerIfUnchanged :execrows
UPDATE mcp_resource_servers SET
  name = sqlc.arg(name), scopes = sqlc.arg(scopes),
  scope_hints = sqlc.arg(scope_hints),
  dpop_bound_access_tokens_required = sqlc.arg(dpop_bound_access_tokens_required),
  access_rules = sqlc.arg(access_rules), ai_application_ids = sqlc.arg(ai_application_ids), access_token_ttl_seconds = sqlc.arg(access_token_ttl_seconds), state = sqlc.arg(state), updated_at = sqlc.arg(updated_at)
WHERE tenant_id = sqlc.arg(tenant_id) AND id = sqlc.arg(id) AND updated_at = sqlc.arg(expected_updated_at);
