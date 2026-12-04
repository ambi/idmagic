import { createFileRoute } from '@tanstack/react-router'
import {
  getAdminApplication,
  getAdminIntegrationEndpoints,
  listEntraFederationDomains,
  listSamlIDPProfiles,
} from '../../../api/admin'
import { AdminApplicationDetailPage } from '../../../features/admin-applications/AdminApplicationDetailPage'
import { ENTRA_REALM } from '../../../features/admin-entra-federation/entraNavigation'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/applications_/$applicationId/')({
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [detail, integrationEndpoints, samlIDPProfiles] = await Promise.all([
      getAdminApplication(params.applicationId),
      getAdminIntegrationEndpoints(),
      listSamlIDPProfiles(),
    ])
    // Microsoft 365 のアプリは、Entra のテナントと連携したドメインを詳細に示す。
    const entraFederation =
      detail.wsfed?.wtrealm === ENTRA_REALM
        ? await listEntraFederationDomains(params.applicationId)
        : undefined
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      detail,
      entraFederation,
      integrationEndpoints,
      samlIDPProfiles,
    }
  },
  component: AdminApplicationDetailRoute,
})

function AdminApplicationDetailRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-application-detail">
      <AdminApplicationDetailPage {...data} />
    </PageMarker>
  )
}
