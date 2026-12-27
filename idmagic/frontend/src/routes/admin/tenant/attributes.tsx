import type { TenantUserAttributeSchemaResponse } from '../../../types'
import { createFileRoute } from '@tanstack/react-router'
import { request } from '../../../api/core'
import { AdminTenantAttributesPage } from '../../../features/admin-tenants/AdminTenantAttributesPage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/tenant/attributes')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const schema = await request<TenantUserAttributeSchemaResponse>(
      '/api/admin/v1/tenant/user-attribute-schema',
    )
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      schema,
    }
  },
  component: AdminTenantAttributesRoute,
})

function AdminTenantAttributesRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-tenant-attributes">
      <AdminTenantAttributesPage {...data} />
    </PageMarker>
  )
}
