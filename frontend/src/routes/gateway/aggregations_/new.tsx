import { createFileRoute } from '@tanstack/react-router'
import { listMcpGateways, listMcpResourceServers } from '../../../api'
import { GatewayAggregationPage } from '../../../features/gateway-console/GatewayAggregationPage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/gateway/aggregations_/new')({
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
    <PageMarker kind="gateway-aggregation-create">
      <GatewayAggregationPage {...Route.useLoaderData()} />
    </PageMarker>
  ),
})
