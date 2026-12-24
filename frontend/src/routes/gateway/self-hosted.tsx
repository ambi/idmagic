import { createFileRoute } from '@tanstack/react-router'
import { listMcpGateways } from '../../api'
import { SelfHostedGatewaysPage } from '../../features/gateway-console/SelfHostedGatewaysPage'
import { requirePortalAccount } from '../-guards'
import { PageMarker } from '../-page'

export const Route = createFileRoute('/gateway/self-hosted')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      gateways: await listMcpGateways(),
    }
  },
  component: () => (
    <PageMarker kind="gateway-self-hosted">
      <SelfHostedGatewaysPage {...Route.useLoaderData()} />
    </PageMarker>
  ),
})
