import { createFileRoute } from '@tanstack/react-router'
import { getAdminAgent, getAgentSignInPolicy } from '../../../api/admin'
import { AdminAgentDetailPage } from '../../../features/admin-agents/AdminAgentDetailPage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'
import { loadOwnerName } from './-owner'

export const Route = createFileRoute('/admin/agents_/$agentId/')({
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [agent, signInPolicy] = await Promise.all([
      getAdminAgent(params.agentId),
      getAgentSignInPolicy(params.agentId),
    ])
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      agent,
      signInPolicy,
      ownerName: await loadOwnerName(agent),
    }
  },
  component: AdminAgentDetailRoute,
})

function AdminAgentDetailRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-agent-detail">
      <AdminAgentDetailPage {...data} />
    </PageMarker>
  )
}
