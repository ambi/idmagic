-- name: GetAgentSignInPolicy :one
SELECT a.tenant_id, p.agent_id, p.rules, p.created_at, p.updated_at
FROM agent_sign_in_policies p JOIN agents a ON a.id = p.agent_id
WHERE a.tenant_id = $1 AND p.agent_id = $2;

-- name: LockAgentForPolicy :one
SELECT id FROM agents WHERE tenant_id = $1 AND id = $2 FOR UPDATE;

-- name: UpsertAgentSignInPolicy :exec
INSERT INTO agent_sign_in_policies (agent_id, rules, created_at, updated_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (agent_id) DO UPDATE SET
  rules = EXCLUDED.rules,
  updated_at = EXCLUDED.updated_at;
