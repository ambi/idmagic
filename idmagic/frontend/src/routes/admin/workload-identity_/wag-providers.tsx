import { createFileRoute } from '@tanstack/react-router'
import { getWagSettings, listWagProviders } from '../../../api/wag'
import { AdminWagProvidersPage } from '../../../features/admin-workload-identity/AdminWagProviders'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/workload-identity_/wag-providers')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [providers, settings] = await Promise.all([listWagProviders(), getWagSettings()])
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      providers,
      settings,
    }
  },
  component: WagProvidersRoute,
})
function WagProvidersRoute() {
  return (
    <PageMarker kind="admin-wag-providers">
      <AdminWagProvidersPage {...Route.useLoaderData()} />
    </PageMarker>
  )
}
