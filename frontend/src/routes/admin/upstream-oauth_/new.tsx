import { createFileRoute, useRouter } from '@tanstack/react-router'
import { AdminUpstreamOAuthCreatePage } from '../../../features/admin-upstream-oauth/AdminUpstreamOAuthCreatePage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/upstream-oauth_/new')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    return { csrfToken: account.csrf_token, actorUsername: account.preferred_username }
  },
  component: CreateRoute,
})
function CreateRoute() {
  const router = useRouter()
  return (
    <PageMarker kind="admin-upstream-oauth-create">
      <AdminUpstreamOAuthCreatePage
        {...Route.useLoaderData()}
        onCreated={async () => {
          await router.invalidate()
          await router.navigate({
            to: '/admin/upstream-oauth',
            state: { upstreamOAuthCreated: true },
          })
        }}
      />
    </PageMarker>
  )
}
