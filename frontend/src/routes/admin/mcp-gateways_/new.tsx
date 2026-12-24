import { createFileRoute } from '@tanstack/react-router'
import { AdminMcpGatewayCreatePage } from '../../../features/admin-mcp-resource-servers/AdminMcpGatewayCreatePage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/mcp-gateways_/new')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    return { csrfToken: account.csrf_token, actorUsername: account.preferred_username }
  },
  component: GatewayCreate,
})

function GatewayCreate() {
  return (
    <PageMarker kind="admin-mcp-gateway-create">
      <AdminMcpGatewayCreatePage {...Route.useLoaderData()} />
    </PageMarker>
  )
}
