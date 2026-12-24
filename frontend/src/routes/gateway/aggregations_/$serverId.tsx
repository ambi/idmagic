import { createFileRoute } from '@tanstack/react-router'
import { listMcpGateways, listMcpResourceServers, withMcpGateway } from '../../../api'
import { AuthenticationAPIError } from '../../../api/core'
import { GatewayAggregationPage } from '../../../features/gateway-console/GatewayAggregationPage'
import { managedGateways } from '../../../features/gateway-console/gatewayServers'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/gateway/aggregations_/$serverId')({
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [gateways, servers] = await Promise.all([listMcpGateways(), listMcpResourceServers()])
    const server = servers.find((item) => item.id === params.serverId)
    for (const gateway of managedGateways(gateways)) {
      const aggregation = gateway.aggregations.find(
        (item) => item.resource_server_id === params.serverId,
      )
      if (server && aggregation) {
        return {
          csrfToken: account.csrf_token,
          actorUsername: account.preferred_username,
          gateways,
          servers,
          saved: { server: withMcpGateway(server, gateways), gateway, aggregation },
        }
      }
    }
    throw new AuthenticationAPIError('MCP server not found.', 'not_found')
  },
  component: () => (
    <PageMarker kind="gateway-aggregation-detail">
      <GatewayAggregationPage {...Route.useLoaderData()} />
    </PageMarker>
  ),
})
