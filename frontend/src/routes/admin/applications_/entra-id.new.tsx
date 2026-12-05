import { createFileRoute } from '@tanstack/react-router'
import { AdminMicrosoft365RegisterPage } from '../../../features/admin-entra-federation/AdminEntraFederationPage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/applications_/entra-id/new')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    return { csrfToken: account.csrf_token, actorUsername: account.preferred_username }
  },
  component: AdminEntraIdRegisterRoute,
})

function AdminEntraIdRegisterRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-entra-id-register">
      <AdminMicrosoft365RegisterPage {...data} />
    </PageMarker>
  )
}
