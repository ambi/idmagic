import type { AdminIntegrationEndpointCatalog } from '../../types'
import { AdminShell } from '../../components/AdminShell'
import { ApiTokensTab } from '../../components/ApiTokensTab'
import { apiTokensDictionary } from '../../components/ApiTokensTab.i18n'
import { useDictionary } from '../../lib/i18n'

export function AdminApiTokensPage({
  csrfToken,
  actorUsername,
  integrationEndpoints,
  create = false,
}: {
  csrfToken: string
  actorUsername?: string
  integrationEndpoints: AdminIntegrationEndpointCatalog
  create?: boolean
}) {
  const t = useDictionary(apiTokensDictionary)
  return (
    <AdminShell
      active="api-tokens"
      actorUsername={actorUsername}
      title={create ? t.newTokenHeading : t.apiTokensHeading}
    >
      <ApiTokensTab
        csrfToken={csrfToken}
        integrationEndpoints={integrationEndpoints}
        actorUsername={actorUsername}
        screen={create ? 'create' : 'list'}
      />
    </AdminShell>
  )
}
