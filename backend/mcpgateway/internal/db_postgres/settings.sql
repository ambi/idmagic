-- name: FindSettings :one
SELECT version, document FROM mcp_gateway_settings WHERE tenant_id=$1;

-- name: FindSettingsVersion :one
SELECT version FROM mcp_gateway_settings WHERE tenant_id=$1;

-- name: InsertSettings :execrows
INSERT INTO mcp_gateway_settings (tenant_id, version, document, updated_by, updated_at)
VALUES ($1, 1, $2, $3, $4)
ON CONFLICT (tenant_id) DO NOTHING;

-- name: UpdateSettings :execrows
UPDATE mcp_gateway_settings SET version=version+1, document=$3, updated_by=$4, updated_at=$5
WHERE tenant_id=$1 AND version=$2;

-- name: SaveSubject :exec
INSERT INTO mcp_gateway_subjects (tenant_id, user_id, subject) VALUES ($1, $2, $3)
ON CONFLICT (tenant_id, user_id) DO NOTHING;

-- name: ListSubjects :many
SELECT user_id, subject FROM mcp_gateway_subjects WHERE tenant_id=$1;

-- name: DeleteSubject :exec
DELETE FROM mcp_gateway_subjects WHERE tenant_id=$1 AND user_id=$2;
