import { createFileRoute } from '@tanstack/react-router'
import { listAdminRoleUsers, listRoleDefinitions } from '../../../api/admin'
import { AuthenticationAPIError, request } from '../../../api/core'
import { AdminRoleDetailPage } from '../../../features/admin-roles/AdminRolesPage'
import type { AdminRolePolicy } from '../../../types'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

type AdminRoleListResponse = { roles: AdminRolePolicy[] }

export const Route = createFileRoute('/admin/roles_/$name')({
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [definitions, policies, users] = await Promise.all([
      listRoleDefinitions(),
      request<AdminRoleListResponse>('/api/admin/v1/policy/roles'),
      listAdminRoleUsers(),
    ])
    const definition = definitions.find((item) => item.name === params.name)
    if (!definition) throw new AuthenticationAPIError('Role not found.', 'not_found')
    const usernames = users
      .filter((user) => user.roles?.includes(params.name))
      .map((user) => user.preferred_username)
    return {
      actorUsername: account.preferred_username,
      definition,
      policy: policies.roles.find((role) => role.name === params.name),
      count: usernames.length,
      usernames,
    }
  },
  component: AdminRoleDetailRoute,
})

function AdminRoleDetailRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-role-detail">
      <AdminRoleDetailPage {...data} />
    </PageMarker>
  )
}
