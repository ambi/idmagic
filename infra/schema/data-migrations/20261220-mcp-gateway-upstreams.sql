BEGIN;

CREATE TABLE IF NOT EXISTS mcp_gateways (
    tenant_id UUID NOT NULL,
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    hosting TEXT NOT NULL CHECK (hosting IN ('managed', 'self_hosted')),
    client_id TEXT NOT NULL,
    upstreams JSONB NOT NULL DEFAULT '[]',
    aggregations JSONB NOT NULL DEFAULT '[]',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT mcp_gateways_tenant_id_fkey
        FOREIGN KEY (tenant_id) REFERENCES tenants(id) ON DELETE RESTRICT,
    CONSTRAINT mcp_gateways_tenant_client_unique UNIQUE (tenant_id, client_id),
    CONSTRAINT mcp_gateways_name_length CHECK (char_length(name) BETWEEN 1 AND 200)
);

CREATE TABLE IF NOT EXISTS mcp_gateway_routes (
    tenant_id UUID NOT NULL,
    gateway_id UUID NOT NULL,
    path TEXT NOT NULL,
    managed BOOLEAN NOT NULL,
    resource_server_id UUID NOT NULL,
    PRIMARY KEY (gateway_id, path),
    CONSTRAINT mcp_gateway_routes_gateway_id_fkey
        FOREIGN KEY (gateway_id) REFERENCES mcp_gateways(id) ON DELETE CASCADE,
    CONSTRAINT mcp_gateway_routes_resource_server_id_fkey
        FOREIGN KEY (resource_server_id) REFERENCES mcp_resource_servers(id) ON DELETE RESTRICT,
    CONSTRAINT mcp_gateway_routes_tenant_resource_server_unique UNIQUE (tenant_id, resource_server_id)
);

CREATE UNIQUE INDEX IF NOT EXISTS mcp_gateway_routes_managed_path_unique
    ON mcp_gateway_routes (tenant_id, path) WHERE managed;

-- Preserve the resource ID as the gateway ID, including the managed gateway DPoP key.
INSERT INTO mcp_gateways (tenant_id, id, name, hosting, client_id, upstreams, aggregations, created_at, updated_at)
SELECT tenant_id, id, name,
       CASE WHEN jsonb_typeof(hosting) = 'object' THEN 'managed' ELSE 'self_hosted' END,
       client_id,
       jsonb_build_array(
           jsonb_build_object('path', id::text, 'resource_server_id', id::text) ||
           CASE WHEN jsonb_typeof(hosting) = 'object' THEN hosting
                WHEN jsonb_typeof(downstream) = 'object' THEN jsonb_build_object('downstream', downstream)
                ELSE '{}'::jsonb END
       ),
       '[]'::jsonb, created_at, updated_at
FROM mcp_resource_servers
WHERE client_id IS NOT NULL AND client_id <> '';

INSERT INTO mcp_gateway_routes (tenant_id, gateway_id, path, managed, resource_server_id)
SELECT tenant_id, id, id::text, hosting = 'managed', id
FROM mcp_gateways;

COMMIT;
