import { createFileRoute } from '@tanstack/react-router'
import { listAllAdminApplications, listAllAdminOAuth2Clients } from '../../../api/admin'
import { AdminCrossAppAccessNewIssuePage } from '../../../features/admin-cross-app-access/AdminCrossAppAccessCreatePages'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/cross-app-access_/new-issue')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [clients, applications] = await Promise.all([
      listAllAdminOAuth2Clients(),
      listAllAdminApplications(),
    ])
    return {
      clients,
      applications,
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
    }
  },
  component: AdminCrossAppAccessNewIssueRoute,
})

function AdminCrossAppAccessNewIssueRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-cross-app-access-new-issue">
      <AdminCrossAppAccessNewIssuePage {...data} />
    </PageMarker>
  )
}
