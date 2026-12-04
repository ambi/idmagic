import { createFileRoute } from '@tanstack/react-router'
import { getEntraFederationDomain } from '../../../api/admin'
import { AdminEntraFederationDomainPage } from '../../../features/admin-entra-federation/AdminEntraFederationDomainPage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/applications_/$applicationId/entra/$domain')({
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      applicationID: params.applicationId,
      detail: await getEntraFederationDomain(params.applicationId, params.domain),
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
