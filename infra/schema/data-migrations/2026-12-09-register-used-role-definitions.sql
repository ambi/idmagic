-- スキーマ適用後、新しい API と worker の起動前に実行する。
-- 削除されていない User と Group が持つロールのうち、組み込みの定義（admin、system_admin）以外を、
-- テナントごとに説明のない定義として登録する。名前の規則と件数の上限は当てない。
-- 既存の定義は変えないので、再実行しても結果は同じである。
-- 旧版は role_definitions を読まないので、後退に移行を戻す手順は要らない。
INSERT INTO role_definitions (id, tenant_id, name, description, created_at, updated_at)
SELECT gen_random_uuid(), used.tenant_id, used.name, '', now(), now()
FROM (
    SELECT u.tenant_id, jsonb_array_elements_text(u.roles) AS name
    FROM users AS u
    WHERE jsonb_typeof(u.roles) = 'array'
      AND (u.lifecycle->>'status' IS DISTINCT FROM 'deleted')
    UNION
    SELECT g.tenant_id, jsonb_array_elements_text(g.roles) AS name
    FROM groups AS g
    WHERE jsonb_typeof(g.roles) = 'array'
) AS used
WHERE used.name NOT IN ('admin', 'system_admin')
ON CONFLICT (tenant_id, name) DO NOTHING;
