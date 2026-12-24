import { type FormEvent, useMemo, useState } from 'react'
import { AuthenticationAPIError, updateMcpResourceServer } from '../../api'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import { useFormValidation } from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import type {
  McpGateway,
  McpGatewayAggregation,
  McpGatewayUpstream,
  McpResourceServer,
} from '../../types'
import { adminMcpGatewaysDictionary } from './AdminMcpGatewayPages.i18n'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import {
  AllowedOriginsField,
  DownstreamFields,
  RelayedUpstreamFields,
} from './GatewayUpstreamFields'
import {
  emptyForm,
  type FormFields,
  type FormState,
  formValues,
  parseScopes,
  relayedUpstreamInput,
  type ResourceServerValidation,
  resourceServerSchema,
  usesDownstream,
} from './mcpResourceServerForm'
import { ToolDiscoveryPanel } from './ToolDiscoveryPanel'

type EditorProps = {
  gateway: McpGateway
  servers: McpResourceServer[]
  // createConnection は接続先を作り、その ID を返す。
  createConnection: (form: FormState) => Promise<string>
  onCancel: () => void
}

// useConnectionForm は、接続先を選ぶか作る欄と、その検証を上流と集約の編集で共有する。
function useConnectionForm(
  initial: FormState,
  selected: string,
  servers: McpResourceServer[],
  fields: (form: FormState) => FormFields,
) {
  const t = useDictionary(adminMcpResourceServersDictionary)
  const [form, setForm] = useState(initial)
  const [id, setID] = useState(selected)
  const enabled = fields(form)
  const key = JSON.stringify({ ...enabled, resource: !id && enabled.resource })
  const schema = useMemo(
    () => resourceServerSchema(t, JSON.parse(key) as FormFields, form.scopes),
    [t, key, form.scopes],
  )
  // 既存の接続先を選んだときは、その名前を使い、入力を求めない。
  const existing = servers.find((server) => server.id === id)
  const validation = useFormValidation(schema, {
    ...formValues(form),
    name: existing?.name ?? form.name,
  })
  return { t, form, setForm, id, setID, validation }
}

function ConnectionFields({
  gateway,
  servers,
  locked,
  form,
  setForm,
  id,
  setID,
  validation,
}: {
  gateway: McpGateway
  servers: McpResourceServer[]
  locked: boolean
  form: FormState
  setForm: (form: FormState) => void
  id: string
  setID: (id: string) => void
  validation: ResourceServerValidation
}) {
  const t = useDictionary(adminMcpGatewaysDictionary)
  const labels = useDictionary(adminMcpResourceServersDictionary)
  return (
    <>
      <div className="flex flex-col gap-1.5">
        <Label htmlFor="public-path" required>
          {labels.publicPath}
        </Label>
        <Input
          id="public-path"
          required
          value={form.path}
          disabled={locked}
          onChange={(event) => setForm({ ...form, path: event.target.value })}
          {...validation.fieldProps('path')}
        />
        <FieldError form={validation} name="path" />
      </div>
      <div className="flex flex-col gap-1.5">
        <Label htmlFor="resource-selection">{t.connection}</Label>
        <Select
          id="resource-selection"
          value={id}
          onValueChange={setID}
          options={[
            { value: '', label: t.newConnection },
            ...servers.map((server) => ({
              value: server.id,
              label: `${server.name} (${server.resource})`,
            })),
          ]}
        />
      </div>
      {id ? null : (
        <>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="connection-name" required>
              {labels.nameLabel}
            </Label>
            <Input
              id="connection-name"
              required
              value={form.name}
              onChange={(event) => setForm({ ...form, name: event.target.value })}
              {...validation.fieldProps('name')}
            />
            <FieldError form={validation} name="name" />
          </div>
          {gateway.hosting === 'self_hosted' ? (
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="connection-resource" required>
                {labels.resourceLabel}
              </Label>
              <Input
                id="connection-resource"
                required
                type="url"
                value={form.resource}
                onChange={(event) => setForm({ ...form, resource: event.target.value })}
                {...validation.fieldProps('resource')}
              />
              <FieldError form={validation} name="resource" />
              <p className="text-xs leading-5 text-slate-500">{labels.selfHostedResourceHelp}</p>
            </div>
          ) : null}
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="connection-scopes">{labels.scopesLabel}</Label>
            <Input
              id="connection-scopes"
              value={form.scopes}
              onChange={(event) => setForm({ ...form, scopes: event.target.value })}
              {...validation.fieldProps('scopes')}
            />
            <FieldError form={validation} name="scopes" />
          </div>
        </>
      )}
    </>
  )
}

