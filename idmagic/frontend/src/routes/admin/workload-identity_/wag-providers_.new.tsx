import { createFileRoute } from '@tanstack/react-router'
import { AdminWagProviderFormPage } from '../../../features/admin-workload-identity/AdminWagProviders'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/workload-identity_/wag-providers_/new')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    return { csrfToken: account.csrf_token, actorUsername: account.preferred_username }
  },
  component: WagProviderCreateRoute,
})
function WagProviderCreateRoute() {
  return (
    <PageMarker kind="admin-wag-provider-create">
      <AdminWagProviderFormPage {...Route.useLoaderData()} />
    </PageMarker>
  )
}
