import { IconPlus, IconStack2, IconTrash } from '@tabler/icons-react'
import { useState } from 'react'
import {
  deleteMcpResourceServer,
  listMcpGateways,
  listMcpResourceServers,
  updateMcpGateway,
} from '../../api'
import { ConfirmActionDialog } from '../../components/ConfirmActionDialog'
import { GatewayShell } from '../../components/GatewayShell'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Toast } from '../../components/ui/toast'
import { gatewayURL } from '../../lib/gatewayNav'
import { useDictionary } from '../../lib/i18n'
import type { McpGateway, McpResourceServer } from '../../types'
import { gatewayConsoleDictionary } from './gatewayConsole.i18n'
import { aggregationsInput, managedGateways, serverErrorMessage } from './gatewayServers'

type Aggregation = {
  id: string
  name: string
  gateway: McpGateway
  entry: McpGateway['aggregations'][number]
}

// GatewayAggregationsPage は、中継する MCP サーバーを一つの公開 URL にまとめる集約の一覧である (REQ-OAUTH2-129)。
export function GatewayAggregationsPage({
  csrfToken,
  actorUsername,
  ...initial
}: {
  csrfToken: string
  actorUsername?: string
  gateways: McpGateway[]
  servers: McpResourceServer[]
}) {
  const t = useDictionary(gatewayConsoleDictionary)
  const [data, setData] = useState(initial)
  const [target, setTarget] = useState<Aggregation>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const managed = managedGateways(data.gateways)
  const items: Aggregation[] = managed.flatMap((gateway) =>
    gateway.aggregations.map((entry) => ({
      id: entry.resource_server_id,
      name:
        data.servers.find((server) => server.id === entry.resource_server_id)?.name ?? entry.path,
      gateway,
      entry,
    })),
  )
  const available = managed.some((gateway) => gateway.upstreams.length > 0)

  async function refresh() {
    const [gateways, servers] = await Promise.all([listMcpGateways(), listMcpResourceServers()])
    setData({ gateways, servers })
  }

  async function remove(item: Aggregation) {
    setBusy(true)
    setError('')
    try {
      await updateMcpGateway(csrfToken, item.gateway.id, {
        aggregations: aggregationsInput(item.gateway).filter(
          (entry) => entry.path !== item.entry.path,
        ),
      })
      await deleteMcpResourceServer(csrfToken, item.id)
      setNotice(t.deletedNotice.replace('{name}', item.name))
      setTarget(undefined)
    } catch (cause) {
      setError(serverErrorMessage(cause, t, t.deleteFailed))
    }
    await refresh().catch(() => undefined)
    setBusy(false)
  }

  return (
    <GatewayShell
      active="aggregations"
      actorUsername={actorUsername}
      title={t.aggregationsTitle}
      description={t.aggregationsDescription}
      list={{ total: items.length, displayed: items.length, onRefresh: refresh }}
      actions={
        available ? (
          <Button nativeButton={false} render={<a href={gatewayURL('aggregations', 'new')} />}>
            <IconPlus size={17} aria-hidden="true" />
            {t.addAggregation}
          </Button>
        ) : null
      }
    >
      <Toast message={notice} onDismiss={() => setNotice('')} />
      <Card className="min-w-0 overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead className="bg-slate-50 text-xs font-semibold text-slate-500">
            <tr>
              <th className="px-4 py-3">{t.name}</th>
              <th className="px-4 py-3">{t.publicURL}</th>
              <th className="px-4 py-3">{t.members}</th>
              <th className="px-4 py-3">
                <span className="sr-only">{t.delete}</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {items.map((item) => (
              <tr key={item.id} className="border-t border-slate-100 hover:bg-slate-50">
                <td className="px-4 py-3">
                  <a
                    className="font-semibold text-slate-900 underline"
                    href={gatewayURL('aggregations', item.id)}
                  >
                    {item.name}
                  </a>
                </td>
                <td className="break-all px-4 py-3 font-mono text-xs text-slate-500">
                  {item.entry.resource}
                </td>
                <td className="px-4 py-3">
                  {item.entry.members.map((member) => member.upstream_path).join(', ')}
                </td>
                <td className="px-4 py-3 text-right">
                  <Button
                    type="button"
                    variant="destructive"
                    disabled={busy}
                    aria-label={`${t.delete}: ${item.name}`}
                    onClick={() => {
                      setError('')
                      setTarget(item)
                    }}
                  >
                    <IconTrash size={16} aria-hidden="true" />
                    {t.delete}
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {items.length === 0 ? (
          <div className="flex min-h-40 flex-col items-center justify-center px-6 text-center text-sm text-slate-500">
            <IconStack2 size={24} className="text-slate-400" aria-hidden="true" />
            <p className="mt-3">{available ? t.aggregationsEmpty : t.aggregationsNoServers}</p>
          </div>
        ) : null}
      </Card>
      {target ? (
        <ConfirmActionDialog
          title={t.deleteAggregationTitle}
          target={target.name}
          description={t.deleteServerDescription}
          confirmLabel={t.delete}
          busy={busy}
          error={error}
          onClose={() => setTarget(undefined)}
          onConfirm={() => void remove(target)}
        />
      ) : null}
    </GatewayShell>
  )
}
