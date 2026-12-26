import { IconArrowLeft } from '@tabler/icons-react'
import { type FormEvent, useMemo, useState } from 'react'
import { updateMcpGateway, updateMcpResourceServer, updateUpstreamOAuthConnector } from '../../api'
import { CopyableValue } from '../../components/CopyableValue'
import { FieldError } from '../../components/FieldError'
import { GatewayShell } from '../../components/GatewayShell'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Toast } from '../../components/ui/toast'
import { useFormValidation } from '../../lib/form'
import { gatewayURL } from '../../lib/gatewayNav'
import { useDictionary } from '../../lib/i18n'
import type { McpGateway, McpResourceServer, UpstreamOAuthConnector } from '../../types'
import { McpConnectionGuide } from '../admin-mcp-resource-servers/McpConnectionGuide'
import { gatewayConsoleDictionary } from './gatewayConsole.i18n'
import { redirectURL, serverErrorMessage, upstreamsInput } from './gatewayServers'
import { connectorChange, connectorForm, RelayFields } from './RelayFields'
import {
  connectorService,
  emptyConnector,
  type RelayForm,
  relaySchema,
  relayValues,
  selectedConnectorID,
  upstreamInput,
} from './relayForm'
import { ToolDiscoveryPanel } from './ToolDiscoveryPanel'

