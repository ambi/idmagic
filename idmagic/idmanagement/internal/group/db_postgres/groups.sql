-- name: ListGroupsByTenant :many
SELECT id,tenant_id,name,description,email,attributes,roles,membership_type,created_at,updated_at,name_key,upstream_managed,role_delegation,member_type FROM groups
WHERE tenant_id=$1 ORDER BY name;

-- name: ListGroupsByTenantPage :many
-- First page of ListGroups keyset pagination: stable sort by
-- (name, id) so admins see the pre-existing alphabetical order. A non-empty
-- filter_query keeps groups whose name, email or id contains it
-- (REQ-IDMANAGEMENT-111); the caller escapes LIKE wildcards.
SELECT id,tenant_id,name,description,email,attributes,roles,membership_type,created_at,updated_at,name_key,upstream_managed,role_delegation,member_type FROM groups
WHERE tenant_id=sqlc.arg(tenant_id)
  AND (sqlc.arg(filter_query)::text = '' OR name ILIKE '%' || sqlc.arg(filter_query)::text || '%' ESCAPE '\' OR coalesce(email, '') ILIKE '%' || sqlc.arg(filter_query)::text || '%' ESCAPE '\' OR id::text ILIKE '%' || sqlc.arg(filter_query)::text || '%' ESCAPE '\')
ORDER BY name, id
LIMIT sqlc.arg(page_limit);

-- name: ListGroupsByTenantPageBefore :many
SELECT id,tenant_id,name,description,email,attributes,roles,membership_type,created_at,updated_at,name_key,upstream_managed,role_delegation,member_type FROM groups
WHERE tenant_id=sqlc.arg(tenant_id)
  AND (sqlc.arg(filter_query)::text = '' OR name ILIKE '%' || sqlc.arg(filter_query)::text || '%' ESCAPE '\' OR coalesce(email, '') ILIKE '%' || sqlc.arg(filter_query)::text || '%' ESCAPE '\' OR id::text ILIKE '%' || sqlc.arg(filter_query)::text || '%' ESCAPE '\')
  AND (name, id) < (sqlc.arg(before_name)::text, sqlc.arg(before_id)::uuid)
ORDER BY name DESC, id DESC
LIMIT sqlc.arg(page_limit);

-- name: ListGroupsByTenantPageAfter :many
-- Continuation page: resumes strictly after the (name, id) keyset of the last
-- row the caller saw.
SELECT id,tenant_id,name,description,email,attributes,roles,membership_type,created_at,updated_at,name_key,upstream_managed,role_delegation,member_type FROM groups
WHERE tenant_id=sqlc.arg(tenant_id)
  AND (sqlc.arg(filter_query)::text = '' OR name ILIKE '%' || sqlc.arg(filter_query)::text || '%' ESCAPE '\' OR coalesce(email, '') ILIKE '%' || sqlc.arg(filter_query)::text || '%' ESCAPE '\' OR id::text ILIKE '%' || sqlc.arg(filter_query)::text || '%' ESCAPE '\')
  AND (name, id) > (sqlc.arg(after_name)::text, sqlc.arg(after_id)::uuid)
ORDER BY name, id
LIMIT sqlc.arg(page_limit);

-- name: ListGroupsByTenantPageEnd :many
SELECT id,tenant_id,name,description,email,attributes,roles,membership_type,created_at,updated_at,name_key,upstream_managed,role_delegation,member_type FROM groups
WHERE tenant_id=sqlc.arg(tenant_id)
  AND (sqlc.arg(filter_query)::text = '' OR name ILIKE '%' || sqlc.arg(filter_query)::text || '%' ESCAPE '\' OR coalesce(email, '') ILIKE '%' || sqlc.arg(filter_query)::text || '%' ESCAPE '\' OR id::text ILIKE '%' || sqlc.arg(filter_query)::text || '%' ESCAPE '\')
ORDER BY name DESC, id DESC
LIMIT sqlc.arg(page_limit);

-- name: CountGroupsByTenant :one
SELECT count(*) FROM groups
WHERE tenant_id=sqlc.arg(tenant_id)
  AND (sqlc.arg(filter_query)::text = '' OR name ILIKE '%' || sqlc.arg(filter_query)::text || '%' ESCAPE '\' OR coalesce(email, '') ILIKE '%' || sqlc.arg(filter_query)::text || '%' ESCAPE '\' OR id::text ILIKE '%' || sqlc.arg(filter_query)::text || '%' ESCAPE '\');

-- name: FindGroupByID :one
SELECT id,tenant_id,name,description,email,attributes,roles,membership_type,created_at,updated_at,name_key,upstream_managed,role_delegation,member_type FROM groups
WHERE tenant_id=$1 AND id=$2;

-- name: CreateGroup :exec
INSERT INTO groups (id,tenant_id,name,description,email,attributes,roles,membership_type,created_at,updated_at,name_key,upstream_managed,role_delegation,member_type)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14);

-- name: UpdateGroup :exec
UPDATE groups SET name = @name,name_key = @name_key,description = @description,email = @email,attributes = @attributes,
 roles = @roles,updated_at = @updated_at,upstream_managed=upstream_managed OR @upstream_managed
WHERE tenant_id = @tenant_id AND id = @id;

-- name: SetGroupRoleDelegation :execrows
UPDATE groups SET role_delegation=$3, updated_at=$4 WHERE tenant_id=$1 AND id=$2;

-- name: DeleteGroup :exec
DELETE FROM groups WHERE tenant_id=$1 AND id=$2;

-- name: ListGroupMembersByGroup :many
SELECT gm.group_id,gm.user_id,gm.source,gm.rule_version,gm.created_at
FROM group_members gm JOIN groups g ON g.id=gm.group_id
WHERE g.tenant_id=$1 AND gm.group_id=$2 ORDER BY gm.user_id;

-- name: ListGroupsByUsers :many
SELECT gm.user_id, sqlc.embed(g), COALESCE(dgr.expression, '')::text AS dynamic_expression
FROM groups g JOIN group_members gm ON gm.group_id=g.id
LEFT JOIN dynamic_group_rules dgr ON dgr.group_id=g.id AND dgr.tenant_id=g.tenant_id
WHERE g.tenant_id=sqlc.arg(tenant_id) AND gm.user_id=ANY(sqlc.arg(user_ids)::text[]::uuid[])
  AND ((g.membership_type='manual' AND gm.source='manual')
    OR (g.membership_type='dynamic' AND dgr.enabled AND gm.source='dynamic_rule' AND gm.rule_version=dgr.version))
ORDER BY gm.user_id,g.name,g.id;

-- name: ListRoleNames :many
SELECT DISTINCT jsonb_array_elements_text(roles)::text AS role FROM groups WHERE tenant_id=$1;

-- name: CountGroupMembers :one
-- 人の Group は利用者の成員を、エージェントの Group は Agent の成員を数える。どちらかは常に空である。
SELECT (SELECT count(*) FROM group_members gm JOIN groups g ON g.id=gm.group_id
        WHERE g.tenant_id=$1 AND gm.group_id=$2)
     + (SELECT count(*) FROM group_agent_members gam
        WHERE gam.tenant_id=$1 AND gam.group_id=$2) AS count;

-- name: AddGroupMember :execrows
INSERT INTO group_members (group_id,user_id,source,rule_version,created_at) VALUES ($1,$2,$3,$4,$5)
ON CONFLICT (group_id,user_id) DO NOTHING;

-- name: LockGroupForMembership :execrows
-- 規則の更新は Group の行を排他するので、確定まで規則が変わらない。
SELECT 1 FROM groups WHERE id = $1 FOR KEY SHARE;

-- name: AddDynamicGroupMember :execrows
INSERT INTO group_members (group_id,user_id,source,rule_version,created_at)
SELECT r.group_id, @user_id, 'dynamic_rule', r.version, @created_at
FROM dynamic_group_rules r
WHERE r.group_id = @group_id AND r.enabled AND r.version = @rule_version
ON CONFLICT (group_id,user_id) DO NOTHING;

-- name: RemoveAllGroupMembers :exec
DELETE FROM group_members
WHERE group_id = @group_id
  AND group_id IN (SELECT id FROM groups WHERE tenant_id = @tenant_id AND id = @group_id);

-- name: RemoveGroupMember :execrows
DELETE FROM group_members
WHERE group_id=$2 AND user_id=$3
  AND group_id IN (SELECT id FROM groups WHERE tenant_id=$1 AND id=$2);

-- name: FindDynamicGroupRule :one
SELECT group_id,tenant_id,expression,enabled,version,referenced_attributes,created_at,updated_at FROM dynamic_group_rules WHERE tenant_id=$1 AND group_id=$2;

-- name: ListDynamicGroupRules :many
SELECT group_id FROM dynamic_group_rules WHERE tenant_id=$1 ORDER BY group_id;

-- name: CreateDynamicGroupRule :exec
INSERT INTO dynamic_group_rules (group_id,tenant_id,expression,enabled,version,referenced_attributes,created_at,updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8);

-- name: UpdateDynamicGroupRule :exec
UPDATE dynamic_group_rules SET expression = @expression,enabled = @enabled,version = @version,
 referenced_attributes = @referenced_attributes,updated_at = @updated_at
WHERE tenant_id = @tenant_id AND group_id = @group_id;

-- name: LockGroupForUpdate :one
SELECT id FROM groups WHERE tenant_id = $1 AND id = $2 FOR UPDATE;

-- name: ListGroupAgentMembers :many
SELECT group_id,agent_id,created_at FROM group_agent_members
WHERE tenant_id=$1 AND group_id=$2 ORDER BY agent_id;

-- name: ListGroupIDsByAgent :many
SELECT group_id FROM group_agent_members
WHERE tenant_id=$1 AND agent_id=$2 ORDER BY group_id;

-- name: AddGroupAgentMember :execrows
INSERT INTO group_agent_members (tenant_id,group_id,agent_id,created_at) VALUES ($1,$2,$3,$4)
ON CONFLICT (group_id,agent_id) DO NOTHING;

-- name: RemoveGroupAgentMember :execrows
DELETE FROM group_agent_members WHERE tenant_id=$1 AND group_id=$2 AND agent_id=$3;

-- name: RemoveAgentGroupMemberships :exec
DELETE FROM group_agent_members WHERE tenant_id=$1 AND agent_id=$2;
