-- name: FindFamiliarity :one
-- 最後の利用が since 以降の性質だけを照合する。保持期間の掃除の前でも古い性質を見慣れたものにしない。
SELECT
    EXISTS (
        SELECT 1 FROM familiar_sign_in_properties p
        WHERE p.tenant_id = sqlc.arg(tenant_id) AND p.user_id = sqlc.arg(user_id)
          AND p.last_seen_at >= sqlc.arg(since)
    )::boolean AS has_history,
    EXISTS (
        SELECT 1 FROM familiar_sign_in_properties p
        WHERE p.tenant_id = sqlc.arg(tenant_id) AND p.user_id = sqlc.arg(user_id)
          AND p.last_seen_at >= sqlc.arg(since)
          AND p.kind = 'device' AND p.value_hash = sqlc.arg(device_hash)
    )::boolean AS device_familiar,
    EXISTS (
        SELECT 1 FROM familiar_sign_in_properties p
        WHERE p.tenant_id = sqlc.arg(tenant_id) AND p.user_id = sqlc.arg(user_id)
          AND p.last_seen_at >= sqlc.arg(since)
          AND p.kind = 'network' AND p.value_hash = sqlc.arg(network_hash)
    )::boolean AS network_familiar,
    EXISTS (
        SELECT 1 FROM familiar_sign_in_properties p
        WHERE p.tenant_id = sqlc.arg(tenant_id) AND p.user_id = sqlc.arg(user_id)
          AND p.last_seen_at >= sqlc.arg(since) AND p.kind = 'country'
    )::boolean AS has_country_history,
    EXISTS (
        SELECT 1 FROM familiar_sign_in_properties p
        WHERE p.tenant_id = sqlc.arg(tenant_id) AND p.user_id = sqlc.arg(user_id)
          AND p.last_seen_at >= sqlc.arg(since)
          AND p.kind = 'country' AND p.value_hash = sqlc.arg(country_hash)
    )::boolean AS country_familiar,
    EXISTS (
        SELECT 1 FROM familiar_sign_in_properties p
        WHERE p.tenant_id = sqlc.arg(tenant_id) AND p.user_id = sqlc.arg(user_id)
          AND p.last_seen_at >= sqlc.arg(since) AND p.kind = 'asn'
    )::boolean AS has_asn_history,
    EXISTS (
        SELECT 1 FROM familiar_sign_in_properties p
        WHERE p.tenant_id = sqlc.arg(tenant_id) AND p.user_id = sqlc.arg(user_id)
          AND p.last_seen_at >= sqlc.arg(since)
          AND p.kind = 'asn' AND p.value_hash = sqlc.arg(asn_hash)
    )::boolean AS asn_familiar;

-- name: RememberFamiliarProperty :exec
-- 並行して同じ性質の記録が完了しても一行にし、最後の利用の時刻は新しいほうを保つ。
INSERT INTO familiar_sign_in_properties (tenant_id, user_id, kind, value_hash, first_seen_at, last_seen_at)
VALUES (sqlc.arg(tenant_id), sqlc.arg(user_id), sqlc.arg(kind), sqlc.arg(value_hash), sqlc.arg(seen_at), sqlc.arg(seen_at))
ON CONFLICT (tenant_id, user_id, kind, value_hash) DO UPDATE SET
    last_seen_at = GREATEST(familiar_sign_in_properties.last_seen_at, EXCLUDED.last_seen_at);

-- name: TrimFamiliarProperties :exec
-- 種類ごとに最後の利用の新しい keep 件を残す。
DELETE FROM familiar_sign_in_properties p
WHERE p.tenant_id = sqlc.arg(tenant_id) AND p.user_id = sqlc.arg(user_id) AND p.kind = sqlc.arg(kind)
  AND p.value_hash NOT IN (
      SELECT k.value_hash FROM familiar_sign_in_properties k
      WHERE k.tenant_id = sqlc.arg(tenant_id) AND k.user_id = sqlc.arg(user_id) AND k.kind = sqlc.arg(kind)
      ORDER BY k.last_seen_at DESC, k.value_hash
      LIMIT sqlc.arg(keep)
  );

-- name: DeleteIdleFamiliarProperties :execrows
DELETE FROM familiar_sign_in_properties WHERE last_seen_at < sqlc.arg(cutoff);
