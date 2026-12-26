import { IconArrowLeft, IconPlus } from '@tabler/icons-react'
import { useState } from 'react'
import { AuthenticationAPIError, updateMcpGateway } from '../../api'
import { ConfirmActionDialog } from '../../components/ConfirmActionDialog'
import { CopyableValue } from '../../components/CopyableValue'
import { GatewayShell } from '../../components/GatewayShell'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Toast } from '../../components/ui/toast'
import { gatewayURL, issuerURL } from '../../lib/gatewayNav'
import { useDictionary } from '../../lib/i18n'
import type { McpGateway, McpGatewayUpstream, McpResourceServer } from '../../types'
import { detailURL } from '../admin-mcp-resource-servers/AdminMcpResourceServersShared'
import { gatewayConsoleDictionary } from './gatewayConsole.i18n'
import { upstreamsInput } from './gatewayServers'
import { SelfHostedUpstreamEditor } from './SelfHostedUpstreamEditor'

// SelfHostedGatewayPage は、自分で運用するゲートウェイが守る MCP サーバーと、配置に使う設定の例を示す
// (REQ-OAUTH2-088、REQ-OAUTH2-127)。
export function SelfHostedGatewayPage({
  csrfToken,
  actorUsername,
  gateway: initial,
  resourceServers,
  otherGateways = [],
}: {
  csrfToken: string
  actorUsername?: string
  gateway: McpGateway
  resourceServers: McpResourceServer[]
  otherGateways?: McpGateway[]
}) {
  const t = useDictionary(gatewayConsoleDictionary)
  const [gateway, setGateway] = useState(initial)
  const [servers, setServers] = useState(resourceServers)
  // editing は編集中の公開パスで、空文字列は追加を表す。
  const [editing, setEditing] = useState<string>()
  const [removing, setRemoving] = useState<McpGateway['upstreams'][number]>()
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [busy, setBusy] = useState(false)

  const edited = gateway.upstreams.find((item) => item.path === editing)
  // ほかの上流か集約に対応する接続先は選べない (REQ-OAUTH2-127)。
  const occupied = new Set(
    [gateway, ...otherGateways].flatMap((item) =>
      [...item.upstreams, ...item.aggregations].map((entry) => entry.resource_server_id),
    ),
  )
  const available = servers.filter(
    (server) => !occupied.has(server.id) || server.id === edited?.resource_server_id,
  )

  async function save(upstreams: McpGatewayUpstream[]) {
    setGateway(await updateMcpGateway(csrfToken, gateway.id, { upstreams }))
    setNotice(t.updatedNotice.replace('{name}', gateway.name))
  }

  async function remove(path: string) {
    setBusy(true)
    setError('')
    try {
      await save(upstreamsInput(gateway).filter((item) => item.path !== path))
      setRemoving(undefined)
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.saveFailed)
    } finally {
      setBusy(false)
    }
  }

  return (
    <GatewayShell
      active="self-hosted"
      actorUsername={actorUsername}
      title={gateway.name}
      description={t.selfHostedDescription}
      actions={
        <Button
          variant="outline"
          nativeButton={false}
          render={<a href={gatewayURL('self-hosted')} />}
        >
          <IconArrowLeft size={16} aria-hidden="true" />
          {t.backToList}
        </Button>
      }
    >
      <Toast message={notice} onDismiss={() => setNotice('')} />
      <div className="space-y-4">
        <Card className="p-4">
          <CopyableValue
            id="gateway-client-id"
            value={gateway.client_id}
            copyLabel={t.gatewayClientID}
          />
        </Card>
        <Card className="space-y-4 p-4">
          <div className="flex items-center justify-between gap-3">
            <h2 className="text-base font-semibold">{t.protectedServers}</h2>
            <Button type="button" disabled={busy} onClick={() => setEditing('')}>
              <IconPlus size={17} aria-hidden="true" />
              {t.addProtected}
            </Button>
          </div>
          {gateway.upstreams.length === 0 ? (
            <p className="text-sm text-slate-500">{t.protectedEmpty}</p>
          ) : null}
          {gateway.upstreams.map((item) => (
            <div
              key={item.path}
              className="flex items-center justify-between gap-3 border-t border-slate-100 pt-3"
            >
              <div className="min-w-0">
                <a className="font-semibold underline" href={detailURL(item.resource_server_id)}>
                  {servers.find((server) => server.id === item.resource_server_id)?.name ??
                    item.path}
                </a>
                <p className="break-all font-mono text-xs text-slate-500">{item.resource}</p>
              </div>
              <div className="flex gap-2">
                <Button
                  type="button"
                  variant="outline"
                  disabled={busy}
                  onClick={() => setEditing(item.path)}
                >
                  {t.edit}
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  disabled={busy}
                  onClick={() => {
                    setError('')
                    setRemoving(item)
                  }}
                >
                  {t.remove}
                </Button>
              </div>
            </div>
          ))}
          {editing === undefined ? null : (
            <SelfHostedUpstreamEditor
              key={editing}
              csrfToken={csrfToken}
              gateway={gateway}
              upstream={edited}
              servers={available}
              onServerCreated={(server) => setServers((previous) => [...previous, server])}
              onCancel={() => setEditing(undefined)}
              onSave={async (upstream) => {
                await save([
                  ...upstreamsInput(gateway).filter((item) => item.path !== editing),
                  upstream,
                ])
                setEditing(undefined)
              }}
            />
          )}
        </Card>
        <Card className="space-y-3 p-4">
          <h2 className="text-base font-semibold">{t.config}</h2>
          <p className="text-sm text-slate-600">{t.configHelp}</p>
          <CopyableValue
            id="gateway-config"
            multiline
            copyLabel={t.config}
            value={exampleConfiguration(gateway, servers)}
          />
        </Card>
      </div>
      {removing ? (
        <ConfirmActionDialog
          title={t.removeProtectedTitle}
          target={removing.path}
          description={t.removeProtectedDescription}
          confirmLabel={t.remove}
          busy={busy}
          error={error}
          onClose={() => setRemoving(undefined)}
          onConfirm={() => void remove(removing.path)}
        />
      ) : null}
    </GatewayShell>
  )
}

// exampleConfiguration は設定の例である。規則は最初のスコープを求める読み取りのツールを一つだけ示す。
function exampleConfiguration(gateway: McpGateway, servers: McpResourceServer[]): string {
  const scopesOf = (id: string) => servers.find((server) => server.id === id)?.scopes ?? []
  return [
    'listen: 127.0.0.1:8080',
    'idmagic:',
    `  realm_url: ${issuerURL()}`,
    `  client_id: ${JSON.stringify(gateway.client_id)}`,
    '  client_secret_file: /etc/idmagic-mcp-gateway/client-secret',
    'upstreams:',
    ...gateway.upstreams.flatMap((upstream) => [
      `  - resource: ${JSON.stringify(upstream.resource)}`,
      `    upstream: http://127.0.0.1:3000/${upstream.path}`,
      `    scopes: ${JSON.stringify(scopesOf(upstream.resource_server_id))}`,
      ...(upstream.downstream
        ? [
            '    downstream:',
            `      resource: ${JSON.stringify(upstream.downstream.resource)}`,
            `      dpop_key_file: /etc/idmagic-mcp-gateway/${upstream.path}-dpop.pem`,
          ]
        : []),
      '    rules:',
      '      tools:',
      `        read_document: { scopes: ${JSON.stringify(scopesOf(upstream.resource_server_id).slice(0, 1))} }`,
    ]),
  ].join('\n')
}
