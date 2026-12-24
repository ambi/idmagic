import { type FormEvent, useMemo, useState } from 'react'
import { AuthenticationAPIError, createMcpResourceServer } from '../../api'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import {
  formSchema,
  requiredList,
  requiredText,
  requiredUrl,
  rule,
  useFormValidation,
  when,
} from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import { LENGTH } from '../../lib/lengthLimits'
import { parseScopes } from '../../lib/mcpAccess'
import type { McpGateway, McpGatewayUpstream, McpResourceServer } from '../../types'
import { gatewayConsoleDictionary } from './gatewayConsole.i18n'
import { publicPath } from './relayForm'
import { ToolDiscoveryPanel } from './ToolDiscoveryPanel'

// SelfHostedUpstreamEditor は、自分で運用するゲートウェイが守る MCP サーバーの入力である。登録済みの MCP サーバーを
// 選ぶか、同じ保存で登録する (REQ-OAUTH2-127、REQ-OAUTH2-117)。
export function SelfHostedUpstreamEditor({
  csrfToken,
  gateway,
  upstream,
  servers,
  onServerCreated,
  onCancel,
  onSave,
}: {
  csrfToken: string
  gateway: McpGateway
  // upstream がなければ追加を表す。
  upstream?: McpGateway['upstreams'][number]
  servers: McpResourceServer[]
  onServerCreated: (server: McpResourceServer) => void
  onCancel: () => void
  onSave: (value: McpGatewayUpstream) => Promise<void>
}) {
  const t = useDictionary(gatewayConsoleDictionary)
  const [serverID, setServerID] = useState(upstream?.resource_server_id ?? '')
  const [form, setForm] = useState({
    path: upstream?.path ?? '',
    name: '',
    resource: '',
    downstreamResource: upstream?.downstream?.resource ?? '',
    downstreamScopes: upstream?.downstream?.scopes.join(' ') ?? '',
  })
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const creates = serverID === ''
  const exchanges = form.downstreamResource.trim() !== '' || form.downstreamScopes.trim() !== ''
  const schema = useMemo(
    () =>
      formSchema({
        path: publicPath(t),
        name: when(creates, requiredText(LENGTH.displayName)),
        resource: when(creates, requiredUrl({ noFragment: true })),
        downstreamResource: when(exchanges, requiredUrl({ https: true, noFragment: true })),
        downstreamScopes: when(
          exchanges,
          rule(requiredList(parseScopes), (scopes) =>
            scopes.some((scope) => scope === 'offline_access' || scope.startsWith('account:'))
              ? { kind: 'message', text: t.downstreamScopesReserved }
              : undefined,
          ),
        ),
      }),
    [t, creates, exchanges],
  )
  const validation = useFormValidation(schema, form)

  async function submit(event: FormEvent) {
    event.preventDefault()
    const data = validation.data
    if (!data) {
      validation.revealAll()
      return
    }
    setBusy(true)
    setError('')
    try {
      let id = serverID
      if (!id) {
        const created = await createMcpResourceServer(csrfToken, {
          name: data.name ?? '',
          resource: data.resource,
          scopes: [],
        })
        id = created.id
        onServerCreated(created)
        // ゲートウェイの保存をやり直すときに、MCP サーバーを登録し直さない。
        setServerID(id)
      }
      await onSave({
        path: data.path,
        resource_server_id: id,
        ...(data.downstreamResource && data.downstreamScopes
          ? { downstream: { resource: data.downstreamResource, scopes: data.downstreamScopes } }
          : {}),
      })
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.saveFailed)
      setBusy(false)
    }
  }

  const field = (name: keyof typeof form, id: string, label: string, required = true) => (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={id} required={required}>
        {label}
      </Label>
      <Input
        id={id}
        value={form[name]}
        required={required}
        disabled={name === 'path' && !!upstream}
        onChange={(event) => setForm({ ...form, [name]: event.target.value })}
        {...validation.fieldProps(name)}
      />
      <FieldError form={validation} name={name} />
    </div>
  )

  return (
    <form className="grid items-start gap-4 rounded-md border p-4 md:grid-cols-2" onSubmit={submit}>
      {error ? (
        <Alert variant="destructive" className="md:col-span-2">
          {error}
        </Alert>
      ) : null}
      {field('path', 'public-path', t.protectedPath)}
      <div className="flex flex-col gap-1.5">
        <Label htmlFor="resource-selection">{t.server}</Label>
        <Select
          id="resource-selection"
          value={serverID}
          onValueChange={setServerID}
          options={[
            { value: '', label: t.newServer },
            ...servers.map((server) => ({
              value: server.id,
              label: `${server.name} (${server.resource})`,
            })),
          ]}
        />
      </div>
      {creates ? (
        <>
          {field('name', 'connection-name', t.name)}
          <div>
            {field('resource', 'connection-resource', t.gatewayPublicURL)}
            <p className="mt-1.5 text-xs leading-5 text-slate-500">{t.gatewayPublicURLHelp}</p>
          </div>
        </>
      ) : null}
      <details className="text-sm md:col-span-2" open={!!upstream?.downstream}>
        <summary className="cursor-pointer text-slate-600">{t.downstreamAdvanced}</summary>
        <div className="mt-2 flex flex-col gap-3">
          <p className="text-xs leading-5 text-slate-500">{t.downstreamHelp}</p>
          {field('downstreamResource', 'downstream-resource', t.downstreamResource, false)}
          {field('downstreamScopes', 'downstream-scopes', t.downstreamScopes, false)}
          <p className="text-xs leading-5 text-slate-500">{t.downstreamScopesHelp}</p>
        </div>
      </details>
      {upstream ? (
        <ToolDiscoveryPanel
          csrfToken={csrfToken}
          gatewayID={gateway.id}
          path={upstream.path}
          t={t}
        />
      ) : null}
      <div className="flex gap-2.5 md:col-span-2">
        <Button type="submit" disabled={busy || !validation.data}>
          {t.save}
        </Button>
        <Button type="button" variant="outline" onClick={onCancel}>
          {t.cancel}
        </Button>
      </div>
    </form>
  )
}
