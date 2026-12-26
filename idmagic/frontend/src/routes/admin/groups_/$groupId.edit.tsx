import { createFileRoute } from '@tanstack/react-router'
import { getAdminGroup, listRoleDefinitions } from '../../../api/admin'
import { request } from '../../../api/core'
import { AdminGroupEditPage } from '../../../features/admin-groups/AdminGroupEditPage'
import type { TenantGroupAttributeSchema, TenantUserAttributeSchema } from '../../../types'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/groups_/$groupId/edit')({
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [{ group }, schema, groupAttributeSchema, roleDefinitions] = await Promise.all([
      getAdminGroup(params.groupId),
      request<TenantUserAttributeSchema>('/api/admin/v1/tenant/user-attribute-schema'),
      request<TenantGroupAttributeSchema>('/api/admin/v1/tenant/group-attribute-schema'),
      listRoleDefinitions(),
    ])
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      group,
      schema,
      groupAttributeSchema,
      roleDefinitions,
    }
  },
  component: AdminGroupEditRoute,
})

function AdminGroupEditRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-group-edit">
      <AdminGroupEditPage {...data} />
    </PageMarker>
  )
}
