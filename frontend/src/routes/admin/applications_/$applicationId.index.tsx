import { createFileRoute } from '@tanstack/react-router'
import {
  getAdminApplication,
  getAdminIntegrationEndpoints,
  listApplicationAssignments,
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
    // Microsoft Entra ID のアプリは、Entra のテナントと連携したドメインと、割り当てがないことの警告を示す。
    const [entraFederation, entraAssignments] =
      detail.wsfed?.wtrealm === ENTRA_REALM
        ? await Promise.all([
            listEntraFederationDomains(params.applicationId),
            listApplicationAssignments(params.applicationId),
          ])
        : [undefined, undefined]
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      detail,
      entraFederation,
      entraAssigned: entraAssignments ? entraAssignments.length > 0 : undefined,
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
