import { createFileRoute } from '@tanstack/react-router'
import { listAdminRoleUsers, listRoleDefinitions } from '../../api/admin'
import { request } from '../../api/core'
import { AdminRolesPage } from '../../features/admin-roles/AdminRolesPage'
import type { AdminRolePolicy } from '../../types'
import { requirePortalAccount } from '../-guards'
import { PageMarker } from '../-page'

type AdminRoleListResponse = { roles: AdminRolePolicy[] }

export const Route = createFileRoute('/admin/roles')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [definitions, policies, users] = await Promise.all([
      listRoleDefinitions(),
      request<AdminRoleListResponse>('/api/admin/v1/policy/roles'),
      listAdminRoleUsers(),
    ])
    return {
      actorUsername: account.preferred_username,
      csrfToken: account.csrf_token,
      definitions,
      policies: policies.roles,
      users,
    }
  },
  component: AdminRolesRoute,
})

function AdminRolesRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-roles">
      <AdminRolesPage {...data} />
    </PageMarker>
  )
}
