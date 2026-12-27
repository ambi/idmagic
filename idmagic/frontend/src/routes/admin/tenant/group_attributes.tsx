import type { TenantGroupAttributeSchemaResponse } from '../../../types'
import { createFileRoute } from '@tanstack/react-router'
import { request } from '../../../api/core'
import { AdminTenantGroupAttributesPage } from '../../../features/admin-tenants/AdminTenantGroupAttributesPage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/tenant/group_attributes')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const schema = await request<TenantGroupAttributeSchemaResponse>(
      '/api/admin/v1/tenant/group-attribute-schema',
    )
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      schema,
    }
  },
  component: AdminTenantGroupAttributesRoute,
})

function AdminTenantGroupAttributesRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-tenant-group-attributes">
      <AdminTenantGroupAttributesPage {...data} />
    </PageMarker>
  )
}
