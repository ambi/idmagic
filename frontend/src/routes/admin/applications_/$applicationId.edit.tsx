import { createFileRoute } from '@tanstack/react-router'
import {
  getAdminApplication,
  getAppSignInPolicy,
  getTenantUserAttributeSchema,
  listDirectoryConnectors,
  listMcpResourceServers,
  listSamlIDPProfiles,
} from '../../../api/admin'
import { aiConnectionsOf } from '../../../features/admin-applications/AdminApplicationAssignments'
import { AdminApplicationEditPage } from '../../../features/admin-applications/AdminApplicationEditPage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/applications_/$applicationId/edit')({
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [detail, samlIDPProfiles, signInPolicy, servers] = await Promise.all([
      getAdminApplication(params.applicationId),
      listSamlIDPProfiles(),
      getAppSignInPolicy(params.applicationId),
      listMcpResourceServers(),
    ])
    detail.sign_in_policy = signInPolicy
    const [attributeSchema, directoryConnectors] = detail.wsfed
      ? await Promise.all([getTenantUserAttributeSchema(), listDirectoryConnectors()])
      : [undefined, []]
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      detail,
      samlIDPProfiles,
      userAttributes: attributeSchema?.attributes ?? [],
      directoryConnectors,
      aiConnections: aiConnectionsOf(params.applicationId, servers),
      entitlementConnections: servers,
    }
  },
  component: AdminApplicationEditRoute,
})

function AdminApplicationEditRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-application-edit">
      <AdminApplicationEditPage {...data} />
    </PageMarker>
  )
}
