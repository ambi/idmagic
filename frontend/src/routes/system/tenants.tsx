import { createFileRoute } from '@tanstack/react-router'
import { listAdminTenants } from '../../api'
import { SystemTenantsPage } from '../../features/system-tenants/SystemTenantsPage'
import { requireSystemAccount } from '../-guards'
import { PageMarker } from '../-page'

export const Route = createFileRoute('/system/tenants')({
  loader: async ({ location }) => {
    const account = await requireSystemAccount(location.pathname, location.searchStr)
    const tenants = await listAdminTenants()
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      tenants,
    }
  },
  component: SystemTenantsRoute,
})

function SystemTenantsRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="system-tenants">
      <SystemTenantsPage {...data} />
    </PageMarker>
  )
}
