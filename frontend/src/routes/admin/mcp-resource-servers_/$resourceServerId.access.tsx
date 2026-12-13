import { createFileRoute } from '@tanstack/react-router'
import {
  getMcpResourceServer,
  listAdminAgents,
  listAdminGroups,
  listAdminUsers,
  listRelationTuples,
  RELATION_TUPLE_LIST_LIMIT,
} from '../../../api/admin'
import { AdminMcpAgentAccessPage } from '../../../features/admin-mcp-resource-servers/AdminMcpAgentAccessPage'
import { listWagProviders } from '../../../api/wag'
import { MCP_OPERATION_TYPE, WAG_POLICY_SUBJECT_TYPE } from '../../../lib/mcpAccess'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/mcp-resource-servers_/$resourceServerId/access')({
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [
      server,
      agents,
      result,
      userTuples,
      groupTuples,
      policyTuples,
      users,
      groups,
      wagProviders,
    ] = await Promise.all([
      getMcpResourceServer(params.resourceServerId),
      listAdminAgents(),
      listRelationTuples({ resource_type: MCP_OPERATION_TYPE, subject_type: 'agent' }),
      listRelationTuples({ resource_type: MCP_OPERATION_TYPE, subject_type: 'user' }),
      listRelationTuples({ resource_type: MCP_OPERATION_TYPE, subject_type: 'group' }),
      listRelationTuples({
        resource_type: MCP_OPERATION_TYPE,
        subject_type: WAG_POLICY_SUBJECT_TYPE,
      }),
      listAdminUsers(),
      listAdminGroups(),
      // 発行ポリシーを取得できなくても、利用者と Group の割り当ては操作できるようにする (REQ-AUTHORIZATION-019)。
      listWagProviders().catch(() => null),
    ])
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      server,
      agents,
      tuples: result.tuples,
      principalTuples: [...userTuples.tuples, ...groupTuples.tuples, ...policyTuples.tuples],
      principalsTruncated: [userTuples, groupTuples, policyTuples].some(
        (page) => page.tuples.length >= RELATION_TUPLE_LIST_LIMIT,
      ),
      users,
      groups,
      wagProviders,
    }
  },
  component: () => (
    <PageMarker kind="admin-mcp-agent-access">
      <AdminMcpAgentAccessPage {...Route.useLoaderData()} />
    </PageMarker>
  ),
})
