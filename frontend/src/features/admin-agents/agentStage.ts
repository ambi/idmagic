import { checkAccess } from '../../api/admin'
import { MCP_OPERATION_TYPE, MCP_STAGES, type McpStage } from '../../lib/mcpAccess'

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
