import { createFileRoute } from '@tanstack/react-router'
import { listMcpGateways } from '../../api'
import { AdminMcpGatewaysPage } from '../../features/admin-mcp-resource-servers/AdminMcpGatewaysPage'
import { requirePortalAccount } from '../-guards'
import { PageMarker } from '../-page'

export const Route = createFileRoute('/admin/mcp-gateways')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      gateways: await listMcpGateways(),
    }
  },
  component: GatewayList,
})

function GatewayList() {
  return (
    <PageMarker kind="admin-mcp-gateways">
      <AdminMcpGatewaysPage {...Route.useLoaderData()} />
    </PageMarker>
  )
}
