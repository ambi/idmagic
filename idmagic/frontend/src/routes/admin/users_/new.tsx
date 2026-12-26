import { createFileRoute } from '@tanstack/react-router'
import { listRoleDefinitions } from '../../../api/admin'
import { AdminUserCreatePage } from '../../../features/admin-users/AdminUserCreatePage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/users_/new')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const roleDefinitions = await listRoleDefinitions()
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      roleDefinitions,
    }
  },
  component: AdminUserCreateRoute,
})

function AdminUserCreateRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-user-create">
      <AdminUserCreatePage {...data} />
    </PageMarker>
  )
}
