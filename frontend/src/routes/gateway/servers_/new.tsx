import { createFileRoute } from '@tanstack/react-router'
import { listUpstreamOAuthConnectors } from '../../../api'
import { GatewayServerCreatePage } from '../../../features/gateway-console/GatewayServerCreatePage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/gateway/servers_/new')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      connectors: await listUpstreamOAuthConnectors(),
    }
  },
  component: () => (
    <PageMarker kind="gateway-server-create">
      <GatewayServerCreatePage {...Route.useLoaderData()} />
    </PageMarker>
  ),
})
