import {
  getAdminGroup,
  getMcpResourceServer,
  listAdminAgents,
  listAdminGroups,
  listAdminUsers,
  listRelationTuples,
  RELATION_TUPLE_LIST_LIMIT,
} from '../../../api/admin'
import { listWagProviders } from '../../../api/wag'
import { MCP_OPERATION_TYPE } from '../../../lib/mcpAccess'

// loadServerAssignments は、MCP サーバーの登録と割当と、割当の主体の名前を引く一覧を読む。
export async function loadServerAssignments(resourceServerID: string) {
  const [server, assignments, users, groups, agents, wagProviders] = await Promise.all([
    getMcpResourceServer(resourceServerID),
    listRelationTuples({
      resource_type: MCP_OPERATION_TYPE,
      resource_id: resourceServerID,
    }),
    listAdminUsers(),
    listAdminGroups(),
    listAdminAgents(),
    // 発行ポリシーを取得できなくても、ほかの種類の割当は操作できるようにする (REQ-OAUTH2-119)。
    listWagProviders().catch(() => null),
  ])
  // Group の一覧は先頭のページだけなので、割り当て済みの Group は個別に読み、人かエージェントかを決める。
  const known = new Set(groups.map((group) => group.id))
  const missing = new Set(
    assignments.tuples
      .filter((tuple) => tuple.subject_type === 'group' && !known.has(tuple.subject_id))
      .map((tuple) => tuple.subject_id),
  )
  const assignedGroups = await Promise.all(
    [...missing].map((id) =>
      getAdminGroup(id).then(
        (detail) => [detail.group],
        // 削除済みの Group は ID のまま示し、割当を取り消せるようにする。
        () => [],
      ),
    ),
  )
  return {
    server,
    tuples: assignments.tuples,
    truncated: assignments.tuples.length >= RELATION_TUPLE_LIST_LIMIT,
    users,
    groups: [...groups, ...assignedGroups.flat()],
    agents,
    wagProviders,
  }
}
