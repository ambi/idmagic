import { createFileRoute } from '@tanstack/react-router'
import { listAllAdminOAuth2Clients, listIdentityProviderConnections } from '../../../api/admin'
import { AdminCrossAppAccessNewRedeemPage } from '../../../features/admin-cross-app-access/AdminCrossAppAccessCreatePages'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/cross-app-access_/new-redeem')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [clients, providers] = await Promise.all([
      listAllAdminOAuth2Clients(),
      listIdentityProviderConnections(),
    ])
    return {
      clients,
      providers,
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
    }
  },
  component: AdminCrossAppAccessNewRedeemRoute,
})

function AdminCrossAppAccessNewRedeemRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-cross-app-access-new-redeem">
      <AdminCrossAppAccessNewRedeemPage {...data} />
    </PageMarker>
  )
}
