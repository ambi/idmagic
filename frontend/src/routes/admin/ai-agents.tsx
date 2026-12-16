import { createFileRoute } from '@tanstack/react-router'
import { AdminAiAgentsPage } from '../../features/admin-ai-agents/AdminAiAgentsPage'
import { requirePortalAccount } from '../-guards'
import { PageMarker } from '../-page'

export const Route = createFileRoute('/admin/ai-agents')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    return { actorUsername: account.preferred_username }
  },
  component: AdminAiAgentsRoute,
})

function AdminAiAgentsRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-ai-agents">
      <AdminAiAgentsPage {...data} />
    </PageMarker>
  )
}
