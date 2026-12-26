-- name: FindLastSignInLocation :one
-- 保持期間の掃除の前でも、since より古い位置を判定に使わない。
SELECT latitude, longitude, accuracy_radius_km, signed_in_at
FROM last_sign_in_locations
WHERE tenant_id = sqlc.arg(tenant_id) AND user_id = sqlc.arg(user_id) AND signed_in_at >= sqlc.arg(since);

-- name: RememberSignInLocation :exec
-- 並行して完了したサインインのうち、新しいほうの位置を残す。
INSERT INTO last_sign_in_locations (user_id, tenant_id, latitude, longitude, accuracy_radius_km, signed_in_at)
VALUES (sqlc.arg(user_id), sqlc.arg(tenant_id), sqlc.arg(latitude), sqlc.arg(longitude), sqlc.arg(accuracy_radius_km), sqlc.arg(signed_in_at))
ON CONFLICT (user_id) DO UPDATE SET
    latitude = EXCLUDED.latitude, longitude = EXCLUDED.longitude,
    accuracy_radius_km = EXCLUDED.accuracy_radius_km, signed_in_at = EXCLUDED.signed_in_at
WHERE last_sign_in_locations.signed_in_at <= EXCLUDED.signed_in_at;

-- name: DeleteLastSignInLocation :exec
DELETE FROM last_sign_in_locations WHERE user_id = sqlc.arg(user_id);

-- name: DeleteIdleSignInLocations :execrows
DELETE FROM last_sign_in_locations WHERE signed_in_at < sqlc.arg(cutoff);
