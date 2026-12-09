import { createFileRoute } from '@tanstack/react-router'
import { listRoleDefinitions } from '../../../api/admin'
import { request } from '../../../api/core'
import { AdminGroupCreatePage } from '../../../features/admin-groups/AdminGroupCreatePage'
import type { TenantGroupAttributeSchema } from '../../../types'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/groups_/new')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [groupAttributeSchema, roleDefinitions] = await Promise.all([
      request<TenantGroupAttributeSchema>('/api/admin/v1/tenant/group-attribute-schema'),
      listRoleDefinitions(),
    ])
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      groupAttributeSchema,
      roleDefinitions,
    }
  },
  component: AdminGroupCreateRoute,
})

function AdminGroupCreateRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-group-create">
      <AdminGroupCreatePage {...data} />
    </PageMarker>
  )
}
