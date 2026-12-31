-- name: ListWorkloadTrustBundlesByTenant :many
SELECT id,tenant_id,name,profile,trust_domain,issuer,jwks_uri,jwks,accepted_audiences,
max_subject_token_ttl_seconds,include_subject_in_tokens,status,created_at,updated_at,jwks_cached_at,jwks_cached
FROM workload_trust_bundles WHERE tenant_id=$1 ORDER BY name;

-- name: FindWorkloadTrustBundleByID :one
SELECT id,tenant_id,name,profile,trust_domain,issuer,jwks_uri,jwks,accepted_audiences,
max_subject_token_ttl_seconds,include_subject_in_tokens,status,created_at,updated_at,jwks_cached_at,jwks_cached
FROM workload_trust_bundles WHERE tenant_id=$1 AND id=$2;

-- name: FindWorkloadTrustBundleByIssuer :one
SELECT id,tenant_id,name,profile,trust_domain,issuer,jwks_uri,jwks,accepted_audiences,
max_subject_token_ttl_seconds,include_subject_in_tokens,status,created_at,updated_at,jwks_cached_at,jwks_cached
FROM workload_trust_bundles WHERE tenant_id=$1 AND issuer=$2;

-- name: FindSPIFFEWorkloadTrustBundleByTrustDomain :one
SELECT id,tenant_id,name,profile,trust_domain,issuer,jwks_uri,jwks,accepted_audiences,
max_subject_token_ttl_seconds,include_subject_in_tokens,status,created_at,updated_at,jwks_cached_at,jwks_cached
FROM workload_trust_bundles WHERE tenant_id=$1 AND profile='spiffe' AND trust_domain=$2;

-- name: LockWorkloadTrustBundle :one
SELECT id FROM workload_trust_bundles WHERE tenant_id=$1 AND id=$2 FOR UPDATE;

-- name: CreateWorkloadTrustBundle :exec
INSERT INTO workload_trust_bundles (id,tenant_id,name,profile,trust_domain,issuer,jwks_uri,jwks,
 accepted_audiences,max_subject_token_ttl_seconds,include_subject_in_tokens,status,created_at,updated_at,jwks_cached_at,jwks_cached)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16);

-- name: UpdateWorkloadTrustBundle :exec
-- profile、trust_domain、issuer は登録の後に変えない。
UPDATE workload_trust_bundles SET name = @name,jwks_uri = @jwks_uri,jwks = @jwks,
 accepted_audiences = @accepted_audiences,max_subject_token_ttl_seconds = @max_subject_token_ttl_seconds,
 include_subject_in_tokens = @include_subject_in_tokens,status = @status,updated_at = @updated_at,jwks_cached_at = @jwks_cached_at,jwks_cached = @jwks_cached
WHERE tenant_id = @tenant_id AND id = @id;

-- name: DeleteWorkloadTrustBundle :exec
DELETE FROM workload_trust_bundles WHERE tenant_id=$1 AND id=$2;

-- 取得した jwks_uri が今も行の取得元で、保存済みの取得より新しい場合だけ書く。
-- name: RecordWorkloadTrustBundleJWKSFetched :exec
UPDATE workload_trust_bundles SET jwks_cached_at=sqlc.arg(fetched_at), jwks_cached=sqlc.arg(keys)
WHERE tenant_id=sqlc.arg(tenant_id) AND id=sqlc.arg(id)
 AND jwks_uri IS NOT DISTINCT FROM sqlc.narg(jwks_uri)::text
 AND (jwks_cached_at IS NULL OR jwks_cached_at <= sqlc.arg(fetched_at));
