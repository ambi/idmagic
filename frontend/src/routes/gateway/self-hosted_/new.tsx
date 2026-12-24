import { createFileRoute } from '@tanstack/react-router'
import { SelfHostedGatewayCreatePage } from '../../../features/gateway-console/SelfHostedGatewayCreatePage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/gateway/self-hosted_/new')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    return { csrfToken: account.csrf_token, actorUsername: account.preferred_username }
  },
  component: () => (
    <PageMarker kind="gateway-self-hosted-create">
      <SelfHostedGatewayCreatePage {...Route.useLoaderData()} />
    </PageMarker>
  ),
})
