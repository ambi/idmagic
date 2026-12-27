import type { TenantUserAttributeSchemaResponse } from '../../../types'
import { createFileRoute } from '@tanstack/react-router'
import { getAdminUser, listRoleDefinitions } from '../../../api/admin'
import { request } from '../../../api/core'
import { AdminUserEditPage } from '../../../features/admin-users/AdminUserEditPage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/users_/$id/edit')({
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [user, schema, roleDefinitions] = await Promise.all([
      getAdminUser(params.id),
      request<TenantUserAttributeSchemaResponse>('/api/admin/v1/tenant/user-attribute-schema'),
      listRoleDefinitions(),
    ])
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      user,
      schema,
      roleDefinitions,
    }
  },
  component: AdminUserEditRoute,
})

function AdminUserEditRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-user-edit">
      <AdminUserEditPage {...data} />
    </PageMarker>
  )
}
