import { createFileRoute } from '@tanstack/react-router'
import { getTenantDefaultSignInPolicy, listAdminGroups, listAdminUsers } from '../../../api/admin'
import { AdminMicrosoft365RegisterPage } from '../../../features/admin-entra-federation/AdminEntraFederationPage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/applications_/microsoft-365/new')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [users, groups, policy] = await Promise.all([
      listAdminUsers({ all: true }),
      listAdminGroups({ all: true }),
      getTenantDefaultSignInPolicy(),
    ])
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      users,
      groups,
      rules: policy.policy.rules,
    }
  },
  component: AdminMicrosoft365RegisterRoute,
})

function AdminMicrosoft365RegisterRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-microsoft-365-register">
      <AdminMicrosoft365RegisterPage {...data} />
    </PageMarker>
  )
}
