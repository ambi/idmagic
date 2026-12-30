-- name: GetSamlServiceProvider :one
SELECT tenant_id, entity_id, idp_profile_id, application_id, application_protocol_type, display_name, acs_urls, slo_url, audience, claim_policy, sign_assertion, sign_response,
want_authn_requests_signed, authn_request_signing_certificate_pem, created_at, updated_at
FROM saml_service_providers WHERE tenant_id = $1 AND entity_id = $2;

-- name: ListSamlServiceProvidersByTenant :many
SELECT tenant_id, entity_id, idp_profile_id, application_id, application_protocol_type, display_name, acs_urls, slo_url, audience, claim_policy, sign_assertion, sign_response,
want_authn_requests_signed, authn_request_signing_certificate_pem, created_at, updated_at
FROM saml_service_providers WHERE tenant_id = $1 ORDER BY entity_id;

-- name: CreateSamlServiceProvider :exec
INSERT INTO saml_service_providers (tenant_id, entity_id, idp_profile_id, display_name, acs_urls, slo_url, audience, claim_policy, sign_assertion, sign_response,
want_authn_requests_signed, authn_request_signing_certificate_pem, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14);

-- name: GetSamlServiceProviderForUpdate :one
SELECT tenant_id, entity_id, idp_profile_id, application_id, application_protocol_type, display_name, acs_urls, slo_url, audience, claim_policy, sign_assertion, sign_response,
want_authn_requests_signed, authn_request_signing_certificate_pem, created_at, updated_at
FROM saml_service_providers WHERE tenant_id = $1 AND entity_id = $2 FOR UPDATE;

-- name: UpdateSamlServiceProvider :exec
UPDATE saml_service_providers SET idp_profile_id = @idp_profile_id, display_name = @display_name, acs_urls = @acs_urls, slo_url = @slo_url,
audience = @audience, claim_policy = @claim_policy, sign_assertion = @sign_assertion, sign_response = @sign_response,
want_authn_requests_signed = @want_authn_requests_signed, authn_request_signing_certificate_pem = @authn_request_signing_certificate_pem,
updated_at = @updated_at
WHERE tenant_id = @tenant_id AND entity_id = @entity_id;

-- name: DeleteSamlServiceProvider :exec
DELETE FROM saml_service_providers WHERE tenant_id = $1 AND entity_id = $2;

-- name: DeleteUnownedSamlServiceProvider :one
-- 削除の対象と所属を同じ行の固定で判定する。固定を待つ間に Application に属した SP は消さない。
WITH target AS (
  SELECT entity_id, application_id FROM saml_service_providers sp WHERE sp.tenant_id = $1 AND sp.entity_id = $2 FOR UPDATE
), deleted AS (
  DELETE FROM saml_service_providers d USING target t
  WHERE d.tenant_id = $1 AND d.entity_id = t.entity_id AND t.application_id IS NULL
)
SELECT EXISTS (SELECT 1 FROM target WHERE application_id IS NOT NULL);
