import { createFileRoute } from '@tanstack/react-router'
import { AdminMcpResourceServerAssignmentsPage } from '../../../features/admin-mcp-resource-servers/AdminMcpResourceServerAssignmentsPage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'
import { loadServerAssignments } from './-assignments'

export const Route = createFileRoute('/admin/mcp-resource-servers_/$resourceServerId/assignments')({
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      ...(await loadServerAssignments(params.resourceServerId)),
    }
  },
  component: () => (
    <PageMarker kind="admin-mcp-resource-server-assignments">
      <AdminMcpResourceServerAssignmentsPage {...Route.useLoaderData()} />
    </PageMarker>
  ),
})
