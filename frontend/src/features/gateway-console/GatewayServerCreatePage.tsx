import { type FormEvent, useMemo, useState } from 'react'
import { AuthenticationAPIError, createMcpResourceServer } from '../../api'
import { FieldError } from '../../components/FieldError'
import { GatewayShell } from '../../components/GatewayShell'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { useFormValidation } from '../../lib/form'
import { gatewayURL, issuerURL } from '../../lib/gatewayNav'
import { useDictionary } from '../../lib/i18n'
import { parseScopes } from '../../lib/mcpAccess'
import type { UpstreamOAuthConnector } from '../../types'
import { gatewayConsoleDictionary } from './gatewayConsole.i18n'
import { serverErrorMessage } from './gatewayServers'
import { RelayFields } from './RelayFields'
import {
  connectorInput,
  discoveredConnectorInput,
  emptyRelayForm,
  relaySchema,
  relayValues,
  upstreamInput,
} from './relayForm'
import { useUpstreamDiscovery } from './useUpstreamDiscovery'

// GatewayServerCreatePage は、中継する MCP サーバーを一度の保存で登録する。接続先、上流、外部サービスは
// サーバーがまとめて保存し、失敗したときは何も残さない (REQ-OAUTH2-140)。
export function GatewayServerCreatePage({
  csrfToken,
  actorUsername,
  connectors,
}: {
  csrfToken: string
  actorUsername?: string
  connectors: UpstreamOAuthConnector[]
}) {
  const t = useDictionary(gatewayConsoleDictionary)
  const [form, setForm] = useState(emptyRelayForm)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const schema = useMemo(() => relaySchema(t, form, false), [t, form])
  const validation = useFormValidation(schema, relayValues(form))
  const discovery = useUpstreamDiscovery(csrfToken, setForm)
  const checking = discovery.state?.status === 'checking'

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!validation.data) {
      validation.revealAll()
      return
    }
    setBusy(true)
    setError('')
    try {
      const connector = connectorInput(form, connectors)
      const discovered = discoveredConnectorInput(form)
      const server = await createMcpResourceServer(csrfToken, {
        name: form.name.trim(),
        scopes: parseScopes(form.serverScopes),
        relay: {
          ...upstreamInput(form),
          ...(connector ? { connector } : {}),
          ...(discovered ? { discovered_connector: discovered } : {}),
        },
      })
      window.location.assign(gatewayURL('servers', server.id))
    } catch (cause) {
      setError(serverErrorMessage(cause, t, t.saveFailed))
      setBusy(false)
      const code = cause instanceof AuthenticationAPIError ? cause.code : ''
      if (code === 'authorization_server_changed') discovery.check(form.upstreamURL.trim(), true)
      // 自動の登録を拒まれたら、検出した値を残し、資格情報の入力へ切り替える。
      if (code === 'client_registration_failed') {
        setForm((current) =>
          current.discovered
            ? { ...current, discovered: { ...current.discovered, registration_method: 'manual' } }
            : current,
        )
      }
    }
  }

  return (
    <GatewayShell
      active="servers"
      actorUsername={actorUsername}
      title={t.addServer}
      description={t.addServerDescription}
    >
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <Card className="w-full admin-form p-4">
        <form
          className="grid items-start gap-4 md:grid-cols-2"
          autoComplete="off"
          onSubmit={submit}
        >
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
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="public-path" required>
              {t.publicPath}
            </Label>
            <Input
              id="public-path"
              value={form.path}
              placeholder="wiki"
              required
              onChange={(event) => setForm({ ...form, path: event.target.value })}
              {...validation.fieldProps('path')}
            />
            <FieldError form={validation} name="path" />
            <p className="break-all text-xs leading-5 text-slate-500">
              {t.publicPathHelp} {`${issuerURL()}/mcp/${form.path}`}
            </p>
          </div>
          <RelayFields
            form={form}
            validation={validation}
            onChange={setForm}
            connectors={connectors}
            editing={false}
            discovery={discovery}
            t={t}
          />
          <div className="flex gap-2.5 md:col-span-2">
            <Button type="submit" disabled={busy || checking || !validation.data}>
              {t.add}
            </Button>
            <Button
              variant="outline"
              nativeButton={false}
              render={<a href={gatewayURL('servers')} />}
            >
              {t.cancel}
            </Button>
          </div>
        </form>
      </Card>
    </GatewayShell>
  )
}
