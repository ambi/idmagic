import { checkAccess } from '../../api/admin'
import { MCP_OPERATION_TYPE, MCP_STAGES, type McpStage } from '../../lib/mcpAccess'

// StageConclusion は、利用者と Agent の組がその段階で実行できるかの結論である (REQ-OAUTH2-120)。
export type StageConclusion = 'allowed' | 'userMissing' | 'agentMissing' | 'bothMissing' | 'other'

// conclude は三つの判定から結論を決める。Agent を選ばなければ、利用者だけの判定で決める。
export function conclude(decisions: {
  pair?: boolean
  user: boolean
  agent?: boolean
}): StageConclusion {
  if (decisions.agent === undefined) return decisions.user ? 'allowed' : 'userMissing'
  if (decisions.pair) return 'allowed'
  if (!decisions.user && decisions.agent) return 'userMissing'
  if (decisions.user && !decisions.agent) return 'agentMissing'
  if (!decisions.user && !decisions.agent) return 'bothMissing'
  return 'other'
}

// checkStages は段階ごとに判定を求める。結論を画面で規則から計算せず、評価と同じ判定に求める。
// どれかの判定を求められなければ失敗を投げ、結論を示さない。
export async function checkStages(
  csrfToken: string,
  serverID: string,
  userID: string,
  agentID?: string,
): Promise<Record<McpStage, StageConclusion>> {
  const permitted = async (
    stage: McpStage,
    subject: { type: string; id: string },
    actor?: string,
  ) =>
    (
      await checkAccess(csrfToken, {
        resource_type: MCP_OPERATION_TYPE,
        resource_id: serverID,
        relation: stage,
        subject_type: subject.type,
        subject_id: subject.id,
        ...(actor ? { actor_chain: [{ type: 'agent', id: actor }] } : {}),
      })
    ).permitted
  const entries = await Promise.all(
    MCP_STAGES.map(async (stage): Promise<[McpStage, StageConclusion]> => {
      const user = { type: 'user', id: userID }
      if (!agentID) return [stage, conclude({ user: await permitted(stage, user) })]
      const [pair, userOnly, agentOnly] = await Promise.all([
        permitted(stage, user, agentID),
        permitted(stage, user),
        permitted(stage, { type: 'agent', id: agentID }),
      ])
      return [stage, conclude({ pair, user: userOnly, agent: agentOnly })]
    }),
  )
  return Object.fromEntries(entries) as Record<McpStage, StageConclusion>
}

// widestStage は、主体が判定で持つ最も広い段階を返す。どの段階も持たなければ null を返す。
// Group を通した割当も判定が含める (REQ-AUTHORIZATION-016)。判定を求められなければ失敗を投げる。
export async function widestStage(
  csrfToken: string,
  serverID: string,
  subject: { type: string; id: string },
): Promise<McpStage | null> {
  const permitted = await Promise.all(
    MCP_STAGES.map(
      async (stage) =>
        (
          await checkAccess(csrfToken, {
            resource_type: MCP_OPERATION_TYPE,
            resource_id: serverID,
            relation: stage,
            subject_type: subject.type,
            subject_id: subject.id,
          })
        ).permitted,
    ),
  )
  const index = permitted.lastIndexOf(true)
  return index < 0 ? null : MCP_STAGES[index]
}
