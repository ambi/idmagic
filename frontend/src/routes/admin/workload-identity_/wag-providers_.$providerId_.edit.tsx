import { createFileRoute } from '@tanstack/react-router'
import { getWagProvider } from '../../../api/wag'
import { AdminWagProviderFormPage } from '../../../features/admin-workload-identity/AdminWagProviders'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/workload-identity_/wag-providers_/$providerId_/edit')({
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      provider: await getWagProvider(params.providerId),
    }
  },
  component: WagProviderEditRoute,
})
function WagProviderEditRoute() {
  return (
    <PageMarker kind="admin-wag-provider-edit">
      <AdminWagProviderFormPage {...Route.useLoaderData()} />
    </PageMarker>
  )
}
