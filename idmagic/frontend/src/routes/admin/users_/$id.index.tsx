import type { TenantUserAttributeSchemaResponse } from '../../../types'
import { createFileRoute } from '@tanstack/react-router'
import { getAdminUser, getUserRisk } from '../../../api/admin'
import { request } from '../../../api/core'
import { AdminUserDetailPage } from '../../../features/admin-users/AdminUserDetailPage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/users_/$id/')({
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [user, risk, schema] = await Promise.all([
      getAdminUser(params.id),
      getUserRisk(params.id),
      request<TenantUserAttributeSchemaResponse>('/api/admin/v1/tenant/user-attribute-schema'),
    ])
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      user,
      risk,
      schema,
    }
  },
  component: AdminUserDetailRoute,
})

function AdminUserDetailRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-user-detail">
      <AdminUserDetailPage {...data} />
    </PageMarker>
  )
}
