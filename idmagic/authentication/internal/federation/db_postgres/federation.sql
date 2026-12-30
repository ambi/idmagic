-- name: CreateIdentityProviderConnection :exec
INSERT INTO identity_provider_connections (
  tenant_id, id, display_name, protocol, status, issuer, client_id, secret_reference,
  secret_key_version, secret_ciphertext,
  authorization_endpoint, token_endpoint, jwks_uri, saml_sso_url, saml_entity_id,
  saml_signing_certificates, claim_mapping, linking_policy, jit_provisioning,
  allowed_email_domains, metadata_refreshed_at, created_at, updated_at, token_endpoint_auth_method
) VALUES ($1,$2,$3,$4,$5,$6,NULLIF($7::text,''),NULLIF($8::text,''),$9,$10,NULLIF($11::text,''),
  NULLIF($12::text,''),NULLIF($13::text,''),NULLIF($14::text,''),NULLIF($15::text,''),
  $16,$17,$18,$19,$20,$21,$22,$23,NULLIF($24::text,''));

-- name: UpdateIdentityProviderConnection :exec
-- replace_secret が false なら、シークレットの三つの列を変えない。
UPDATE identity_provider_connections SET
  display_name = @display_name, protocol = @protocol, status = @status, issuer = @issuer,
  client_id=NULLIF(@client_id::text,''),
  secret_reference=CASE WHEN @replace_secret::bool THEN NULLIF(@secret_reference::text,'') ELSE secret_reference END,
  secret_key_version=CASE WHEN @replace_secret::bool THEN sqlc.narg(secret_key_version)::int ELSE secret_key_version END,
  secret_ciphertext=CASE WHEN @replace_secret::bool THEN sqlc.narg(secret_ciphertext)::bytea ELSE secret_ciphertext END,
  authorization_endpoint=NULLIF(@authorization_endpoint::text,''), token_endpoint=NULLIF(@token_endpoint::text,''),
  jwks_uri=NULLIF(@jwks_uri::text,''), saml_sso_url=NULLIF(@saml_sso_url::text,''),
  saml_entity_id=NULLIF(@saml_entity_id::text,''), saml_signing_certificates = @saml_signing_certificates,
  claim_mapping = @claim_mapping, linking_policy = @linking_policy, jit_provisioning = @jit_provisioning,
  allowed_email_domains = @allowed_email_domains, metadata_refreshed_at = @metadata_refreshed_at,
  updated_at = @updated_at, token_endpoint_auth_method=NULLIF(@token_endpoint_auth_method::text,'')
WHERE tenant_id = @tenant_id AND id = @id;

-- name: LockIdentityProviderConnection :one
SELECT id FROM identity_provider_connections WHERE tenant_id=$1 AND id=$2 FOR UPDATE;

-- name: FindIdentityProviderConnection :one
SELECT tenant_id, id, display_name, protocol, status, issuer,
COALESCE(client_id,'') AS client_id, COALESCE(secret_reference,'') AS secret_reference,
secret_key_version, secret_ciphertext,
COALESCE(authorization_endpoint,'') AS authorization_endpoint,
COALESCE(token_endpoint,'') AS token_endpoint, COALESCE(jwks_uri,'') AS jwks_uri, COALESCE(saml_sso_url,'') AS saml_sso_url,
COALESCE(saml_entity_id,'') AS saml_entity_id, saml_signing_certificates, claim_mapping, linking_policy,
jit_provisioning, allowed_email_domains, metadata_refreshed_at, created_at, updated_at,
COALESCE(token_endpoint_auth_method,'') AS token_endpoint_auth_method
FROM identity_provider_connections WHERE tenant_id=$1 AND id=$2;

-- name: ListIdentityProviderConnections :many
SELECT tenant_id, id, display_name, protocol, status, issuer,
COALESCE(client_id,'') AS client_id, COALESCE(secret_reference,'') AS secret_reference,
secret_key_version, secret_ciphertext,
COALESCE(authorization_endpoint,'') AS authorization_endpoint,
COALESCE(token_endpoint,'') AS token_endpoint, COALESCE(jwks_uri,'') AS jwks_uri, COALESCE(saml_sso_url,'') AS saml_sso_url,
COALESCE(saml_entity_id,'') AS saml_entity_id, saml_signing_certificates, claim_mapping, linking_policy,
jit_provisioning, allowed_email_domains, metadata_refreshed_at, created_at, updated_at,
COALESCE(token_endpoint_auth_method,'') AS token_endpoint_auth_method
FROM identity_provider_connections WHERE tenant_id=$1 ORDER BY display_name, id;

-- name: DeleteIdentityProviderConnection :exec
DELETE FROM identity_provider_connections WHERE tenant_id=$1 AND id=$2;

