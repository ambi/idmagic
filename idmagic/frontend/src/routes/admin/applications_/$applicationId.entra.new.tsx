import { createFileRoute } from '@tanstack/react-router'
import { listWsFedRelyingParties } from '../../../api/admin'
import { AdminEntraFederationAddPage } from '../../../features/admin-entra-federation/AdminEntraFederationPage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/applications_/$applicationId/entra/new')({
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    // 二つ目以降のドメインは、構成済みの sourceAnchor の属性で始める。
    const relyingParties = await listWsFedRelyingParties()
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      applicationID: params.applicationId,
      sourceAnchorAttribute: relyingParties.find(
        (rp) => rp.entra_profile && rp.application_id === params.applicationId,
      )?.entra_profile?.source_anchor_attribute,
    }
  },
  component: AdminEntraFederationAddRoute,
})

function AdminEntraFederationAddRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-entra-federation-add">
      <AdminEntraFederationAddPage {...data} />
    </PageMarker>
  )
}
