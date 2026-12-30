-- name: GetClientByID :one
SELECT tenant_id, client_id, application_id, application_protocol_type, client_secret_hash, client_name, client_type, redirect_uris,
  grant_types, response_types, token_endpoint_auth_method, scope, jwks_uri, jwks,
  tls_client_auth_subject_dn, id_token_signed_response_alg,
  require_pushed_authorization_requests, require_pkce, dpop_bound_access_tokens, fapi_profile,
  backchannel_logout_uri, backchannel_logout_session_required, frontchannel_logout_uri, frontchannel_logout_session_required,
  created_at, updated_at, first_party, claim_policy, mcp_entitlement_resource_ids, post_logout_redirect_uris, metadata_document
FROM oauth2_clients
WHERE tenant_id = $1 AND client_id = $2;

-- name: ListClientsByTenant :many
SELECT tenant_id, client_id, application_id, application_protocol_type, client_secret_hash, client_name, client_type, redirect_uris,
  grant_types, response_types, token_endpoint_auth_method, scope, jwks_uri, jwks,
  tls_client_auth_subject_dn, id_token_signed_response_alg,
  require_pushed_authorization_requests, require_pkce, dpop_bound_access_tokens, fapi_profile,
  backchannel_logout_uri, backchannel_logout_session_required, frontchannel_logout_uri, frontchannel_logout_session_required,
  created_at, updated_at, first_party, claim_policy, mcp_entitlement_resource_ids, post_logout_redirect_uris, metadata_document
FROM oauth2_clients
WHERE tenant_id = $1
ORDER BY created_at;

-- name: ListClientsByTenantPage :many
-- First page of ListAdminOAuth2Clients keyset pagination:
-- client_id order matches the admin handler's pre-existing re-sort of
-- ListClientsByTenant's rows.
SELECT tenant_id, client_id, application_id, application_protocol_type, client_secret_hash, client_name, client_type, redirect_uris,
  grant_types, response_types, token_endpoint_auth_method, scope, jwks_uri, jwks,
  tls_client_auth_subject_dn, id_token_signed_response_alg,
  require_pushed_authorization_requests, require_pkce, dpop_bound_access_tokens, fapi_profile,
  backchannel_logout_uri, backchannel_logout_session_required, frontchannel_logout_uri, frontchannel_logout_session_required,
  created_at, updated_at, first_party, claim_policy, mcp_entitlement_resource_ids, post_logout_redirect_uris, metadata_document
FROM oauth2_clients
WHERE tenant_id = $1
ORDER BY client_id
LIMIT sqlc.arg(page_limit);

-- name: ListClientsByTenantPageBefore :many
SELECT tenant_id, client_id, application_id, application_protocol_type, client_secret_hash, client_name, client_type, redirect_uris,
  grant_types, response_types, token_endpoint_auth_method, scope, jwks_uri, jwks,
  tls_client_auth_subject_dn, id_token_signed_response_alg,
  require_pushed_authorization_requests, require_pkce, dpop_bound_access_tokens, fapi_profile,
  backchannel_logout_uri, backchannel_logout_session_required, frontchannel_logout_uri, frontchannel_logout_session_required,
  created_at, updated_at, first_party, claim_policy, mcp_entitlement_resource_ids, post_logout_redirect_uris, metadata_document
FROM oauth2_clients
WHERE tenant_id = $1
  AND client_id < sqlc.arg(before_client_id)::text
ORDER BY client_id DESC
LIMIT sqlc.arg(page_limit);

-- name: ListClientsByTenantPageAfter :many
-- Continuation page: resumes strictly after the client_id of the last row
-- the caller saw.
SELECT tenant_id, client_id, application_id, application_protocol_type, client_secret_hash, client_name, client_type, redirect_uris,
  grant_types, response_types, token_endpoint_auth_method, scope, jwks_uri, jwks,
  tls_client_auth_subject_dn, id_token_signed_response_alg,
  require_pushed_authorization_requests, require_pkce, dpop_bound_access_tokens, fapi_profile,
  backchannel_logout_uri, backchannel_logout_session_required, frontchannel_logout_uri, frontchannel_logout_session_required,
  created_at, updated_at, first_party, claim_policy, mcp_entitlement_resource_ids, post_logout_redirect_uris, metadata_document
FROM oauth2_clients
WHERE tenant_id = $1
  AND client_id > sqlc.arg(after_client_id)::text
ORDER BY client_id
LIMIT sqlc.arg(page_limit);

-- name: CreateClient :exec
INSERT INTO oauth2_clients (
  tenant_id, client_id, client_secret_hash, client_name, client_type, redirect_uris,
  grant_types, response_types, token_endpoint_auth_method, scope, jwks_uri, jwks,
  tls_client_auth_subject_dn, id_token_signed_response_alg,
  require_pushed_authorization_requests, dpop_bound_access_tokens, fapi_profile,
  backchannel_logout_uri, backchannel_logout_session_required, frontchannel_logout_uri, frontchannel_logout_session_required,
  created_at, updated_at, first_party, claim_policy, require_pkce, post_logout_redirect_uris, metadata_document, mcp_entitlement_resource_ids
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26, $27, $28, $29);

