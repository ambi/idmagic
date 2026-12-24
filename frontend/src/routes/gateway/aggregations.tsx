import { createFileRoute } from '@tanstack/react-router'
import { listMcpGateways, listMcpResourceServers } from '../../api'
import { GatewayAggregationsPage } from '../../features/gateway-console/GatewayAggregationsPage'
import { requirePortalAccount } from '../-guards'
import { PageMarker } from '../-page'

export const Route = createFileRoute('/gateway/aggregations')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [gateways, servers] = await Promise.all([listMcpGateways(), listMcpResourceServers()])
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      gateways,
      servers,
    }
  },
  component: () => (
    <PageMarker kind="gateway-aggregations">
      <GatewayAggregationsPage {...Route.useLoaderData()} />
    </PageMarker>
  ),
})
