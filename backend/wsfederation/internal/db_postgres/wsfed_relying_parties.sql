-- name: GetWsFedRelyingParty :one
SELECT tenant_id, wtrealm, application_id, application_protocol_type, display_name, reply_urls, audience, token_type, claim_policy, entra_profile, created_at, updated_at, username_token_identifier
FROM wsfed_relying_parties WHERE tenant_id = $1 AND wtrealm = $2 AND entra_application_key = '';

-- name: ListWsFedRelyingPartiesByTenant :many
SELECT tenant_id, wtrealm, application_id, application_protocol_type, display_name, reply_urls, audience, token_type, claim_policy, entra_profile, created_at, updated_at, username_token_identifier
FROM wsfed_relying_parties WHERE tenant_id = $1 ORDER BY wtrealm, entra_application_key;

-- name: UpsertWsFedRelyingParty :exec
INSERT INTO wsfed_relying_parties (tenant_id, wtrealm, display_name, reply_urls, audience, token_type, claim_policy, created_at, updated_at, username_token_identifier)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
ON CONFLICT (tenant_id, wtrealm, entra_application_key) DO UPDATE SET display_name=EXCLUDED.display_name, reply_urls=EXCLUDED.reply_urls,
 audience=EXCLUDED.audience, token_type=EXCLUDED.token_type, claim_policy=EXCLUDED.claim_policy, updated_at=EXCLUDED.updated_at, username_token_identifier=EXCLUDED.username_token_identifier;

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
