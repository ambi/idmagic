import { createFileRoute } from '@tanstack/react-router'
import {
  getMcpResourceServer,
  listMcpGateways,
  listUpstreamOAuthConnectors,
  withMcpGateway,
} from '../../../api'
import { AuthenticationAPIError } from '../../../api/core'
import { GatewayServerPage } from '../../../features/gateway-console/GatewayServerPage'
import { managedGateways } from '../../../features/gateway-console/gatewayServers'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/gateway/servers_/$serverId')({
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [server, gateways, connectors] = await Promise.all([
      getMcpResourceServer(params.serverId),
      listMcpGateways(),
      listUpstreamOAuthConnectors(),
    ])
    for (const gateway of managedGateways(gateways)) {
      const upstream = gateway.upstreams.find((item) => item.resource_server_id === server.id)
      if (upstream) {
        return {
          csrfToken: account.csrf_token,
          actorUsername: account.preferred_username,
          server: withMcpGateway(server, gateways),
          gateway,
          upstream,
          connectors,
        }
      }
    }
    throw new AuthenticationAPIError('MCP server not found.', 'not_found')
  },
  component: () => (
    <PageMarker kind="gateway-server-detail">
      <GatewayServerPage {...Route.useLoaderData()} />
    </PageMarker>
  ),
})
