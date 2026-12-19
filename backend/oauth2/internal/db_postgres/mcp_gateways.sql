-- name: GetMcpGateway :one
SELECT tenant_id, id, name, hosting, client_id, upstreams, aggregations, created_at, updated_at
FROM mcp_gateways
WHERE tenant_id = $1 AND id = $2;

-- name: GetMcpGatewayByClientID :one
SELECT tenant_id, id, name, hosting, client_id, upstreams, aggregations, created_at, updated_at
FROM mcp_gateways
WHERE tenant_id = $1 AND client_id = $2;

-- name: GetManagedMcpGatewayByPath :one
SELECT g.tenant_id, g.id, g.name, g.hosting, g.client_id, g.upstreams, g.aggregations, g.created_at, g.updated_at
FROM mcp_gateways AS g
JOIN mcp_gateway_routes AS r ON r.gateway_id = g.id
WHERE r.tenant_id = $1 AND r.path = $2 AND r.managed;

-- name: GetMcpGatewayByResourceServer :one
SELECT g.tenant_id, g.id, g.name, g.hosting, g.client_id, g.upstreams, g.aggregations, g.created_at, g.updated_at
FROM mcp_gateways AS g
JOIN mcp_gateway_routes AS r ON r.gateway_id = g.id
WHERE r.tenant_id = $1 AND r.resource_server_id = $2;

-- name: ListMcpGatewaysByTenant :many
SELECT tenant_id, id, name, hosting, client_id, upstreams, aggregations, created_at, updated_at
FROM mcp_gateways
WHERE tenant_id = $1
ORDER BY name, id;

-- name: InsertMcpGateway :exec
INSERT INTO mcp_gateways (tenant_id, id, name, hosting, client_id, upstreams, aggregations, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: UpdateMcpGatewayIfUnchanged :execrows
UPDATE mcp_gateways SET
  name = sqlc.arg(name), client_id = sqlc.arg(client_id), upstreams = sqlc.arg(upstreams),
  aggregations = sqlc.arg(aggregations), updated_at = sqlc.arg(updated_at)
WHERE tenant_id = sqlc.arg(tenant_id) AND id = sqlc.arg(id) AND updated_at = sqlc.arg(expected_updated_at);

-- name: DeleteMcpGatewayRoutes :exec
DELETE FROM mcp_gateway_routes WHERE tenant_id = $1 AND gateway_id = $2;

-- name: InsertMcpGatewayRoute :exec
INSERT INTO mcp_gateway_routes (tenant_id, gateway_id, path, managed, resource_server_id)
VALUES ($1, $2, $3, $4, $5);

-- name: DeleteMcpGateway :exec
DELETE FROM mcp_gateways WHERE tenant_id = $1 AND id = $2;
