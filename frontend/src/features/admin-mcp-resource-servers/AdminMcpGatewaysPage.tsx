import { IconPlus, IconRoute, IconTrash } from '@tabler/icons-react'
import { useState } from 'react'
import { AuthenticationAPIError, deleteMcpGateway, listMcpGateways, tenantURL } from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { ConfirmActionDialog } from '../../components/ConfirmActionDialog'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Toast } from '../../components/ui/toast'
import { useDictionary } from '../../lib/i18n'
import { commonDictionary } from '../../lib/i18n/common.i18n'
import type { McpGateway } from '../../types'
import { adminMcpGatewaysDictionary } from './AdminMcpGatewayPages.i18n'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import { gatewayDetailURL } from './AdminMcpResourceServersShared'

export function AdminMcpGatewaysPage({
  csrfToken,
  actorUsername,
  gateways,
}: {
  csrfToken: string
  actorUsername?: string
  gateways: McpGateway[]
}) {
  const t = useDictionary(adminMcpGatewaysDictionary)
  const labels = useDictionary(adminMcpResourceServersDictionary)
  const common = useDictionary(commonDictionary)
  const [items, setItems] = useState(gateways)
  const [target, setTarget] = useState<McpGateway | null>(null)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [busy, setBusy] = useState(false)

  async function remove(gateway: McpGateway) {
    setBusy(true)
    setError('')
    try {
      await deleteMcpGateway(csrfToken, gateway.id)
      setItems((previous) => previous.filter((item) => item.id !== gateway.id))
      setNotice(t.deletedNotice.replace('{name}', gateway.name))
      setTarget(null)
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : labels.deleteFailedError)
    } finally {
      setBusy(false)
    }
  }

  return (
    <AdminShell
      active="mcp-gateways"
      actorUsername={actorUsername}
      title={t.title}
      description={t.description}
      list={{
        total: items.length,
        displayed: items.length,
        onRefresh: async () => setItems(await listMcpGateways()),
      }}
      actions={
        <Button nativeButton={false} render={<a href={tenantURL('/admin/mcp-gateways/new')} />}>
          <IconPlus size={17} aria-hidden="true" />
          {t.create}
        </Button>
      }
    >
      <Toast message={notice} onDismiss={() => setNotice('')} />
      <Card className="min-w-0 overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead className="bg-slate-50 text-xs font-semibold text-slate-500">
            <tr>
              <th className="px-4 py-3">{labels.nameLabel}</th>
              <th className="px-4 py-3">{labels.hostingMode}</th>
              <th className="px-4 py-3 text-right">{t.upstreams}</th>
              <th className="px-4 py-3 text-right">{t.aggregations}</th>
              <th className="px-4 py-3">
                <span className="sr-only">{labels.delete}</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {items.map((item) => (
              <tr key={item.id} className="border-t border-slate-100 hover:bg-slate-50">
                <td className="px-4 py-3">
                  <a
                    className="font-semibold text-slate-900 underline"
                    href={gatewayDetailURL(item.id)}
                  >
                    {item.name}
                  </a>
                </td>
                <td className="px-4 py-3">
                  {item.hosting === 'managed' ? labels.managed : labels.selfHosted}
                </td>
                <td className="px-4 py-3 text-right">{item.upstreams.length}</td>
                <td className="px-4 py-3 text-right">{item.aggregations.length}</td>
                <td className="px-4 py-3 text-right">
                  <Button
                    type="button"
                    variant="destructive"
                    disabled={busy}
                    aria-label={`${labels.delete}: ${item.name}`}
                    onClick={() => {
                      setError('')
                      setTarget(item)
                    }}
                  >
                    <IconTrash size={16} aria-hidden="true" />
                    {labels.delete}
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {items.length === 0 ? (
          <div className="flex min-h-40 flex-col items-center justify-center px-6 text-center text-sm text-slate-500">
            <IconRoute size={24} className="text-slate-400" aria-hidden="true" />
            <p className="mt-3">{t.empty}</p>
            <p className="mt-1">{t.emptyHelp}</p>
          </div>
        ) : null}
      </Card>
      {target ? (
        <ConfirmActionDialog
          title={t.deleteTitle}
          target={target.name}
          description={common.deleteResourceDescription}
          confirmLabel={labels.delete}
          busy={busy}
          error={error}
          onClose={() => setTarget(null)}
          onConfirm={() => void remove(target)}
        />
      ) : null}
    </AdminShell>
  )
}
