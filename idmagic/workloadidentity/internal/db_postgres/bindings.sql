-- name: ListAgentWorkloadBindingsByTrustBundle :many
SELECT id,tenant_id,trust_bundle_id,subject_pattern,agent_id,status,created_at,updated_at,disabled_at
FROM agent_workload_bindings WHERE tenant_id=$1 AND trust_bundle_id=$2 ORDER BY subject_pattern;

-- name: FindAgentWorkloadBindingByID :one
SELECT id,tenant_id,trust_bundle_id,subject_pattern,agent_id,status,created_at,updated_at,disabled_at
FROM agent_workload_bindings WHERE tenant_id=$1 AND id=$2;

-- name: LockAgentWorkloadBinding :one
SELECT id FROM agent_workload_bindings WHERE tenant_id=$1 AND id=$2 FOR UPDATE;

-- name: CreateAgentWorkloadBinding :exec
INSERT INTO agent_workload_bindings (id,tenant_id,trust_bundle_id,subject_pattern,agent_id,status,
 created_at,updated_at,disabled_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9);

-- name: UpdateAgentWorkloadBinding :exec
UPDATE agent_workload_bindings SET subject_pattern = @subject_pattern,agent_id = @agent_id,status = @status,
 updated_at = @updated_at,disabled_at = @disabled_at
WHERE tenant_id = @tenant_id AND id = @id;

-- name: UpdateAgentWorkloadBindingMapping :one
UPDATE agent_workload_bindings
SET subject_pattern=COALESCE(sqlc.narg(subject_pattern)::text,subject_pattern),
 agent_id=COALESCE(sqlc.narg(agent_id)::text::uuid,agent_id),updated_at=sqlc.arg(updated_at)
WHERE tenant_id=sqlc.arg(tenant_id) AND id=sqlc.arg(id)
RETURNING id,tenant_id,trust_bundle_id,subject_pattern,agent_id,status,created_at,updated_at,disabled_at;

-- name: DeleteAgentWorkloadBinding :exec
DELETE FROM agent_workload_bindings WHERE tenant_id=$1 AND id=$2;
