import { createFileRoute } from '@tanstack/react-router'
import { listMcpGateways, listMcpResourceServers } from '../../../api'
import { AuthenticationAPIError } from '../../../api/core'
import { SelfHostedGatewayPage } from '../../../features/gateway-console/SelfHostedGatewayPage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/gateway/self-hosted_/$gatewayId')({
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [gateways, resourceServers] = await Promise.all([
      listMcpGateways(),
      listMcpResourceServers(),
    ])
    const gateway = gateways.find(
      (item) => item.id === params.gatewayId && item.hosting === 'self_hosted',
    )
    if (!gateway) throw new AuthenticationAPIError('Gateway not found.', 'not_found')
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      gateway,
      resourceServers,
      otherGateways: gateways.filter((item) => item !== gateway),
    }
  },
  component: () => (
    <PageMarker kind="gateway-self-hosted-detail">
      <SelfHostedGatewayPage {...Route.useLoaderData()} />
    </PageMarker>
  ),
})
