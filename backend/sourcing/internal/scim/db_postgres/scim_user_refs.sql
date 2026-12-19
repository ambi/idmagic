-- name: SaveScimUserRef :exec
INSERT INTO scim_user_refs (tenant_id, scim_id, user_id, source_token_id, source_anchor)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (tenant_id, scim_id) DO UPDATE SET
    user_id=EXCLUDED.user_id,
    updated_at=now();

-- name: FindScimUserRefByScimID :one
SELECT * FROM scim_user_refs WHERE tenant_id = $1 AND scim_id = $2;

-- name: FindScimUserRefByUserID :one
SELECT * FROM scim_user_refs WHERE tenant_id = $1 AND user_id = $2;

-- name: FindScimUserRefByAnchor :one
SELECT * FROM scim_user_refs WHERE tenant_id = $1 AND source_token_id = $2 AND source_anchor = $3 AND source_anchor <> '';

-- name: SetScimUserSourceAnchor :execrows
UPDATE scim_user_refs SET source_anchor = sqlc.arg(source_anchor)
WHERE tenant_id = sqlc.arg(tenant_id) AND scim_id = sqlc.arg(scim_id) AND source_token_id = sqlc.arg(source_token_id)
  AND (source_anchor = '' OR source_anchor = sqlc.arg(source_anchor));

-- name: SetScimUserDelegation :execrows
UPDATE scim_user_refs SET delegation_connector_id = sqlc.arg(delegation_connector_id), delegation_external_id = sqlc.arg(delegation_external_id), delegation_revision = delegation_revision + 1
WHERE tenant_id = sqlc.arg(tenant_id) AND scim_id = sqlc.arg(scim_id) AND delegation_revision = sqlc.arg(delegation_revision);

-- name: DeleteScimUserRef :exec
DELETE FROM scim_user_refs WHERE tenant_id = $1 AND scim_id = $2;

-- name: ListScimUserRefsByUserIDs :many
-- 接続は uuid を text として登録しているが、uuid[] の要素はバイナリで符号化されるため、
-- 配列は text[] で受け取ってから uuid[] にする。
SELECT * FROM scim_user_refs
WHERE tenant_id = sqlc.arg(tenant_id) AND user_id = ANY(sqlc.arg(user_ids)::text[]::uuid[]);
