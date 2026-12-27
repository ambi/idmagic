import type { McpResourceServerResponse } from '../../types'
import { checkAccess } from '../../api/admin'
import { MCP_OPERATION_TYPE, MCP_USE_RELATION, type McpAssignmentRange } from '../../lib/mcpAccess'

// allowedRange は、判定で Agent がこの接続先に持つ範囲を返す。割当がなければ null を返す。
// Group を通した割当も判定が含める (REQ-AUTHORIZATION-016)。判定を求められなければ失敗を投げる。
export async function allowedRange(
  csrfToken: string,
  server: McpResourceServerResponse,
  agentID: string,
): Promise<McpAssignmentRange | null> {
  const permitted = async (scope?: string) =>
    (
      await checkAccess(csrfToken, {
        resource_type: MCP_OPERATION_TYPE,
        resource_id: server.id,
        relation: MCP_USE_RELATION,
        subject_type: 'agent',
        subject_id: agentID,
        ...(scope ? { scope } : {}),
      })
    ).permitted
  if (await permitted()) return 'all'
  const checks = await Promise.all(server.scopes.map((scope) => permitted(scope)))
  const scopes = server.scopes.filter((_, index) => checks[index])
  return scopes.length > 0 ? scopes : null
}
