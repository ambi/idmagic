-- スキーマ適用後、新しい API の起動前に実行する。
-- 旧版は発行ポリシーに ID を持たなかった。新しい版は ID のないポリシーを保存も更新もしないので、
-- ID のないポリシーにだけ一度ずつ UUID を与える。ID を持つポリシーと並びは変えないので、再実行しても既存の割当を変えない。
-- 設定版は上げない。旧版が発行したトークンは発行の根拠を記録しておらず、新しい版はそれを失効として扱う。
-- 旧版へ戻しても、旧版は JSON の未知の id を読み捨てるだけで、後退にこの移行を戻す手順は要らない。
UPDATE workload_wag_providers AS p
SET policies = (
    SELECT jsonb_agg(
        CASE WHEN e.policy ? 'id' THEN e.policy ELSE e.policy || jsonb_build_object('id', gen_random_uuid()::text) END
        ORDER BY e.position
    )
    FROM jsonb_array_elements(p.policies) WITH ORDINALITY AS e(policy, position)
)
WHERE jsonb_typeof(p.policies) = 'array' AND EXISTS (SELECT 1 FROM jsonb_array_elements(p.policies) AS e(policy) WHERE NOT e.policy ? 'id');
