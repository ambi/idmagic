import { createFileRoute } from '@tanstack/react-router'
import { getAdminAgent, getAdminUser } from '../../../api/admin'
import { AdminAgentEditPage } from '../../../features/admin-agents/AdminAgentEditPage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/agents_/$agentId/edit')({
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const agent = await getAdminAgent(params.agentId)
    // 所有者の名前だけを引く。所有者が削除されていれば、名前を省いて ID のまま表示する。
    const ownerName = await getAdminUser(agent.owner_user_id).then(
      (owner) => owner.preferred_username,
      () => undefined,
    )
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      agent,
      ownerName,
    }
  },
  component: AdminAgentEditRoute,
})

function AdminAgentEditRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-agent-edit">
      <AdminAgentEditPage key={data.agent.id} {...data} />
    </PageMarker>
  )
}