// GatewayServerPage は中継する MCP サーバーの接続の案内と設定を一つの画面で扱う。追加した後もここへ移り、
// 割当を決める画面と外部サービスに登録するリダイレクト URL を示す (REQ-OAUTH2-140、REQ-UPSTREAMOAUTH-019)。
export function GatewayServerPage({
  csrfToken,
  actorUsername,
  server: initialServer,
  gateway: initialGateway,
  upstream: initialUpstream,
  connectors: initialConnectors,
}: {
  csrfToken: string
  actorUsername?: string
  // server は Gateway の情報を加えた接続先である。
  server: McpResourceServer
  gateway: McpGateway
  upstream: McpGateway['upstreams'][number]
  connectors: UpstreamOAuthConnector[]
}) {
  const t = useDictionary(gatewayConsoleDictionary)
  const [server, setServer] = useState(initialServer)
  const [gateway, setGateway] = useState(initialGateway)
  const [connectors, setConnectors] = useState(initialConnectors)
  const upstream =
    gateway.upstreams.find((item) => item.path === initialUpstream.path) ?? initialUpstream
  const savedConnector = connectors.find((item) => item.id === upstream.connector_id)
  const [form, setForm] = useState<RelayForm>(() => ({
    name: server.name,
    path: upstream.path,
    upstreamURL: upstream.upstream_url ?? '',
    authentication: upstream.authentication ?? 'token_exchange',
    service: upstream.connector_id ? connectorService(upstream.connector_id) : '',
    connector: savedConnector ? connectorForm(savedConnector) : emptyConnector,
    rest: upstream.rest,
    rules: upstream.gateway_rules?.tools ?? {},
    serverScopes: server.scopes.join(' '),
  }))
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const selected = connectors.find((item) => item.id === selectedConnectorID(form))
  const editsConnector = form.authentication === 'upstream_oauth' && selected !== undefined
  const schema = useMemo(() => relaySchema(t, form, editsConnector), [t, form, editsConnector])
  const validation = useFormValidation(schema, relayValues(form))

  async function run(action: () => Promise<void>, success: string) {
    setBusy(true)
    setError('')
    try {
      await action()
      setNotice(success)
    } catch (cause) {
      setError(serverErrorMessage(cause, t, t.saveFailed))
    } finally {
      setBusy(false)
    }
  }

  async function updateConnector(
    id: string,
    input: Parameters<typeof updateUpstreamOAuthConnector>[2],
  ) {
    const updated = await updateUpstreamOAuthConnector(csrfToken, id, input)
    setConnectors((items) => items.map((item) => (item.id === id ? updated : item)))
    return updated
  }

  // 三つの登録を順に更新する。どれも同じ値で繰り返せるので、途中で失敗したらそのまま保存し直せる。
  async function save() {
    const change =
      selected && editsConnector ? connectorChange(form.connector, selected) : undefined
    if (selected && change) {
      const updated = await updateConnector(selected.id, change)
      setForm((current) => ({ ...current, connector: connectorForm(updated) }))
    }
    setGateway(
      await updateMcpGateway(csrfToken, gateway.id, {
        upstreams: upstreamsInput(gateway).map((item) =>
          item.path === upstream.path
            ? { ...upstreamInput(form, item), resource_server_id: item.resource_server_id }
            : item,
        ),
      }),
    )
    const name = form.name.trim()
    if (name !== server.name) {
      await updateMcpResourceServer(csrfToken, server.id, { name })
      setServer({ ...server, name })
    }
  }

  function submit(event: FormEvent) {
    event.preventDefault()
    if (!validation.data) {
      validation.revealAll()
      return
    }
    void run(save, t.savedNotice)
  }

  return (
    <GatewayShell
      active="servers"
      actorUsername={actorUsername}
      title={server.name}
      description={t.serversDescription}
      actions={
        <Button variant="outline" nativeButton={false} render={<a href={gatewayURL('servers')} />}>
          <IconArrowLeft size={16} aria-hidden="true" />
          {t.backToList}
        </Button>
      }
    >
      <Toast message={notice} onDismiss={() => setNotice('')} />
      <div className="space-y-4">
        <Card className="space-y-4 p-4">
          <McpConnectionGuide server={server} inGatewayConsole />
          {savedConnector?.registration_method === 'manual' ? (
            <div className="space-y-1.5 text-sm">
              <p className="font-medium">{t.redirectURL}</p>
              <CopyableValue
                id="redirect-url"
                value={redirectURL(savedConnector.id)}
                copyLabel={t.redirectURL}
              />
              <p className="text-xs leading-5 text-slate-500">
                {t.redirectURLHelp.replace('{name}', savedConnector.name)}
              </p>
            </div>
          ) : null}
        </Card>
        {savedConnector?.status === 'disabled' ? (
          <Alert variant="destructive" className="flex flex-wrap items-center gap-3">
            <span>{t.serviceDisabled.replace('{name}', savedConnector.name)}</span>
            <Button
              type="button"
              variant="outline"
              disabled={busy}
              onClick={() =>
                void run(async () => {
                  await updateConnector(savedConnector.id, { status: 'active' })
                }, t.savedNotice)
              }
            >
              {t.serviceEnable}
            </Button>
          </Alert>
        ) : null}
        {error ? <Alert variant="destructive">{error}</Alert> : null}
        <Card className="w-full admin-form p-4">
          <form
            className="grid items-start gap-4 md:grid-cols-2"
            autoComplete="off"
            onSubmit={submit}
          >
            <h2 className="text-base font-semibold md:col-span-2">{t.settings}</h2>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="name" required>
                {t.name}
              </Label>
              <Input
                id="name"
                value={form.name}
                required
                onChange={(event) => setForm({ ...form, name: event.target.value })}
                {...validation.fieldProps('name')}
              />
              <FieldError form={validation} name="name" />
            </div>
            <RelayFields
              form={form}
              validation={validation}
              onChange={setForm}
              connectors={connectors}
              editing
              t={t}
            />
            {!form.rest && upstream.authentication === 'token_exchange' ? (
              <ToolDiscoveryPanel
                csrfToken={csrfToken}
                gatewayID={gateway.id}
                path={upstream.path}
                rules={form.rules}
                onChange={(rules) => setForm({ ...form, rules })}
                t={t}
              />
            ) : null}
            {upstream.authentication === 'token_exchange' && gateway.gateway_dpop_jwk ? (
              <details className="text-sm md:col-span-2">
                <summary className="cursor-pointer text-slate-600">{t.bypassHeading}</summary>
                <div className="mt-2 space-y-2">
                  <p>{t.bypassHelp}</p>
                  <CopyableValue
                    id="gateway-public-key"
                    value={JSON.stringify(gateway.gateway_dpop_jwk, null, 2)}
                    copyLabel={t.publicKey}
                    multiline
                  />
                </div>
              </details>
            ) : null}
            <div className="md:col-span-2">
              <Button type="submit" disabled={busy || !validation.data}>
                {t.save}
              </Button>
            </div>
          </form>
        </Card>
      </div>
    </GatewayShell>
  )
}
