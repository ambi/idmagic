import type { AdminConsentResponse } from '../../types'
import { createFileRoute } from '@tanstack/react-router'
import { listAdminAgentDelegations } from '../../api/admin'
import { request } from '../../api/core'
import { AdminConsentsPage } from '../../features/admin-consents/AdminConsentsPage'
import { requirePortalAccount } from '../-guards'
import { PageMarker } from '../-page'

type AdminConsentListResponse = { consents: AdminConsentResponse[] }

export const Route = createFileRoute('/admin/consents')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [consents, delegations] = await Promise.all([
      request<AdminConsentListResponse>('/api/admin/v1/consents'),
      listAdminAgentDelegations(),
    ])
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      consents: consents.consents,
      delegations,
    }
  },
  component: AdminConsentsRoute,
})

function AdminConsentsRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-consents">
      <AdminConsentsPage {...data} />
    </PageMarker>
  )
}
