-- name: FindSsfTransmitterConfigByStream :one
SELECT stream_id,tenant_id,delivery_endpoint,audience,delivery_authorization,max_delivery_attempts
FROM ssf_transmitter_configs WHERE tenant_id=$1 AND stream_id=$2;

-- name: CreateSsfTransmitterConfig :exec
INSERT INTO ssf_transmitter_configs (stream_id,tenant_id,delivery_endpoint,audience,delivery_authorization,max_delivery_attempts)
VALUES ($1,$2,$3,$4,$5,$6);

-- name: LockSsfTransmitterConfig :one
SELECT stream_id,tenant_id,delivery_endpoint,audience,delivery_authorization,max_delivery_attempts
FROM ssf_transmitter_configs WHERE tenant_id=$1 AND stream_id=$2 FOR UPDATE;

-- name: UpdateSsfTransmitterConfig :exec
UPDATE ssf_transmitter_configs SET delivery_endpoint = @delivery_endpoint,audience = @audience,
 delivery_authorization = @delivery_authorization,max_delivery_attempts = @max_delivery_attempts
WHERE tenant_id = @tenant_id AND stream_id = @stream_id;