function EditorActions({ disabled, onCancel }: { disabled: boolean; onCancel: () => void }) {
  const t = useDictionary(adminMcpResourceServersDictionary)
  return (
    <div className="flex gap-2.5 md:col-span-2">
      <Button type="submit" disabled={disabled}>
        {t.update}
      </Button>
      <Button type="button" variant="outline" onClick={onCancel}>
        {t.cancel}
      </Button>
    </div>
  )
}

const formClass = 'grid items-start gap-4 rounded-md border p-4 md:grid-cols-2'

export function UpstreamEditor({
  gateway,
  servers,
  upstream,
  csrfToken,
  createConnection,
  onCancel,
  onSave,
}: EditorProps & {
  upstream?: McpGateway['upstreams'][number]
  csrfToken: string
  onSave: (value: McpGatewayUpstream) => Promise<void>
}) {
  const managed = gateway.hosting === 'managed'
  const current = servers.find((server) => server.id === upstream?.resource_server_id)
  const { t, form, setForm, id, setID, validation } = useConnectionForm(
    {
      ...emptyForm,
      path: upstream?.path ?? '',
      scopes: current?.scopes.join(' ') ?? '',
      upstreamURL: upstream?.upstream_url ?? '',
      upstreamAuthentication: upstream?.authentication ?? 'token_exchange',
      connectorId: upstream?.connector_id ?? '',
      allowedOrigins: upstream?.allowed_origins?.join(' ') ?? '',
      rest: upstream?.rest,
      gatewayRules: upstream?.gateway_rules?.tools ?? {},
      gatewayRulesVersion: upstream?.gateway_rules?.version,
      downstreamResource: upstream?.downstream?.resource ?? '',
      downstreamScopes: upstream?.downstream?.scopes.join(' ') ?? '',
    },
    upstream?.resource_server_id ?? '',
    servers,
    (next) => ({
      path: true,
      resource: !managed,
      upstream: managed,
      connector: managed && next.upstreamAuthentication === 'upstream_oauth',
      rest: managed && !!next.rest,
      downstream: !managed && usesDownstream(next),
    }),
  )
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!validation.data) {
      validation.revealAll()
      return
    }
    setError('')
    setBusy(true)
    try {
      const resourceID = id || (await createConnection(form))
      setID(resourceID)
      // 取得の候補から加えたスコープは、接続先の登録へ保存する (REQ-OAUTH2-095)。
      if (current && current.id === resourceID && form.scopes !== current.scopes.join(' ')) {
        await updateMcpResourceServer(csrfToken, resourceID, {
          name: current.name,
          scopes: parseScopes(form.scopes),
        })
      }
      await onSave({
        path: form.path,
        resource_server_id: resourceID,
        ...(managed ? relayedUpstreamInput(form) : {}),
        ...(!managed && usesDownstream(form)
          ? {
              downstream: {
                resource: form.downstreamResource.trim(),
                scopes: parseScopes(form.downstreamScopes),
              },
            }
          : {}),
      })
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.saveFailedError)
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className={formClass} onSubmit={submit}>
      {error ? (
        <Alert variant="destructive" className="md:col-span-2">
          {error}
        </Alert>
      ) : null}
      <ConnectionFields
        gateway={gateway}
        servers={servers}
        locked={!!upstream}
        form={form}
        setForm={setForm}
        id={id}
        setID={setID}
        validation={validation}
      />
      {managed ? (
        <>
          <RelayedUpstreamFields
            form={form}
            validation={validation}
            onChange={setForm}
            exchangeHelp={t.exchangeHelp}
            t={t}
          />
          <AllowedOriginsField form={form} onChange={setForm} t={t} />
        </>
      ) : (
        <DownstreamFields form={form} validation={validation} onChange={setForm} t={t} />
      )}
      {upstream && !form.rest && (!managed || upstream.authentication === 'token_exchange') ? (
        <ToolDiscoveryPanel
          csrfToken={csrfToken}
          gatewayID={gateway.id}
          path={upstream.path}
          managed={managed}
          form={form}
          onChange={setForm}
          t={t}
        />
      ) : null}
      <EditorActions disabled={busy || !validation.data} onCancel={onCancel} />
    </form>
  )
}

