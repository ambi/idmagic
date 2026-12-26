import { createFileRoute } from '@tanstack/react-router'
import { getWagProvider } from '../../../api/wag'
import { AdminWagProviderDetailPage } from '../../../features/admin-workload-identity/AdminWagProviders'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/workload-identity_/wag-providers_/$providerId')({
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      provider: await getWagProvider(params.providerId),
    }
  },
  component: WagProviderDetailRoute,
})
function WagProviderDetailRoute() {
  return (
    <PageMarker kind="admin-wag-provider-detail">
      <AdminWagProviderDetailPage {...Route.useLoaderData()} />
    </PageMarker>
  )
}
