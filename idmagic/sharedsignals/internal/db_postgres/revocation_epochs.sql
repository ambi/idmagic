-- name: FindAgentRevocationEpoch :one
SELECT agent_id,tenant_id,epoch,reason,advanced_at,source_event_id,announced
FROM agent_revocation_epochs WHERE tenant_id=$1 AND agent_id=$2;

-- name: AdvanceAgentRevocationEpoch :one
-- 同じ時刻でも、まだ伝えていない前進なら伝え終えたことにして成功する。
INSERT INTO agent_revocation_epochs (agent_id,tenant_id,epoch,reason,advanced_at,source_event_id)
VALUES ($1,$2,$3,$4,$5,$6)
ON CONFLICT (agent_id) DO UPDATE SET
 epoch=EXCLUDED.epoch,reason=EXCLUDED.reason,advanced_at=EXCLUDED.advanced_at,
 source_event_id=EXCLUDED.source_event_id,announced=TRUE
 WHERE EXCLUDED.epoch > agent_revocation_epochs.epoch
    OR (EXCLUDED.epoch = agent_revocation_epochs.epoch AND NOT agent_revocation_epochs.announced)
RETURNING agent_id,tenant_id,epoch,reason,advanced_at,source_event_id,announced;

-- name: FindUserRevocationEpoch :one
SELECT user_id,tenant_id,epoch,reason,advanced_at,source_event_id,announced
FROM user_revocation_epochs WHERE tenant_id=$1 AND user_id=$2;

-- name: AdvanceUserRevocationEpoch :one
-- 同じ時刻でも、まだ伝えていない前進なら伝え終えたことにして成功する。
INSERT INTO user_revocation_epochs (user_id,tenant_id,epoch,reason,advanced_at,source_event_id)
VALUES ($1,$2,$3,$4,$5,$6)
ON CONFLICT (user_id) DO UPDATE SET
 epoch=EXCLUDED.epoch,reason=EXCLUDED.reason,advanced_at=EXCLUDED.advanced_at,
 source_event_id=EXCLUDED.source_event_id,announced=TRUE
 WHERE EXCLUDED.epoch > user_revocation_epochs.epoch
    OR (EXCLUDED.epoch = user_revocation_epochs.epoch AND NOT user_revocation_epochs.announced)
RETURNING user_id,tenant_id,epoch,reason,advanced_at,source_event_id,announced;

-- name: RecordAgentRevocationEpoch :exec
-- 呼び出し側のトランザクションでエポックを進め、まだ伝えていない前進として残す。
INSERT INTO agent_revocation_epochs (agent_id,tenant_id,epoch,reason,advanced_at,source_event_id,announced)
VALUES ($1,$2,$3,$4,$5,$6,FALSE)
ON CONFLICT (agent_id) DO UPDATE SET
 epoch=EXCLUDED.epoch,reason=EXCLUDED.reason,advanced_at=EXCLUDED.advanced_at,
 source_event_id=EXCLUDED.source_event_id,announced=FALSE
 WHERE EXCLUDED.epoch > agent_revocation_epochs.epoch;

-- name: RecordUserRevocationEpoch :exec
-- 呼び出し側のトランザクションでエポックを進め、まだ伝えていない前進として残す。
INSERT INTO user_revocation_epochs (user_id,tenant_id,epoch,reason,advanced_at,source_event_id,announced)
VALUES ($1,$2,$3,$4,$5,$6,FALSE)
ON CONFLICT (user_id) DO UPDATE SET
 epoch=EXCLUDED.epoch,reason=EXCLUDED.reason,advanced_at=EXCLUDED.advanced_at,
 source_event_id=EXCLUDED.source_event_id,announced=FALSE
 WHERE EXCLUDED.epoch > user_revocation_epochs.epoch;
