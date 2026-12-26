import { createFileRoute } from '@tanstack/react-router'
import { getEntraFederationDomain, listApplicationAssignments } from '../../../api/admin'
import { AdminEntraFederationDomainPage } from '../../../features/admin-entra-federation/AdminEntraFederationDomainPage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/applications_/$applicationId/entra/$domain')({
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [detail, assignments] = await Promise.all([
      getEntraFederationDomain(params.applicationId, params.domain),
      listApplicationAssignments(params.applicationId),
    ])
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      applicationID: params.applicationId,
      detail,
      assigned: assignments.length > 0,
    }
  },
  component: AdminEntraFederationDomainRoute,
})

function AdminEntraFederationDomainRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-entra-federation-domain">
      <AdminEntraFederationDomainPage {...data} />
    </PageMarker>
  )
}
