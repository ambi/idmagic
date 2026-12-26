-- name: InsertConnector :execrows
INSERT INTO upstream_oauth_connectors (
  id, tenant_id, name, status, authorization_endpoint, token_endpoint, revocation_endpoint, client_id,
  token_endpoint_auth_method, secret_key_version, secret_ciphertext, allowed_scopes, version, created_at, updated_at,
  registration_method, issuer, resource, response_iss_required
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
ON CONFLICT (tenant_id, name) DO NOTHING;

-- name: UpdateConnector :execrows
UPDATE upstream_oauth_connectors SET
  name=$3, status=$4, authorization_endpoint=$5, token_endpoint=$6, revocation_endpoint=$7, client_id=$8,
  token_endpoint_auth_method=$9, secret_key_version=$10, secret_ciphertext=$11, allowed_scopes=$12,
  updated_at=$13, version=version+1
WHERE tenant_id=$1 AND id=$2 AND version=$14;

-- name: FindConnector :one
SELECT * FROM upstream_oauth_connectors WHERE tenant_id=$1 AND id=$2;

-- name: ListConnectors :many
SELECT * FROM upstream_oauth_connectors WHERE tenant_id=$1 ORDER BY name;

-- name: DeleteConnector :execrows
DELETE FROM upstream_oauth_connectors WHERE tenant_id=$1 AND id=$2;

-- name: FindConnection :one
SELECT * FROM upstream_oauth_connections WHERE tenant_id=$1 AND connector_id=$2 AND user_id=$3;

-- name: ListConnectionsByUser :many
SELECT * FROM upstream_oauth_connections WHERE tenant_id=$1 AND user_id=$2;

-- name: ListConnectionUsagesByTenant :many
SELECT connector_id, user_id, last_used_at FROM upstream_oauth_connections WHERE tenant_id=$1 ORDER BY user_id, connector_id;

-- name: SaveLinkedConnection :execrows
WITH subject AS (
  INSERT INTO upstream_oauth_subjects (tenant_id, user_id, status, event_at)
  VALUES ($2,$4,'active','epoch')
  ON CONFLICT (tenant_id, user_id) DO UPDATE SET status=upstream_oauth_subjects.status
  RETURNING status, event_at
)
INSERT INTO upstream_oauth_connections (
  id, tenant_id, connector_id, user_id, status, granted_scopes, token_key_version,
  access_token_ciphertext, refresh_token_ciphertext, expires_at, token_version, created_at, updated_at
) SELECT $1,$2,$3,$4,'active',$5,$6,$7,$8,$9,1,$10,$10 FROM subject WHERE subject.status='active' AND subject.event_at <= $10
ON CONFLICT (tenant_id, connector_id, user_id) DO UPDATE SET
  status='active', granted_scopes=EXCLUDED.granted_scopes, token_key_version=EXCLUDED.token_key_version,
  access_token_ciphertext=EXCLUDED.access_token_ciphertext, refresh_token_ciphertext=EXCLUDED.refresh_token_ciphertext,
  expires_at=EXCLUDED.expires_at, token_version=upstream_oauth_connections.token_version+1,
  refresh_lease_until=NULL, updated_at=EXCLUDED.updated_at;

-- name: AcquireRefreshLease :execrows
UPDATE upstream_oauth_connections SET refresh_lease_until=$5
WHERE tenant_id=$1 AND id=$2 AND token_version=$3 AND (refresh_lease_until IS NULL OR refresh_lease_until <= $4);

-- name: ReleaseRefreshLease :exec
UPDATE upstream_oauth_connections SET refresh_lease_until=NULL
WHERE tenant_id=$1 AND id=$2 AND token_version=$3;

-- name: StoreRefreshedConnection :execrows
UPDATE upstream_oauth_connections SET
  granted_scopes=$4, token_key_version=$5, access_token_ciphertext=$6, refresh_token_ciphertext=$7, expires_at=$8,
  updated_at=$9, token_version=token_version+1, refresh_lease_until=NULL
WHERE tenant_id=$1 AND id=$2 AND token_version=$3;

-- name: MarkConnectionReauthorizationRequired :execrows
UPDATE upstream_oauth_connections SET
  status='reauthorization_required', token_key_version=NULL, access_token_ciphertext=NULL, refresh_token_ciphertext=NULL,
  expires_at=NULL, refresh_lease_until=NULL, updated_at=$4, token_version=token_version+1
WHERE tenant_id=$1 AND id=$2 AND token_version=$3;

-- name: TouchConnectionLastUsed :exec
UPDATE upstream_oauth_connections SET last_used_at=$3 WHERE tenant_id=$1 AND id=$2;

-- name: DeleteConnection :one
DELETE FROM upstream_oauth_connections WHERE tenant_id=$1 AND connector_id=$2 AND user_id=$3 RETURNING *;

-- name: DeleteExpiredAttempts :exec
DELETE FROM upstream_oauth_attempts WHERE tenant_id=$1 AND expires_at <= $2;

-- name: SaveAttempt :execrows
WITH subject AS (
  INSERT INTO upstream_oauth_subjects (tenant_id, user_id, status, event_at)
  VALUES ($2,$4,'active','epoch')
  ON CONFLICT (tenant_id, user_id) DO UPDATE SET status=upstream_oauth_subjects.status
  RETURNING status
)
INSERT INTO upstream_oauth_attempts (
  id, tenant_id, connector_id, user_id, state_hash, verifier_key_version, verifier_ciphertext, requested_scopes, expires_at
) SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9 FROM subject WHERE subject.status='active'
ON CONFLICT (tenant_id, connector_id, user_id) DO UPDATE SET
  id=EXCLUDED.id, state_hash=EXCLUDED.state_hash, verifier_key_version=EXCLUDED.verifier_key_version,
  verifier_ciphertext=EXCLUDED.verifier_ciphertext, requested_scopes=EXCLUDED.requested_scopes, expires_at=EXCLUDED.expires_at;

-- name: ConsumeAttempt :one
DELETE FROM upstream_oauth_attempts
WHERE tenant_id=$1 AND connector_id=$2 AND user_id=$3 AND state_hash=$4 AND expires_at > $5
RETURNING *;

-- name: FindSubjectStatus :one
SELECT status FROM upstream_oauth_subjects WHERE tenant_id=$1 AND user_id=$2;

-- name: ApplySubjectStatus :execrows
INSERT INTO upstream_oauth_subjects (tenant_id, user_id, status, event_at)
VALUES ($1,$2,$3,$4)
ON CONFLICT (tenant_id, user_id) DO UPDATE SET status=EXCLUDED.status, event_at=EXCLUDED.event_at
WHERE upstream_oauth_subjects.status <> 'purged' AND (EXCLUDED.status='purged' OR upstream_oauth_subjects.event_at < EXCLUDED.event_at
    OR (upstream_oauth_subjects.event_at = EXCLUDED.event_at AND EXCLUDED.status='disabled' AND upstream_oauth_subjects.status='active'));

-- name: DeleteUserConnections :exec
DELETE FROM upstream_oauth_connections WHERE tenant_id=$1 AND user_id=$2;

-- name: DeleteUserAttempts :exec
DELETE FROM upstream_oauth_attempts WHERE tenant_id=$1 AND user_id=$2;

-- name: ListConnectorsPendingReencryption :many
SELECT * FROM upstream_oauth_connectors
WHERE tenant_id=$1 AND secret_key_version <> $2
  AND secret_key_version <> ALL(COALESCE(sqlc.arg(excluded_versions)::int[], '{}'::int[]))
ORDER BY id LIMIT $3;

-- name: CountConnectorsPendingReencryption :one
SELECT count(*) FROM upstream_oauth_connectors WHERE tenant_id=$1 AND secret_key_version <> $2;

-- name: ReencryptConnectorSecret :execrows
UPDATE upstream_oauth_connectors SET secret_key_version=$3, secret_ciphertext=$4
WHERE tenant_id=$1 AND id=$2 AND version=$5 AND secret_key_version=$6;

-- name: ListConnectionsPendingReencryption :many
SELECT * FROM upstream_oauth_connections
WHERE tenant_id=$1 AND token_key_version IS NOT NULL AND token_key_version <> $2
  AND token_key_version <> ALL(COALESCE(sqlc.arg(excluded_versions)::int[], '{}'::int[]))
ORDER BY id LIMIT $3;

-- name: CountConnectionsPendingReencryption :one
SELECT count(*) FROM upstream_oauth_connections
WHERE tenant_id=$1 AND token_key_version IS NOT NULL AND token_key_version <> $2;

-- name: ReencryptConnectionTokens :execrows
UPDATE upstream_oauth_connections SET token_key_version=$3, access_token_ciphertext=$4, refresh_token_ciphertext=$5
WHERE tenant_id=$1 AND id=$2 AND token_version=$6 AND token_key_version=$7;
