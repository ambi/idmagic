import { createFileRoute } from '@tanstack/react-router'
import { getTenantUserAttributeSchema, listApiTokens } from '../../../api/admin'
import { AdminDirectoryConnectorCreatePage } from '../../../features/admin-directory-connectors/AdminDirectoryConnectorCreatePage'
import { requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/admin/directory-connectors_/new')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    const [tokens, schema] = await Promise.all([listApiTokens(), getTenantUserAttributeSchema()])
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      tokens,
      attributes: schema.attributes,
    }
  },
  component: AdminDirectoryConnectorCreateRoute,
})

function AdminDirectoryConnectorCreateRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="admin-directory-connector-create">
      <AdminDirectoryConnectorCreatePage {...data} />
    </PageMarker>
  )
}
