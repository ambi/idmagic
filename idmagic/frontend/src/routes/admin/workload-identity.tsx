import { createFileRoute } from '@tanstack/react-router'
import { listWorkloadTrustBundles } from '../../api/admin'
import { getWagSettings, listWagProviders } from '../../api/wag'
import { AdminWorkloadTrustBundlesPage } from '../../features/admin-workload-identity/AdminWorkloadTrustBundlesPage'
import { loadRejectionEvents } from '../../features/admin-workload-identity/rejections'
import { requirePortalAccount } from '../-guards'
import { PageMarker } from '../-page'

export const Route = createFileRoute('/admin/workload-identity')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [trustBundles, wagProviders, wagSettings, rejections] = await Promise.all([
      listWorkloadTrustBundles(),
      listWagProviders(),
      getWagSettings(),
      loadRejectionEvents(),
    ])
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      trustBundles,
      wagProviders,
      wagSettings,
      rejectionEvents: rejections.events,
      rejectionsUnavailable: rejections.unavailable,
      rejectionsTruncated: rejections.truncated,
    }
  },
  component: AdminWorkloadTrustBundlesRoute,
})

function AdminWorkloadTrustBundlesRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-workload-identity">
      <AdminWorkloadTrustBundlesPage {...data} />
    </PageMarker>
  )
}
