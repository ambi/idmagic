-- name: GetWsFedRelyingParty :one
SELECT tenant_id, wtrealm, application_id, application_protocol_type, display_name, reply_urls, audience, token_type, claim_policy, entra_profile, created_at, updated_at, username_token_identifier
FROM wsfed_relying_parties WHERE tenant_id = $1 AND wtrealm = $2 AND entra_application_key = '';

-- name: ListWsFedRelyingPartiesByTenant :many
SELECT tenant_id, wtrealm, application_id, application_protocol_type, display_name, reply_urls, audience, token_type, claim_policy, entra_profile, created_at, updated_at, username_token_identifier
FROM wsfed_relying_parties WHERE tenant_id = $1 ORDER BY wtrealm, entra_application_key;

-- name: CreateWsFedRelyingParty :exec
INSERT INTO wsfed_relying_parties (tenant_id, wtrealm, display_name, reply_urls, audience, token_type, claim_policy, created_at, updated_at, username_token_identifier)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10);

-- name: UpdateWsFedRelyingParty :exec
UPDATE wsfed_relying_parties SET display_name = @display_name, reply_urls = @reply_urls, audience = @audience, token_type = @token_type,
 claim_policy = @claim_policy, updated_at = @updated_at, username_token_identifier = @username_token_identifier
WHERE tenant_id = @tenant_id AND wtrealm = @wtrealm AND entra_application_key = '';

-- name: DeleteWsFedRelyingParty :exec
DELETE FROM wsfed_relying_parties WHERE tenant_id = $1 AND wtrealm = $2 AND entra_application_key = '';

-- name: GetEntraRelyingParty :one
SELECT tenant_id, wtrealm, application_id, application_protocol_type, display_name, reply_urls, audience, token_type, claim_policy, entra_profile, created_at, updated_at, username_token_identifier
FROM wsfed_relying_parties WHERE tenant_id = $1 AND entra_profile IS NOT NULL AND application_id = $2;

-- name: LockEntraRelyingParties :many
SELECT tenant_id, wtrealm, application_id, application_protocol_type, display_name, reply_urls, audience, token_type, claim_policy, entra_profile, created_at, updated_at, username_token_identifier
FROM wsfed_relying_parties WHERE tenant_id = $1 AND entra_profile IS NOT NULL ORDER BY application_id FOR UPDATE;

-- name: InsertEntraRelyingParty :exec
INSERT INTO wsfed_relying_parties (tenant_id, wtrealm, application_id, display_name, reply_urls, audience, token_type, claim_policy, entra_profile, created_at, updated_at, username_token_identifier)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12);

-- name: UpdateEntraRelyingParty :exec
UPDATE wsfed_relying_parties SET display_name=$3, reply_urls=$4, audience=$5, token_type=$6, claim_policy=$7, entra_profile=$8, updated_at=$9, username_token_identifier=$10
WHERE tenant_id = $1 AND entra_profile IS NOT NULL AND application_id = $2;

-- name: GetWsFedRelyingPartyForUpdate :one
SELECT tenant_id, wtrealm, application_id, application_protocol_type, display_name, reply_urls, audience, token_type, claim_policy, entra_profile, created_at, updated_at, username_token_identifier
FROM wsfed_relying_parties WHERE tenant_id = $1 AND wtrealm = $2 AND entra_application_key = '' FOR UPDATE;

-- name: LockEntraRelyingParty :one
SELECT tenant_id, wtrealm, application_id, application_protocol_type, display_name, reply_urls, audience, token_type, claim_policy, entra_profile, created_at, updated_at, username_token_identifier
FROM wsfed_relying_parties WHERE tenant_id = $1 AND entra_profile IS NOT NULL AND application_id = $2 FOR UPDATE;

-- name: DeleteEntraRelyingParty :exec
DELETE FROM wsfed_relying_parties WHERE tenant_id = $1 AND entra_profile IS NOT NULL AND application_id = $2;