-- name: ListIdentityProviderConnectionsPendingSecretReencryption :many
-- Rows with secret material (legacy env: reference or ciphertext) not yet on
-- activeVersion: never-migrated legacy reference (secret_key_version NULL) or an
-- older DEK version. Rows with no secret configured at all are excluded.
SELECT tenant_id, id, secret_reference, secret_key_version, secret_ciphertext
FROM identity_provider_connections
WHERE tenant_id = $1
  AND (secret_reference IS NOT NULL OR secret_ciphertext IS NOT NULL)
  AND (secret_key_version IS NULL OR secret_key_version <> $2)
  AND (secret_key_version IS NULL OR secret_key_version <> ALL(COALESCE(sqlc.arg(excluded_versions)::int[], '{}'::int[])))
ORDER BY id
LIMIT $3;

-- name: CountIdentityProviderConnectionsPendingSecretReencryption :one
SELECT count(*) FROM identity_provider_connections
WHERE tenant_id = $1
  AND (secret_reference IS NOT NULL OR secret_ciphertext IS NOT NULL)
  AND (secret_key_version IS NULL OR secret_key_version <> $2);

-- name: UpdateIdentityProviderConnectionSecretCiphertext :execrows
-- Writes back a (re-)encrypted secret and always clears the legacy plaintext
-- secret_reference column, mirroring UpdateMfaFactorCiphertext.
-- 読んだ後に入れ替えられた値を書き戻さないように、読んだ値のままの行だけを更新する。
UPDATE identity_provider_connections
SET secret_reference = NULL, secret_key_version = @secret_key_version, secret_ciphertext = @secret_ciphertext, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id
  AND secret_reference IS NOT DISTINCT FROM @read_secret_reference
  AND secret_ciphertext IS NOT DISTINCT FROM @read_secret_ciphertext;

-- name: CreateFederatedIdentity :exec
INSERT INTO federated_identities
  (tenant_id,provider_id,external_subject,local_user_id,linked_at,last_login_at)
VALUES ($1,$2,$3,$4,$5,$6);

-- name: FindFederatedIdentityBySubject :one
SELECT tenant_id,provider_id,external_subject,local_user_id,linked_at,last_login_at
FROM federated_identities WHERE tenant_id=$1 AND provider_id=$2 AND external_subject=$3;

-- name: FindFederatedIdentityByUserProvider :one
SELECT tenant_id,provider_id,external_subject,local_user_id,linked_at,last_login_at
FROM federated_identities WHERE tenant_id=$1 AND provider_id=$2 AND local_user_id=$3;

-- name: ListFederatedIdentitiesByUser :many
SELECT tenant_id,provider_id,external_subject,local_user_id,linked_at,last_login_at
FROM federated_identities WHERE tenant_id=$1 AND local_user_id=$2 ORDER BY provider_id;

-- name: FederatedIdentityExistsForProvider :one
SELECT EXISTS (
  SELECT 1 FROM federated_identities WHERE tenant_id=$1 AND provider_id=$2
);

-- name: DeleteFederatedIdentity :exec
DELETE FROM federated_identities
WHERE tenant_id=$1 AND provider_id=$2 AND local_user_id=$3;

-- name: SaveFederatedLoginAttempt :exec
INSERT INTO federated_login_attempts
  (tenant_id,state,provider_id,protocol,nonce,pkce_verifier,request_id,return_to,link_user_id,
   created_at,expires_at,consumed_at)
VALUES ($1,$2,$3,$4,NULLIF($5::text,''),NULLIF($6::text,''),NULLIF($7::text,''),NULLIF($8::text,''),NULLIF($9::text,'')::uuid,
  $10,$11,$12);

-- name: ConsumeFederatedLoginAttempt :one
UPDATE federated_login_attempts SET consumed_at=$3
WHERE tenant_id=$1 AND state=$2 AND consumed_at IS NULL AND expires_at>$3
RETURNING state,tenant_id,provider_id,protocol,COALESCE(nonce,'') AS nonce,COALESCE(pkce_verifier,'') AS pkce_verifier,
  COALESCE(request_id,'') AS request_id,COALESCE(return_to,'') AS return_to,COALESCE(link_user_id::text,'') AS link_user_id,
  created_at,expires_at,consumed_at;

-- name: GetFederatedLoginAttemptConsumedAt :one
SELECT consumed_at FROM federated_login_attempts
WHERE tenant_id=$1 AND state=$2;

-- name: DeleteExpiredReplays :exec
DELETE FROM federated_response_replays
WHERE tenant_id=$1 AND response_id=$2 AND expires_at<=sqlc.arg(now)::timestamptz;

-- name: ReserveReplay :one
INSERT INTO federated_response_replays
  (tenant_id,response_id,expires_at) VALUES ($1,$2,$3)
ON CONFLICT DO NOTHING RETURNING response_id;
