import type { ProvisioningConnection } from '../../../types'
import { createFileRoute } from '@tanstack/react-router'
import {
  AuthenticationAPIError,
  getAdminApplicationProvisioning,
  listAdminGroups,
} from '../../../api'
import { AdminApplicationProvisioningPage } from '../../../features/admin-applications/AdminApplicationProvisioningPage'
import { getAdminApplication } from '../../../features/admin-applications/applicationApi'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/applications_/$applicationId/provisioning')({
  validateSearch: (search: Record<string, unknown>) => ({
    ...(typeof search.task === 'string' && search.task ? { task: search.task } : {}),
  }),
  loader: async ({ location, params }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [detail, groups] = await Promise.all([
      getAdminApplication(params.applicationId),
      listAdminGroups(),
    ])
    let connection: ProvisioningConnection | null = null
    try {
      connection = await getAdminApplicationProvisioning(params.applicationId)
    } catch (cause) {
      if (!(cause instanceof AuthenticationAPIError && cause.code === 'provisioning_not_found')) {
        throw cause
      }
    }
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      applicationID: params.applicationId,
      applicationName: detail.application.name,
      initialConnection: connection,
      groups,
    }
  },
  component: AdminApplicationProvisioningRoute,
})

function AdminApplicationProvisioningRoute() {
  const data = Route.useLoaderData()
  const { task } = Route.useSearch()
  return (
    <PageMarker kind="admin-application-provisioning">
      <AdminApplicationProvisioningPage {...data} initialTaskID={task} />
    </PageMarker>
  )
}
