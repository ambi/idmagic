import { createFileRoute } from '@tanstack/react-router'
import { AdminApplicationTemplateCreatePage } from '../../../features/admin-applications/AdminApplicationTemplateCreatePage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/applications_/templates/$templateId/new')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    return { csrfToken: account.csrf_token, actorUsername: account.preferred_username }
  },
  component: AdminApplicationTemplateCreateRoute,
})

function AdminApplicationTemplateCreateRoute() {
  const data = Route.useLoaderData()
  const { templateId } = Route.useParams()
  return (
    <PageMarker kind="admin-application-template-create">
      <AdminApplicationTemplateCreatePage {...data} templateID={templateId} />
    </PageMarker>
  )
}
