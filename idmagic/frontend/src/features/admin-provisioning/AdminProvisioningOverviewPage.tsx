import type { AdminApplicationResponse, ProvisioningConnection } from '../../types'
import { AdminShell } from '../../components/AdminShell'
import { useState } from 'react'
import { listAdminTenantProvisioningConnections } from '../../api/admin'
import { Card } from '../../components/ui/card'
import { applicationProvisioningURL } from '../../lib/applicationNavigation'
import { createFormatters, useDictionary, useLocale } from '../../lib/i18n'
import { domainLabelsDictionary } from '../../lib/i18n/domainLabels.i18n'
import { adminProvisioningOverviewDictionary } from './AdminProvisioningOverviewPage.i18n'

function formatDate(value: string | null | undefined, locale: string, unknown: string): string {
  if (!value) return unknown
  return createFormatters(locale).formatDateTimeWithSeconds(value)
}

export function AdminProvisioningOverviewPage({
  actorUsername,
  connections: initial,
  applications,
}: {
  actorUsername?: string
  connections: ProvisioningConnection[]
  applications: AdminApplicationResponse[]
}) {
  const t = useDictionary(adminProvisioningOverviewDictionary)
  const labels = useDictionary(domainLabelsDictionary)
  const [connections, setConnections] = useState(initial)
  const { locale } = useLocale()
  const appNames = new Map(applications.map((a) => [a.id, a.name]))

  return (
    <AdminShell
      active="provisioning"
      actorUsername={actorUsername}
      title={t.overviewHeading}
      description={t.overviewDescription}
      list={{
        displayed: connections.length,
        onRefresh: async () => setConnections(await listAdminTenantProvisioningConnections()),
      }}
    >
      <p className="mb-4 rounded-lg border border-blue-200 bg-blue-50 px-4 py-3 text-sm leading-6 text-blue-900">
        {t.overviewGuidanceNotice}
      </p>
      <Card className="overflow-hidden">
        {connections.length === 0 ? (
          <p className="m-5 text-sm text-slate-600">{t.overviewEmptyNotice}</p>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead className="bg-slate-50 text-left text-xs font-semibold uppercase tracking-wide text-slate-500">
                <tr>
                  <th className="px-4 py-3">{t.tableHeaderApplication}</th>
                  <th className="px-4 py-3">{t.tableHeaderBaseUrl}</th>
                  <th className="px-4 py-3">{t.statusFieldLabel}</th>
                  <th className="px-4 py-3">{t.healthFieldLabel}</th>
                  <th className="px-4 py-3">{t.tableHeaderLastFullSync}</th>
                </tr>
              </thead>
              <tbody>
                {connections.map((c) => (
                  <tr
                    key={c.application_id}
                    className="border-t border-slate-100 hover:bg-slate-50"
                  >
                    <td className="px-4 py-3">
                      <a
                        href={applicationProvisioningURL(c.application_id)}
                        className="font-medium text-accent-foreground hover:underline"
                      >
                        {appNames.get(c.application_id) ?? c.application_id}
                      </a>
                    </td>
                    <td className="max-w-xs truncate px-4 py-3 font-mono text-xs">{c.base_url}</td>
                    <td className="px-4 py-3">
                      <span
                        className={`rounded-md px-2 py-0.5 text-xs font-medium ${
                          c.status === 'active'
                            ? 'bg-emerald-50 text-emerald-700'
                            : 'bg-slate-100 text-slate-500'
                        }`}
                      >
                        {c.status === 'active'
                          ? labels.provisioningStatusActive
                          : labels.provisioningStatusDisabled}
                      </span>
                    </td>
                    <td className="px-4 py-3">
                      <span
                        className={`rounded-md px-2 py-0.5 text-xs font-medium ${
                          c.health === 'ok'
                            ? 'bg-emerald-50 text-emerald-700'
                            : c.health === 'degraded'
                              ? 'bg-amber-50 text-amber-700'
                              : 'bg-red-50 text-red-700'
                        }`}
                      >
                        {c.health === 'ok'
                          ? labels.provisioningHealthOk
                          : c.health === 'degraded'
                            ? labels.provisioningHealthDegraded
                            : labels.provisioningHealthQuarantined}
                      </span>
                    </td>
                    <td className="px-4 py-3 text-xs text-slate-500">
                      {formatDate(c.last_full_sync_at, locale, t.neverSyncedLabel)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </AdminShell>
  )
}
