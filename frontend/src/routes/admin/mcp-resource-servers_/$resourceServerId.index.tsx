import { createFileRoute } from '@tanstack/react-router'
import { AdminMcpResourceServerDetailPage } from '../../../features/admin-mcp-resource-servers/AdminMcpResourceServerDetailPage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'
import { loadServerAssignments } from './-assignments'

export const Route = createFileRoute('/admin/mcp-resource-servers_/$resourceServerId/')({
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    return {
      actorUsername: account.preferred_username,
      ...(await loadServerAssignments(params.resourceServerId)),
    }
  },
  component: () => (
    <PageMarker kind="admin-mcp-resource-server-detail">
      <AdminMcpResourceServerDetailPage {...Route.useLoaderData()} />
    </PageMarker>
  ),
})
