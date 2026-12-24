import { createFileRoute } from '@tanstack/react-router'
import { getMcpGateway, listMcpGateways, listMcpResourceServers } from '../../../api'
import { AdminMcpGatewayDetailPage } from '../../../features/admin-mcp-resource-servers/AdminMcpGatewayDetailPage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/mcp-gateways_/$gatewayId')({
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [gateway, resourceServers, gateways] = await Promise.all([
      getMcpGateway(params.gatewayId),
      listMcpResourceServers(),
      listMcpGateways(),
    ])
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      gateway,
      resourceServers,
      otherGateways: gateways.filter((item) => item.id !== gateway.id),
    }
  },
  component: GatewayDetail,
})

function GatewayDetail() {
  return (
    <PageMarker kind="admin-mcp-gateway-detail">
      <AdminMcpGatewayDetailPage {...Route.useLoaderData()} />
    </PageMarker>
  )
}