export function AggregationEditor({
  gateway,
  servers,
  aggregation,
  createConnection,
  onCancel,
  onSave,
}: EditorProps & {
  aggregation?: McpGateway['aggregations'][number]
  onSave: (value: McpGatewayAggregation) => Promise<void>
}) {
  const labels = useDictionary(adminMcpGatewaysDictionary)
  const { t, form, setForm, id, setID, validation } = useConnectionForm(
    { ...emptyForm, path: aggregation?.path ?? '' },
    aggregation?.resource_server_id ?? '',
    servers,
    () => ({ path: true }),
  )
  const [members, setMembers] = useState<Record<string, string>>(
    Object.fromEntries(
      (aggregation?.members ?? []).map((m) => [m.upstream_path, m.tools?.join(' ') ?? '']),
    ),
  )
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!validation.data) {
      validation.revealAll()
      return
    }
    setBusy(true)
    setError('')
    try {
      const resourceID = id || (await createConnection(form))
      setID(resourceID)
      await onSave({
        path: form.path,
        resource_server_id: resourceID,
        members: Object.entries(members).map(([upstream_path, tools]) => ({
          upstream_path,
          ...(tools.trim() ? { tools: parseScopes(tools) } : {}),
        })),
      })
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.saveFailedError)
    } finally {
      setBusy(false)
    }
  }

  function toggle(path: string, checked: boolean) {
    const next = { ...members }
    if (checked) next[path] = ''
    else delete next[path]
    setMembers(next)
  }

  return (
    <form className={formClass} onSubmit={submit}>
      {error ? (
        <Alert variant="destructive" className="md:col-span-2">
          {error}
        </Alert>
      ) : null}
      <ConnectionFields
        gateway={gateway}
        servers={servers}
        locked={!!aggregation}
        form={form}
        setForm={setForm}
        id={id}
        setID={setID}
        validation={validation}
      />
      <fieldset className="space-y-3 md:col-span-2">
        <legend className="text-sm font-medium">{labels.members}</legend>
        {gateway.upstreams.map((upstream) => (
          <div key={upstream.path} className="space-y-1.5">
            <label className="flex gap-2 text-sm">
              <input
                type="checkbox"
                checked={Object.hasOwn(members, upstream.path)}
                onChange={(event) => toggle(upstream.path, event.target.checked)}
              />
              {upstream.path}
            </label>
            {Object.hasOwn(members, upstream.path) ? (
              <>
                <Label htmlFor={`tools-${upstream.path}`}>{labels.tools}</Label>
                <Input
                  id={`tools-${upstream.path}`}
                  value={members[upstream.path]}
                  onChange={(event) =>
                    setMembers({ ...members, [upstream.path]: event.target.value })
                  }
                />
              </>
            ) : null}
          </div>
        ))}
      </fieldset>
      <EditorActions
        disabled={busy || !validation.data || !Object.keys(members).length}
        onCancel={onCancel}
      />
    </form>
  )
}
