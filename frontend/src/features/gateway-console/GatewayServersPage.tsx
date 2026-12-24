import { IconPlugConnected, IconPlus, IconTrash } from '@tabler/icons-react'
import { useState } from 'react'
import {
  deleteMcpResourceServer,
  deleteUpstreamOAuthConnector,
  listMcpGateways,
  listMcpResourceServers,
  listUpstreamOAuthConnectors,
  updateMcpGateway,
} from '../../api'
import { ConfirmActionDialog } from '../../components/ConfirmActionDialog'
import { GatewayShell } from '../../components/GatewayShell'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Toast } from '../../components/ui/toast'
import { gatewayURL } from '../../lib/gatewayNav'
import { useDictionary } from '../../lib/i18n'
import type { McpGateway, McpResourceServer, UpstreamOAuthConnector } from '../../types'
import { gatewayConsoleDictionary } from './gatewayConsole.i18n'
import {
  type RelayedServer,
  relayedServers,
  serverErrorMessage,
  unusedConnector,
  upstreamsInput,
} from './gatewayServers'

type Data = {
  gateways: McpGateway[]
  servers: McpResourceServer[]
  connectors: UpstreamOAuthConnector[]
}

// GatewayServersPage は IdMagic の Gateway が中継する MCP サーバーの一覧である。どの Gateway に載るかは示さない
// (REQ-OAUTH2-127)。
export function GatewayServersPage({
  csrfToken,
  actorUsername,
  ...initial
}: Data & { csrfToken: string; actorUsername?: string }) {
  const t = useDictionary(gatewayConsoleDictionary)
  const [data, setData] = useState<Data>(initial)
  const [target, setTarget] = useState<RelayedServer>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const items = relayedServers(data.gateways, data.servers)
  const connector = target && unusedConnector(target, data.gateways, data.connectors)

  async function refresh() {
    const [gateways, servers, connectors] = await Promise.all([
      listMcpGateways(),
      listMcpResourceServers(),
      listUpstreamOAuthConnectors(),
    ])
    setData({ gateways, servers, connectors })
  }

  // 公開 URL を先に止め、参照のなくなった登録と外部サービスを続けて消す。
  async function remove(item: RelayedServer) {
    setBusy(true)
    setError('')
    try {
      await updateMcpGateway(csrfToken, item.gateway.id, {
        upstreams: upstreamsInput(item.gateway).filter(
          (entry) => entry.path !== item.upstream.path,
        ),
      })
      await deleteMcpResourceServer(csrfToken, item.id)
      if (connector) await deleteUpstreamOAuthConnector(csrfToken, connector.id)
      setNotice(t.deletedNotice.replace('{name}', item.name))
      setTarget(undefined)
    } catch (cause) {
      setError(serverErrorMessage(cause, t, t.deleteFailed))
    }
    // 途中で失敗しても、消えたものを一覧に残さない。
    await refresh().catch(() => undefined)
    setBusy(false)
  }

  return (
    <GatewayShell
      active="servers"
      actorUsername={actorUsername}
      title={t.serversTitle}
      description={t.serversDescription}
      list={{ total: items.length, displayed: items.length, onRefresh: refresh }}
      actions={
        <Button nativeButton={false} render={<a href={gatewayURL('servers', 'new')} />}>
          <IconPlus size={17} aria-hidden="true" />
          {t.addServer}
        </Button>
      }
    >
      {error && !target ? <Alert variant="destructive">{error}</Alert> : null}
      <Toast message={notice} onDismiss={() => setNotice('')} />
      <Card className="min-w-0 overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead className="bg-slate-50 text-xs font-semibold text-slate-500">
            <tr>
              <th className="px-4 py-3">{t.name}</th>
              <th className="px-4 py-3">{t.publicURL}</th>
              <th className="px-4 py-3">{t.authentication}</th>
              <th className="px-4 py-3 text-right">{t.tools}</th>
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
                    href={gatewayURL('servers', item.id)}
                  >
                    {item.name}
                  </a>
                </td>
                <td className="break-all px-4 py-3 font-mono text-xs text-slate-500">
                  {item.upstream.resource}
                </td>
                <td className="px-4 py-3">
                  {item.upstream.authentication === 'upstream_oauth'
                    ? (data.connectors.find((entry) => entry.id === item.upstream.connector_id)
                        ?.name ?? t.authenticationOAuth)
                    : t.authenticationToken}
                </td>
                <td className="px-4 py-3 text-right">
                  {Object.keys(item.upstream.gateway_rules?.tools ?? {}).length}
                </td>
                <td className="px-4 py-3 text-right">
                  <Button
                    type="button"
                    variant="destructive"
                    disabled={busy || item.aggregations.length > 0}
                    aria-label={`${t.delete}: ${item.name}`}
                    onClick={() => {
                      setError('')
                      setTarget(item)
                    }}
                  >
                    <IconTrash size={16} aria-hidden="true" />
                    {t.delete}
                  </Button>
                  {item.aggregations.length > 0 ? (
                    <p className="mt-1 text-xs text-slate-500">
                      {t.serverAggregated.replace('{paths}', item.aggregations.join(', '))}
                    </p>
                  ) : null}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {items.length === 0 ? (
          <div className="flex min-h-40 flex-col items-center justify-center px-6 text-center text-sm text-slate-500">
            <IconPlugConnected size={24} className="text-slate-400" aria-hidden="true" />
            <p className="mt-3">{t.serversEmpty}</p>
          </div>
        ) : null}
      </Card>
      {target ? (
        <ConfirmActionDialog
          title={t.deleteServerTitle}
          target={target.name}
          description={t.deleteServerDescription}
          details={
            connector ? (
              <p className="text-sm">{t.deleteServerConnector.replace('{name}', connector.name)}</p>
            ) : undefined
          }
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