-- name: UpdateClient :exec
-- client_id、作成の時刻、文書から解決したクライアントの別は変えない。
UPDATE oauth2_clients SET
  client_secret_hash = COALESCE(@client_secret_hash, client_secret_hash),
  client_name = @client_name,
  client_type = @client_type,
  redirect_uris = @redirect_uris,
  grant_types = @grant_types,
  response_types = @response_types,
  token_endpoint_auth_method = @token_endpoint_auth_method,
  scope = @scope,
  jwks_uri = @jwks_uri,
  jwks = @jwks,
  tls_client_auth_subject_dn = @tls_client_auth_subject_dn,
  id_token_signed_response_alg = @id_token_signed_response_alg,
  require_pushed_authorization_requests = @require_pushed_authorization_requests,
  require_pkce = @require_pkce,
  dpop_bound_access_tokens = @dpop_bound_access_tokens,
  fapi_profile = @fapi_profile,
  backchannel_logout_uri = @backchannel_logout_uri,
  backchannel_logout_session_required = @backchannel_logout_session_required,
  frontchannel_logout_uri = @frontchannel_logout_uri,
  frontchannel_logout_session_required = @frontchannel_logout_session_required,
  first_party = @first_party,
  claim_policy = @claim_policy,
  mcp_entitlement_resource_ids = @mcp_entitlement_resource_ids,
  post_logout_redirect_uris = @post_logout_redirect_uris,
  updated_at = @updated_at
WHERE tenant_id = @tenant_id AND client_id = @client_id;

-- name: DeleteClient :exec
DELETE FROM oauth2_clients WHERE tenant_id = $1 AND client_id = $2;

-- name: InsertClientMetadataDocument :execrows
INSERT INTO oauth2_clients (
  tenant_id, client_id, client_type, token_endpoint_auth_method, grant_types, redirect_uris,
  scope, id_token_signed_response_alg, fapi_profile, created_at, updated_at, metadata_document
) VALUES ($1, $2, 'public', 'none', '[]'::jsonb, '[]'::jsonb, $3, $4, 'none', $5, $5, TRUE)
ON CONFLICT (tenant_id, client_id) DO NOTHING;

-- name: LockClientForApplicationDeletion :one
SELECT first_party FROM oauth2_clients WHERE tenant_id = $1 AND client_id = $2 FOR UPDATE;

-- name: LockClientForStandaloneDeletion :one
SELECT first_party, (application_id IS NOT NULL)::boolean AS application_owned
FROM oauth2_clients WHERE tenant_id = $1 AND client_id = $2 FOR UPDATE;

-- name: DeleteRefreshTokensForClient :exec
DELETE FROM refresh_tokens WHERE tenant_id = $1 AND client_id = $2;

-- name: DeleteClientSessionsForClient :exec
DELETE FROM oauth2_client_sessions WHERE tenant_id = $1 AND client_id = $2;

-- name: DeleteConsentsForClient :execrows
DELETE FROM consents WHERE tenant_id = $1 AND client_id = $2;

-- name: ListClientSecretCredentials :many
SELECT id, tenant_id, client_id, secret_hash, created_at, expires_at, revoked_at
FROM oauth2_client_secrets
WHERE client_id = $1
ORDER BY created_at;

-- name: LockClientForSecretIssuance :one
SELECT client_id
FROM oauth2_clients
WHERE client_id = $1 AND NOT metadata_document
FOR UPDATE;

-- name: LockClientForUpdate :one
SELECT client_id
FROM oauth2_clients
WHERE tenant_id = $1 AND client_id = $2
FOR UPDATE;

-- name: InsertClientSecretCredential :exec
INSERT INTO oauth2_client_secrets (id, client_id, secret_hash, created_at, expires_at, revoked_at, tenant_id)
VALUES ($1, $2, $3, $4, $5, $6,
  (SELECT c.tenant_id FROM oauth2_clients c WHERE c.client_id = $2 AND NOT c.metadata_document));

-- name: RevokeClientSecretCredential :execrows
-- 先に確定した失効の時刻を書き換えない。
UPDATE oauth2_client_secrets SET revoked_at = @revoked_at
WHERE id = @id AND client_id = @client_id AND revoked_at IS NULL;

-- name: ExpireClientSecretCredential :execrows
-- 期限だけを書く。同時に確定した失効を取り消さない。
UPDATE oauth2_client_secrets SET expires_at = @expires_at
WHERE id = @id AND client_id = @client_id AND revoked_at IS NULL;
