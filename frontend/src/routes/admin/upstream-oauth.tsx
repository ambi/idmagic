import { createFileRoute, useLocation } from '@tanstack/react-router'
import { listUpstreamOAuthConnectors } from '../../api/admin'
import { AdminUpstreamOAuthPage } from '../../features/admin-upstream-oauth/AdminUpstreamOAuthPage'
import { requirePortalAccount } from '../-guards'
import { PageMarker } from '../-page'

declare module '@tanstack/history' {
  interface HistoryState {
    upstreamOAuthCreated?: boolean
  }
}

export const Route = createFileRoute('/admin/upstream-oauth')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      connectors: await listUpstreamOAuthConnectors(),
    }
  },
  component: AdminUpstreamOAuthRoute,
})

function AdminUpstreamOAuthRoute() {
  const data = Route.useLoaderData()
  const justCreated = useLocation({
    select: (location) => Boolean(location.state.upstreamOAuthCreated),
  })
  return (
    <PageMarker kind="admin-upstream-oauth">
      <AdminUpstreamOAuthPage {...data} justCreated={justCreated} />
    </PageMarker>
  )
}
