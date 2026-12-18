BEGIN;

UPDATE mcp_resource_servers AS server
SET access_rules = (
    SELECT COALESCE(jsonb_agg(
        CASE
            WHEN jsonb_typeof(entry.rule -> 'tool') = 'object' THEN
                (entry.rule - ARRAY['condition', 'limits', 'authorization_detail_type', 'requires_approved_operation'])
                || jsonb_build_object(
                    'resource_type', 'idmagic_mcp_operation',
                    'relation', 'invoke',
                    'tool', (entry.rule -> 'tool') - 'resource_id_argument'
                )
            ELSE entry.rule - ARRAY['condition', 'limits', 'authorization_detail_type', 'requires_approved_operation']
        END ORDER BY entry.position
    ), '[]'::jsonb)
    FROM jsonb_array_elements(server.access_rules) WITH ORDINALITY AS entry(rule, position)
);

DELETE FROM authorization_relation_tuples
WHERE resource_type <> 'idmagic_mcp_operation' OR relation NOT IN ('use_read', 'use_reversible', 'use_all');

UPDATE api_tokens
SET scopes = array_remove(array_remove(scopes, 'authorization-detail-types:read'), 'authorization-detail-types:write')
WHERE scopes && ARRAY['authorization-detail-types:read', 'authorization-detail-types:write']::text[];

DROP TABLE IF EXISTS authorization_models;
DROP TABLE IF EXISTS authorization_detail_types;

COMMIT;
