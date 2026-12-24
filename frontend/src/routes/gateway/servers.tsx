import { createFileRoute } from '@tanstack/react-router'
import { listMcpGateways, listMcpResourceServers, listUpstreamOAuthConnectors } from '../../api'
import { GatewayServersPage } from '../../features/gateway-console/GatewayServersPage'
import { requirePortalAccount } from '../-guards'
import { PageMarker } from '../-page'

export const Route = createFileRoute('/gateway/servers')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [gateways, servers, connectors] = await Promise.all([
      listMcpGateways(),
      listMcpResourceServers(),
      listUpstreamOAuthConnectors(),
    ])
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      gateways,
      servers,
      connectors,
    }
  },
  component: () => (
    <PageMarker kind="gateway-servers">
      <GatewayServersPage {...Route.useLoaderData()} />
    </PageMarker>
  ),
})
