-- name: LockDynamicMembershipsShared :exec
-- 規則を読む User の変更が確定まで取り、全件の再評価に自分の確定を待たせる。
SELECT pg_advisory_xact_lock_shared(hashtextextended('dynamic_memberships:' || sqlc.arg(tenant_id)::text, 0));

-- name: LockDynamicMemberships :exec
SELECT pg_advisory_xact_lock(hashtextextended('dynamic_memberships:' || sqlc.arg(tenant_id)::text, 0));

-- name: ListDynamicMemberships :many
-- User を評価する規則と、その User の今の所属。is_current は、所属が規則の現在のバージョンによるかを表す。
SELECT r.group_id,r.expression,r.enabled,r.version,
 (gm.user_id IS NOT NULL)::boolean AS is_member,
 COALESCE(gm.source='dynamic_rule' AND gm.rule_version=r.version, false)::boolean AS is_current
FROM dynamic_group_rules r LEFT JOIN group_members gm ON gm.group_id=r.group_id AND gm.user_id=@user_id
WHERE r.tenant_id=@tenant_id AND (r.enabled OR gm.user_id IS NOT NULL) ORDER BY r.group_id;

-- name: LockGroupsForMembership :execrows
-- 規則の無効化は Group を排他してから所属を外す。同じ順に固定し、待ち合いを避ける。
SELECT 1 FROM groups WHERE id=ANY(sqlc.arg(group_ids)::text[]::uuid[]) ORDER BY id FOR KEY SHARE;

-- name: RemoveUserFromGroups :exec
DELETE FROM group_members WHERE user_id=@user_id AND group_id=ANY(sqlc.arg(group_ids)::text[]::uuid[]);

-- name: AddDynamicMembership :execrows
-- 評価した後に規則が変わっていれば加えない。変えた側が予約した全件の再評価が、この User も評価する。
INSERT INTO group_members (group_id,user_id,source,rule_version,created_at)
SELECT r.group_id,@user_id,'dynamic_rule',r.version,@created_at FROM dynamic_group_rules r
WHERE r.group_id=@group_id AND r.enabled AND r.version=@rule_version
ON CONFLICT (group_id,user_id) DO NOTHING;
