import { createFileRoute } from '@tanstack/react-router'
import {
  getAdminGroup,
  getMcpResourceServer,
  listMcpGateways,
  withMcpGateway,
  listAdminAgents,
  listAdminGroups,
  listAdminUsers,
  listRelationTuples,
  RELATION_TUPLE_LIST_LIMIT,
} from '../../../api/admin'
import { listWagProviders } from '../../../api/wag'
import { AdminMcpResourceServerDetailPage } from '../../../features/admin-mcp-resource-servers/AdminMcpResourceServerDetailPage'
import { MCP_OPERATION_TYPE } from '../../../lib/mcpAccess'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/mcp-resource-servers_/$resourceServerId/')({
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [server, assignments, users, groups, agents, wagProviders, gateways] = await Promise.all([
      getMcpResourceServer(params.resourceServerId),
      listRelationTuples({
        resource_type: MCP_OPERATION_TYPE,
        resource_id: params.resourceServerId,
      }),
      listAdminUsers(),
      listAdminGroups(),
      listAdminAgents(),
      // 発行ポリシーを取得できなくても、ほかの種類の割当は操作できるようにする (REQ-OAUTH2-119)。
      listWagProviders().catch(() => null),
      listMcpGateways(),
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
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      server: withMcpGateway(server, gateways),
      tuples: assignments.tuples,
      truncated: assignments.tuples.length >= RELATION_TUPLE_LIST_LIMIT,
      users,
      groups: [...groups, ...assignedGroups.flat()],
      agents,
      wagProviders,
    }
  },
  component: () => (
    <PageMarker kind="admin-mcp-resource-server-detail">
      <AdminMcpResourceServerDetailPage {...Route.useLoaderData()} />
    </PageMarker>
  ),
})
