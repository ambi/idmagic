-- name: FindSsfReceiverConfigByStream :one
SELECT stream_id,tenant_id,trusted_issuer,jwks_uri,jwks,accepted_audiences
FROM ssf_receiver_configs WHERE tenant_id=$1 AND stream_id=$2;

-- name: CreateSsfReceiverConfig :exec
INSERT INTO ssf_receiver_configs (stream_id,tenant_id,trusted_issuer,jwks_uri,jwks,accepted_audiences)
VALUES ($1,$2,$3,$4,$5,$6);
