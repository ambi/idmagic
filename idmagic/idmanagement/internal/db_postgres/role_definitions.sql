-- name: ListRoleDefinitions :many
SELECT id, tenant_id, name, description, created_at, updated_at FROM role_definitions
WHERE tenant_id=$1 ORDER BY name;

-- name: LockTenantForRoleDefinitions :one
SELECT id FROM tenants WHERE id=$1 FOR UPDATE;

-- name: InsertRoleDefinition :exec
INSERT INTO role_definitions (id, tenant_id, name, description, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: UpdateRoleDefinitionDescription :one
UPDATE role_definitions SET description=$3, updated_at=$4
WHERE tenant_id=$1 AND id=$2
RETURNING id, tenant_id, name, description, created_at, updated_at;

-- name: DeleteRoleDefinition :execrows
DELETE FROM role_definitions WHERE tenant_id=$1 AND id=$2;
