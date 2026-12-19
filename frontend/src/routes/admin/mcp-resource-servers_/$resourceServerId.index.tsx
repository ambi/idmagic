import { createFileRoute } from '@tanstack/react-router'
import {
  getMcpResourceServer,
  listMcpGateways,
  withMcpGateway,
  listAdminAgents,
  listAdminApplications,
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
    const [server, applications, assignments, users, groups, agents, wagProviders, gateways] =
      await Promise.all([
        getMcpResourceServer(params.resourceServerId),
        listAdminApplications(),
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
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      server: withMcpGateway(server, gateways),
      applications,
      tuples: assignments.tuples,
      truncated: assignments.tuples.length >= RELATION_TUPLE_LIST_LIMIT,
      users,
      groups,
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
