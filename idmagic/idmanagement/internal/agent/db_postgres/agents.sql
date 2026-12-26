-- name: ListAgentsByTenant :many
SELECT id,tenant_id,name,description,kind,owner_user_id,owner_group_id,status,
created_at,updated_at,disabled_at,killed_at,name_key FROM agents
WHERE tenant_id=$1 ORDER BY name;

-- name: DeleteClientCredentialBindings :exec
DELETE FROM agent_credential_bindings b USING agents a
WHERE b.agent_id = a.id AND a.tenant_id = $1 AND b.client_id = $2;

-- name: ListAgentsByTenantPage :many
-- First page of ListAgents keyset pagination: stable sort
-- by (name, id) so admins see the pre-existing alphabetical order.
SELECT id,tenant_id,name,description,kind,owner_user_id,owner_group_id,status,
created_at,updated_at,disabled_at,killed_at,name_key FROM agents
WHERE tenant_id=$1
ORDER BY name, id
LIMIT sqlc.arg(page_limit);

-- name: ListAgentsByTenantPageBefore :many
SELECT id,tenant_id,name,description,kind,owner_user_id,owner_group_id,status,
created_at,updated_at,disabled_at,killed_at,name_key FROM agents
WHERE tenant_id=$1
  AND (name, id) < (sqlc.arg(before_name)::text, sqlc.arg(before_id)::uuid)
ORDER BY name DESC, id DESC
LIMIT sqlc.arg(page_limit);

-- name: ListAgentsByTenantPageAfter :many
-- Continuation page: resumes strictly after the (name, id) keyset of the
-- last row the caller saw.
SELECT id,tenant_id,name,description,kind,owner_user_id,owner_group_id,status,
created_at,updated_at,disabled_at,killed_at,name_key FROM agents
WHERE tenant_id=$1
  AND (name, id) > (sqlc.arg(after_name)::text, sqlc.arg(after_id)::uuid)
ORDER BY name, id
LIMIT sqlc.arg(page_limit);

-- name: ListAgentsByTenantPageEnd :many
SELECT id,tenant_id,name,description,kind,owner_user_id,owner_group_id,status,
created_at,updated_at,disabled_at,killed_at,name_key FROM agents
WHERE tenant_id=$1
ORDER BY name DESC, id DESC
LIMIT sqlc.arg(page_limit);

-- name: CountAgentsByTenant :one
SELECT count(*) FROM agents WHERE tenant_id=$1;

-- name: FindAgentByID :one
SELECT id,tenant_id,name,description,kind,owner_user_id,owner_group_id,status,
created_at,updated_at,disabled_at,killed_at,name_key FROM agents
WHERE tenant_id=$1 AND id=$2;

-- name: FindAgentByIDForUpdate :one
-- Update が最新の値へ変更を当てるまで、ほかの書き込みを待たせる。
SELECT id,tenant_id,name,description,kind,owner_user_id,owner_group_id,status,
created_at,updated_at,disabled_at,killed_at,name_key FROM agents
WHERE tenant_id=$1 AND id=$2
FOR UPDATE;

-- name: FindAgentByClientID :one
SELECT id,tenant_id,name,description,kind,owner_user_id,owner_group_id,status,
created_at,updated_at,disabled_at,killed_at,name_key FROM agents
WHERE agents.tenant_id=$1 AND id IN (
  SELECT agent_id FROM agent_credential_bindings WHERE tenant_id=$1 AND client_id=$2
) LIMIT 1;

-- name: SaveAgent :exec
INSERT INTO agents (id,tenant_id,name,description,kind,owner_user_id,status,
 created_at,updated_at,disabled_at,killed_at,name_key,owner_group_id)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
ON CONFLICT (id) DO UPDATE SET name=EXCLUDED.name,name_key=EXCLUDED.name_key,description=EXCLUDED.description,
 kind=EXCLUDED.kind,owner_user_id=EXCLUDED.owner_user_id,owner_group_id=EXCLUDED.owner_group_id,status=EXCLUDED.status,
 updated_at=EXCLUDED.updated_at,disabled_at=EXCLUDED.disabled_at,killed_at=EXCLUDED.killed_at;

-- name: DeleteAgent :exec
DELETE FROM agents WHERE tenant_id=$1 AND id=$2;

-- name: ListAgentBindingsByAgent :many
SELECT b.agent_id,b.client_id,b.created_at
FROM agent_credential_bindings b JOIN agents a ON a.id=b.agent_id
WHERE a.tenant_id=$1 AND b.agent_id=$2 ORDER BY b.client_id;

-- name: AddAgentBinding :execrows
INSERT INTO agent_credential_bindings (agent_id,client_id,created_at,tenant_id)
VALUES ($1,$2,$3,(SELECT tenant_id FROM agents WHERE id=$1))
ON CONFLICT DO NOTHING;

-- name: RemoveAgentBinding :execrows
DELETE FROM agent_credential_bindings
WHERE tenant_id=$1 AND agent_id=$2 AND client_id=$3;
