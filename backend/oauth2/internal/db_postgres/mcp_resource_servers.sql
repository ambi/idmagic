-- name: GetMcpResourceServer :one
SELECT tenant_id, id, resource, name, scopes, state, created_at, updated_at, access_token_ttl_seconds, dpop_bound_access_tokens_required, client_id, downstream, scope_descriptions
FROM mcp_resource_servers
WHERE tenant_id = $1 AND id = $2;

-- name: GetMcpResourceServerByResource :one
SELECT tenant_id, id, resource, name, scopes, state, created_at, updated_at, access_token_ttl_seconds, dpop_bound_access_tokens_required, client_id, downstream, scope_descriptions
FROM mcp_resource_servers
WHERE tenant_id = $1 AND resource = $2;

-- name: ListMcpResourceServersByTenant :many
SELECT tenant_id, id, resource, name, scopes, state, created_at, updated_at, access_token_ttl_seconds, dpop_bound_access_tokens_required, client_id, downstream, scope_descriptions
FROM mcp_resource_servers
WHERE tenant_id = $1
ORDER BY resource;

-- name: ListMcpResourceServersByClient :many
SELECT tenant_id, id, resource, name, scopes, state, created_at, updated_at, access_token_ttl_seconds, dpop_bound_access_tokens_required, client_id, downstream, scope_descriptions
FROM mcp_resource_servers
WHERE tenant_id = sqlc.arg(tenant_id) AND client_id = sqlc.arg(client_id)::text
ORDER BY resource;

-- name: UpsertMcpResourceServer :exec
INSERT INTO mcp_resource_servers (tenant_id, id, resource, name, scopes, state, created_at, updated_at, access_token_ttl_seconds, dpop_bound_access_tokens_required, client_id, downstream, scope_descriptions)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
ON CONFLICT (id) DO UPDATE SET
  name = EXCLUDED.name,
  scopes = EXCLUDED.scopes,
  scope_descriptions = EXCLUDED.scope_descriptions,
  access_token_ttl_seconds = EXCLUDED.access_token_ttl_seconds,
  dpop_bound_access_tokens_required = EXCLUDED.dpop_bound_access_tokens_required,
  client_id = EXCLUDED.client_id,
  downstream = EXCLUDED.downstream,
  state = EXCLUDED.state,
  updated_at = EXCLUDED.updated_at;

-- name: DeleteMcpResourceServer :exec
DELETE FROM mcp_resource_servers WHERE tenant_id = $1 AND id = $2;

-- name: UpdateMcpResourceServerIfUnchanged :execrows
UPDATE mcp_resource_servers SET
  name = sqlc.arg(name), scopes = sqlc.arg(scopes),
  scope_descriptions = sqlc.arg(scope_descriptions),
  client_id = sqlc.narg(client_id), downstream = sqlc.narg(downstream),
  dpop_bound_access_tokens_required = sqlc.arg(dpop_bound_access_tokens_required),
  access_token_ttl_seconds = sqlc.arg(access_token_ttl_seconds), state = sqlc.arg(state), updated_at = sqlc.arg(updated_at)
WHERE tenant_id = sqlc.arg(tenant_id) AND id = sqlc.arg(id) AND updated_at = sqlc.arg(expected_updated_at);
