import { useMemo, useState, type FormEvent } from 'react'
import { parse } from 'yaml'
import {
  createAdminApplication,
  createMcpGateway,
  createMcpResourceServer,
  deleteMcpGateway,
  listMcpGateways,
  tenantURL,
  updateApplicationOidcConfig,
  updateMcpGateway,
  updateMcpResourceServer,
} from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { CopyableValue } from '../../components/CopyableValue'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import { useFormValidation } from '../../lib/form'
import { defineDictionary, useDictionary } from '../../lib/i18n'
import type {
  McpGateway,
  McpGatewayAggregation,
  McpGatewayUpstream,
  McpResourceServer,
} from '../../types'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import {
  emptyForm,
  EvaluatorClientField,
  GatewayUpstreamFields,
  ToolDiscoveryPanel,
  type FormState,
  hostingInput,
  downstreamInput,
  NEW_EVALUATOR,
  parseScopes,
  resourceServerSchema,
  usesDownstream,
} from './AdminMcpResourceServersShared'

const dictionary = defineDictionary(
  {
    title: 'MCP Gateway',
    create: 'Gateway を登録',
    empty: 'Gateway を登録してください。',
    path: '公開パス',
    upstreams: '上流',
    aggregations: '集約',
    addUpstream: '上流を追加',
    addAggregation: '集約を追加',
    connection: '接続先',
    newConnection: '接続先を作成',
    tools: '載せるツール（空欄はすべて）',
    members: '載せる上流',
    deleteConfirm: 'Gateway を削除しますか？',
    remove: '除く',
    config: '設定ファイルの例',
    upstreamURL: '公開 URL',
    edit: '編集',
    restType: '上流の種類',
    restDocument: 'OpenAPI 文書（JSON／YAML）',
    restOperations: '公開する操作',
    restInvalid: 'OpenAPI 文書を確認してください。',
    restDescription: 'ツールの説明',
  },
  {
    title: 'MCP Gateway',
    create: 'Register gateway',
    empty: 'Register a gateway to get started.',
    path: 'Public path',
    upstreams: 'Upstreams',
    aggregations: 'Aggregations',
    addUpstream: 'Add upstream',
    addAggregation: 'Add aggregation',
    connection: 'Connection',
    newConnection: 'Create connection',
    tools: 'Included tools (blank for all)',
    members: 'Included upstreams',
    deleteConfirm: 'Delete this gateway?',
    remove: 'Remove',
    config: 'Example configuration',
    upstreamURL: 'Public URL',
    edit: 'Edit',
    restType: 'Upstream type',
    restDocument: 'OpenAPI document (JSON/YAML)',
    restOperations: 'Operations to publish',
    restInvalid: 'Check the OpenAPI document.',
    restDescription: 'Tool description',
  },
)

const listURL = () => tenantURL('/admin/mcp-gateways')
const detailURL = (id: string) => tenantURL(`/admin/mcp-gateways/${encodeURIComponent(id)}`)

type PageProps = { csrfToken: string; actorUsername?: string }

export function AdminMcpGatewaysPage({
  csrfToken,
  actorUsername,
  gateways,
}: PageProps & { gateways: McpGateway[] }) {
  const t = useDictionary(dictionary)
  const common = useDictionary(adminMcpResourceServersDictionary)
  const [items, setItems] = useState(gateways)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [deleting, setDeleting] = useState<McpGateway | null>(null)
  async function remove() {
    if (!deleting) return
    setBusy(true)
    setError('')
    try {
      await deleteMcpGateway(csrfToken, deleting.id)
      setItems((old) => old.filter((item) => item.id !== deleting.id))
      setDeleting(null)
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : common.deleteFailedError)
    } finally {
      setBusy(false)
    }
  }
  return (
    <AdminShell
      active="mcp-gateways"
      actorUsername={actorUsername}
      title={t.title}
      list={{
        total: items.length,
        displayed: items.length,
        onRefresh: async () => setItems(await listMcpGateways()),
      }}
      actions={
        <Button nativeButton={false} render={<a href={tenantURL('/admin/mcp-gateways/new')} />}>
          {t.create}
        </Button>
      }
    >
      {error && <Alert variant="destructive">{error}</Alert>}
      <Card className="overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead>
            <tr>
              {[common.nameLabel, common.hostingMode, t.upstreams, t.aggregations, ''].map(
                (label) => (
                  <th className="p-3" key={label}>
                    {label}
                  </th>
                ),
              )}
            </tr>
          </thead>
          <tbody>
            {items.map((item) => (
              <tr key={item.id} className="border-t">
                <td className="p-3">
                  <a className="font-semibold underline" href={detailURL(item.id)}>
                    {item.name}
                  </a>
                </td>
                <td className="p-3">
                  {item.hosting === 'managed' ? common.managed : common.selfHosted}
                </td>
                <td className="p-3">{item.upstreams.length}</td>
                <td className="p-3">{item.aggregations.length}</td>
                <td className="p-3">
                  <Button variant="outline" disabled={busy} onClick={() => setDeleting(item)}>
                    {common.delete}
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {!items.length && <p className="p-6 text-sm text-slate-600">{t.empty}</p>}
      </Card>
      {deleting && (
        <Card className="mt-4 space-y-3 p-4">
          <p>
            {t.deleteConfirm} {deleting.name}
          </p>
          <div className="flex gap-2">
            <Button variant="destructive" disabled={busy} onClick={remove}>
              {common.delete}
            </Button>
            <Button variant="outline" onClick={() => setDeleting(null)}>
              {common.cancel}
            </Button>
          </div>
        </Card>
      )}
    </AdminShell>
  )
}

export function AdminMcpGatewayCreatePage({ csrfToken, actorUsername }: PageProps) {
  const t = useDictionary(dictionary)
  const common = useDictionary(adminMcpResourceServersDictionary)
  const [form, setForm] = useState(emptyForm)
  const [client, setClient] = useState<{ id: string; secret: string; application: string }>()
  const [configuredClient, setConfiguredClient] = useState(false)
  const [saved, setSaved] = useState<McpGateway>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function submit(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      let evaluator = client
      if (form.clientId === NEW_EVALUATOR && !evaluator) {
        const result = await createAdminApplication(csrfToken, {
          name: form.name.trim() + ' Gateway',
          type: 'service',
        })
        if (!result.client_id || !result.client_secret) throw new Error(common.saveFailedError)
        evaluator = {
          id: result.client_id,
          secret: result.client_secret,
          application: result.application.id,
        }
        setClient(evaluator)
      }
      if (form.clientId === NEW_EVALUATOR && evaluator && !configuredClient) {
        await updateApplicationOidcConfig(csrfToken, evaluator.application, {
          grant_types: ['client_credentials', 'urn:ietf:params:oauth:grant-type:token-exchange'],
        })
        setConfiguredClient(true)
      }
      setSaved(
        await createMcpGateway(csrfToken, {
          name: form.name.trim(),
          hosting: form.hostingMode,
          client_id: form.clientId === NEW_EVALUATOR ? evaluator?.id : form.clientId,
        }),
      )
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : common.saveFailedError)
    } finally {
      setBusy(false)
    }
  }
  return (
    <AdminShell active="mcp-gateways" actorUsername={actorUsername} title={t.create}>
      {error && <Alert variant="destructive">{error}</Alert>}
      <Card className="grid gap-4 p-6">
        {saved ? (
          <>
            <h2>{saved.name}</h2>
            <CopyableValue
              id="gateway-client-id"
              value={saved.client_id}
              copyLabel={common.resultClientID}
            />
            {saved.hosting === 'self_hosted' && client && (
              <>
                <p>{common.resultSecretHelp}</p>
                <CopyableValue
                  id="gateway-secret"
                  value={client.secret}
                  copyLabel={common.resultSecret}
                />
              </>
            )}
            <Button nativeButton={false} render={<a href={detailURL(saved.id)} />}>
              {t.addUpstream}
            </Button>
          </>
        ) : (
          <form className="grid gap-4" onSubmit={submit}>
            {client && (
              <p role="status">{common.createdClientPending.replace('{clientId}', client.id)}</p>
            )}
            <Label htmlFor="gateway-name">{common.nameLabel}</Label>
            <Input
              id="gateway-name"
              value={form.name}
              required
              onChange={(e) => setForm({ ...form, name: e.target.value })}
            />
            <Label htmlFor="gateway-hosting">{common.hostingMode}</Label>
            <Select
              id="gateway-hosting"
              value={form.hostingMode}
              onValueChange={(value) =>
                setForm({ ...form, hostingMode: value as McpGateway['hosting'] })
              }
              options={[
                { value: 'managed', label: common.managed },
                { value: 'self_hosted', label: common.selfHosted },
              ]}
            />
            <EvaluatorClientField form={form} onChange={setForm} allowCreate t={common} />
            <Button type="submit" disabled={busy || !form.name.trim() || !form.clientId}>
              {common.register}
            </Button>
          </form>
        )}
        <a className="underline text-sm" href={listURL()}>
          {common.backToList}
        </a>
      </Card>
    </AdminShell>
  )
}

function upstreamInput({
  resource: _resource,
  ...upstream
}: McpGateway['upstreams'][number]): McpGatewayUpstream {
  return upstream
}
function aggregationInput({
  resource: _resource,
  ...aggregation
}: McpGateway['aggregations'][number]): McpGatewayAggregation {
  return aggregation
}

export function AdminMcpGatewayDetailPage({
  csrfToken,
  actorUsername,
  gateway: initial,
  resourceServers,
  otherGateways = [],
}: PageProps & {
  gateway: McpGateway
  resourceServers: McpResourceServer[]
  otherGateways?: McpGateway[]
}) {
  const t = useDictionary(dictionary)
  const common = useDictionary(adminMcpResourceServersDictionary)
  const [gateway, setGateway] = useState(initial)
  const [servers, setServers] = useState(resourceServers)
  const [editor, setEditor] = useState<{ kind: 'upstream' | 'aggregation'; path: string }>()
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const issuer = new URL(tenantURL(''), window.location.origin).toString().replace(/\/$/, '')
  const occupied = new Set(
    [gateway, ...otherGateways].flatMap((item) =>
      [...item.upstreams, ...item.aggregations].map((entry) => entry.resource_server_id),
    ),
  )
  async function save(input: Parameters<typeof updateMcpGateway>[2]) {
    setBusy(true)
    setError('')
    try {
      setGateway(await updateMcpGateway(csrfToken, gateway.id, input))
      setEditor(undefined)
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : common.saveFailedError)
    } finally {
      setBusy(false)
    }
  }
  async function connection(
    path: string,
    id: string,
    name: string,
    resource: string,
    scopes: string,
  ) {
    if (id) return id
    const created = await createMcpResourceServer(csrfToken, {
      name,
      resource: gateway.hosting === 'managed' ? `${issuer}/mcp/${path}` : resource,
      scopes: parseScopes(scopes),
    })
    setServers((old) => [...old, created])
    return created.id
  }
  const existingUpstream = gateway.upstreams.find((item) => item.path === editor?.path)
  const existingAggregation = gateway.aggregations.find((item) => item.path === editor?.path)
  const availableServers = servers.filter(
    (server) =>
      !occupied.has(server.id) ||
      server.id === existingUpstream?.resource_server_id ||
      server.id === existingAggregation?.resource_server_id,
  )
  return (
    <AdminShell
      active="mcp-gateways"
      actorUsername={actorUsername}
      title={gateway.name}
      actions={
        <Button variant="outline" nativeButton={false} render={<a href={listURL()} />}>
          {common.backToList}
        </Button>
      }
    >
      <div className="space-y-4">
        {error && <Alert variant="destructive">{error}</Alert>}
        <Card className="space-y-3 p-4">
          <p>{gateway.hosting === 'managed' ? common.managed : common.selfHosted}</p>
          <CopyableValue
            id="gateway-evaluator"
            value={gateway.client_id}
            copyLabel={common.resultClientID}
          />
          {gateway.gateway_dpop_jwk && (
            <>
              <CopyableValue
                id="gateway-public-key"
                value={JSON.stringify(gateway.gateway_dpop_jwk, null, 2)}
                copyLabel={common.publicKey}
                multiline
              />
              <p className="text-sm">{common.exchangeBypassHelp}</p>
            </>
          )}
        </Card>
        <Card className="space-y-4 p-4">
          <div className="flex justify-between">
            <h2 className="font-semibold">{t.upstreams}</h2>
            <Button disabled={busy} onClick={() => setEditor({ kind: 'upstream', path: '' })}>
              {t.addUpstream}
            </Button>
          </div>
          {gateway.upstreams.map((item) => (
            <div className="flex items-center justify-between gap-3 border-t pt-3" key={item.path}>
              <div>
                <a
                  className="font-medium underline"
                  href={tenantURL(`/admin/mcp-resource-servers/${item.resource_server_id}`)}
                >
                  {item.path}
                </a>
                <p className="break-all text-sm">{item.resource}</p>
              </div>
              <div className="flex gap-2">
                <Button
                  variant="outline"
                  onClick={() => setEditor({ kind: 'upstream', path: item.path })}
                >
                  {t.edit}
                </Button>
                <Button
                  variant="outline"
                  disabled={
                    busy ||
                    gateway.aggregations.some((a) =>
                      a.members.some((m) => m.upstream_path === item.path),
                    )
                  }
                  onClick={() =>
                    save({
                      upstreams: gateway.upstreams
                        .filter((u) => u.path !== item.path)
                        .map(upstreamInput),
                    })
                  }
                >
                  {t.remove}
                </Button>
              </div>
            </div>
          ))}
          {editor?.kind === 'upstream' && (
            <UpstreamEditor
              key={editor.path}
              gateway={gateway}
              upstream={existingUpstream}
              servers={availableServers}
              csrfToken={csrfToken}
              connection={connection}
              onCancel={() => setEditor(undefined)}
              onSave={(upstream) =>
                save({
                  upstreams: [
                    ...gateway.upstreams.filter((u) => u.path !== editor.path).map(upstreamInput),
                    upstream,
                  ],
                })
              }
            />
          )}
        </Card>
        {gateway.hosting === 'managed' ? (
          <Card className="space-y-4 p-4">
            <div className="flex justify-between">
              <h2 className="font-semibold">{t.aggregations}</h2>
              <Button
                disabled={!gateway.upstreams.length || busy}
                onClick={() => setEditor({ kind: 'aggregation', path: '' })}
              >
                {t.addAggregation}
              </Button>
            </div>
            {gateway.aggregations.map((item) => (
              <div key={item.path} className="flex justify-between gap-3 border-t pt-3">
                <div>
                  <a
                    className="font-medium underline"
                    href={tenantURL(`/admin/mcp-resource-servers/${item.resource_server_id}`)}
                  >
                    {item.path}
                  </a>
                  <p className="text-sm">{item.resource}</p>
                  <p className="text-sm">
                    {item.members.map((member) => member.upstream_path).join(', ')}
                  </p>
                </div>
                <div className="flex gap-2">
                  <Button
                    variant="outline"
                    onClick={() => setEditor({ kind: 'aggregation', path: item.path })}
                  >
                    {t.edit}
                  </Button>
                  <Button
                    variant="outline"
                    disabled={busy}
                    onClick={() =>
                      save({
                        aggregations: gateway.aggregations
                          .filter((a) => a.path !== item.path)
                          .map(aggregationInput),
                      })
                    }
                  >
                    {t.remove}
                  </Button>
                </div>
              </div>
            ))}
            {editor?.kind === 'aggregation' && (
              <AggregationEditor
                key={editor.path}
                gateway={gateway}
                aggregation={existingAggregation}
                servers={availableServers}
                connection={connection}
                onCancel={() => setEditor(undefined)}
                onSave={(aggregation) =>
                  save({
                    aggregations: [
                      ...gateway.aggregations
                        .filter((a) => a.path !== editor.path)
                        .map(aggregationInput),
                      aggregation,
                    ],
                  })
                }
              />
            )}
          </Card>
        ) : (
          <Card className="space-y-3 p-4">
            <h2 className="font-semibold">{t.config}</h2>
            <CopyableValue
              id="gateway-config"
              multiline
              copyLabel={t.config}
              value={[
                'listen: 127.0.0.1:8080',
                'idmagic:',
                `  realm_url: ${issuer}`,
                `  client_id: ${JSON.stringify(gateway.client_id)}`,
                '  client_secret_file: /etc/idmagic-mcp-gateway/client-secret',
                'upstreams:',
                ...gateway.upstreams.flatMap((u) => [
                  `  - resource: ${JSON.stringify(u.resource)}`,
                  `    upstream: http://127.0.0.1:3000/${u.path}`,
                  ...(u.downstream
                    ? [
                        '    downstream:',
                        `      resource: ${JSON.stringify(u.downstream.resource)}`,
                        `      dpop_key_file: /etc/idmagic-mcp-gateway/${u.path}-dpop.pem`,
                      ]
                    : []),
                  '    rules:',
                  '      tools:',
                  '        read_document:',
                  '          impact: none',
                ]),
              ].join('\n')}
            />
          </Card>
        )}
      </div>
    </AdminShell>
  )
}

type EditorProps = {
  gateway: McpGateway
  servers: McpResourceServer[]
  connection: (
    path: string,
    id: string,
    name: string,
    resource: string,
    scopes: string,
  ) => Promise<string>
  onCancel: () => void
}

function ConnectionFields({
  path,
  setPath,
  id,
  setID,
  servers,
  gateway,
  locked,
  name,
  setName,
  resource,
  setResource,
  scopes,
  setScopes,
}: {
  path: string
  setPath: (value: string) => void
  id: string
  setID: (value: string) => void
  servers: McpResourceServer[]
  gateway: McpGateway
  locked: boolean
  name: string
  setName: (value: string) => void
  resource: string
  setResource: (value: string) => void
  scopes: string
  setScopes: (value: string) => void
}) {
  const t = useDictionary(dictionary)
  const common = useDictionary(adminMcpResourceServersDictionary)
  return (
    <>
      <Label htmlFor="public-path">{t.path}</Label>
      <Input
        id="public-path"
        required
        pattern="[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?"
        value={path}
        disabled={locked}
        onChange={(e) => setPath(e.target.value)}
      />
      <Label htmlFor="resource-selection">{t.connection}</Label>
      <Select
        id="resource-selection"
        value={id}
        onValueChange={setID}
        options={[
          { value: '', label: t.newConnection },
          ...servers.map((server) => ({
            value: server.id,
            label: server.name + ' (' + server.resource + ')',
          })),
        ]}
      />
      {!id && (
        <>
          <Label htmlFor="connection-name">{common.nameLabel}</Label>
          <Input
            id="connection-name"
            required
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          {gateway.hosting === 'self_hosted' && (
            <>
              <Label htmlFor="connection-resource">{common.resourceLabel}</Label>
              <Input
                id="connection-resource"
                required
                type="url"
                value={resource}
                onChange={(e) => setResource(e.target.value)}
              />
            </>
          )}
          <Label htmlFor="connection-scopes">{common.scopesLabel}</Label>
          <Input
            id="connection-scopes"
            value={scopes}
            onChange={(e) => setScopes(e.target.value)}
          />
        </>
      )}
    </>
  )
}

function UpstreamEditor({
  gateway,
  servers,
  upstream,
  csrfToken,
  connection,
  onCancel,
  onSave,
}: EditorProps & {
  upstream?: McpGateway['upstreams'][number]
  csrfToken: string
  onSave: (value: McpGatewayUpstream) => Promise<void>
}) {
  const t = useDictionary(adminMcpResourceServersDictionary)
  const labels = useDictionary(dictionary)
  const [rest, setRest] = useState(upstream?.rest)
  const [path, setPath] = useState(upstream?.path ?? '')
  const [id, setID] = useState(upstream?.resource_server_id ?? '')
  const [form, setForm] = useState<FormState>({
    ...emptyForm,
    scopes:
      servers.find((server) => server.id === upstream?.resource_server_id)?.scopes.join(' ') ?? '',
    hostingMode: gateway.hosting,
    upstreamURL: upstream?.upstream_url ?? '',
    upstreamAuthentication: upstream?.authentication ?? 'token_exchange',
    connectorId: upstream?.connector_id ?? '',
    allowedOrigins: upstream?.allowed_origins?.join(' ') ?? '',
    gatewayRules: upstream?.gateway_rules?.tools ?? {},
    gatewayRulesVersion: upstream?.gateway_rules?.version,
    downstreamResource: upstream?.downstream?.resource ?? '',
    downstreamScopes: upstream?.downstream?.scopes.join(' ') ?? '',
  })
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const schema = useMemo(
    () =>
      resourceServerSchema(
        t,
        gateway.hosting === 'managed',
        form.upstreamAuthentication === 'upstream_oauth',
        usesDownstream(form),
      ),
    [t, gateway.hosting, form],
  )
  const validation = useFormValidation(schema, {
    ...form,
    name: form.name || path,
    resource: form.resource || servers.find((s) => s.id === id)?.resource || '',
    gatewayRules: JSON.stringify(form.gatewayRules),
  })
  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!validation.data) {
      validation.revealAll()
      return
    }
    setError('')
    setBusy(true)
    try {
      const resourceID = await connection(path, id, form.name, form.resource, form.scopes)
      setID(resourceID)
      const server = servers.find((item) => item.id === resourceID)
      if (upstream && server && form.scopes !== server.scopes.join(' ')) {
        await updateMcpResourceServer(csrfToken, resourceID, {
          name: server.name,
          scopes: parseScopes(form.scopes),
        })
      }
      const downstream = downstreamInput(form)
      await onSave({
        path,
        resource_server_id: resourceID,
        ...hostingInput(form),
        ...(rest ? { rest } : {}),
        ...(downstream ? { downstream } : {}),
      })
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t.saveFailedError)
    } finally {
      setBusy(false)
    }
  }
  return (
    <form className="grid gap-3 rounded border p-4" onSubmit={submit}>
      {error && <Alert variant="destructive">{error}</Alert>}
      <ConnectionFields
        path={path}
        setPath={setPath}
        id={id}
        setID={setID}
        servers={servers}
        gateway={gateway}
        locked={!!upstream}
        name={form.name}
        setName={(name) => setForm({ ...form, name })}
        resource={form.resource}
        setResource={(resource) => setForm({ ...form, resource })}
        scopes={form.scopes}
        setScopes={(scopes) => setForm({ ...form, scopes })}
      />
      {gateway.hosting === 'managed' && (
        <>
          <Label htmlFor="upstream-type">{labels.restType}</Label>
          <Select
            id="upstream-type"
            value={rest ? 'rest' : 'mcp'}
            options={[
              { value: 'mcp', label: 'MCP' },
              { value: 'rest', label: 'REST API' },
            ]}
            onValueChange={(value) =>
              setRest(value === 'rest' ? { openapi: '', tools: [] } : undefined)
            }
          />
          {rest && (
            <RestOperationsEditor
              rest={rest}
              form={form}
              onChange={(next, rules) => {
                setRest(next)
                setForm({ ...form, gatewayRules: rules })
              }}
            />
          )}
        </>
      )}
      <GatewayUpstreamFields form={form} validation={validation} onChange={setForm} locked t={t} />
      {upstream &&
        !rest &&
        (gateway.hosting === 'self_hosted' || upstream.authentication === 'token_exchange') && (
          <ToolDiscoveryPanel
            csrfToken={csrfToken}
            gatewayID={gateway.id}
            path={upstream.path}
            form={form}
            onChange={setForm}
            t={t}
          />
        )}
      <div className="flex gap-2">
        <Button
          type="submit"
          disabled={
            busy ||
            !validation.data ||
            (!!rest &&
              (rest.tools.length === 0 ||
                rest.tools.some(
                  (tool) =>
                    !tool.name || !tool.description || !form.gatewayRules[tool.name]?.impact,
                )))
          }
        >
          {t.update}
        </Button>
        <Button type="button" variant="outline" onClick={onCancel}>
          {t.cancel}
        </Button>
      </div>
    </form>
  )
}

type RestConfig = NonNullable<McpGatewayUpstream['rest']>

function openApiOperations(raw: string): RestConfig['tools'] {
  if (!raw.trim()) return []
  const document = parse(raw) as Record<string, unknown>
  if (!document || typeof document.openapi !== 'string' || !/^3\.[01]\./.test(document.openapi)) {
    throw new Error('Invalid OpenAPI version')
  }
  const object = (value: unknown): Record<string, unknown> => {
    if (!value || typeof value !== 'object' || Array.isArray(value)) return {}
    return value as Record<string, unknown>
  }
  const resolve = (value: unknown) => {
    let result = object(value)
    for (let depth = 0; typeof result.$ref === 'string'; depth++) {
      if (depth === 64 || !result.$ref.startsWith('#/')) throw new Error('Invalid reference')
      let target: unknown = document
      for (const segment of result.$ref.slice(2).split('/')) {
        const key = segment.replaceAll('~1', '/').replaceAll('~0', '~')
        const parent = object(target)
        if (!Object.hasOwn(parent, key)) throw new Error('Invalid reference')
        target = parent[key]
      }
      result = object(target)
    }
    return result
  }
  const tools: RestConfig['tools'] = []
  for (const item of Object.values(object(document.paths))) {
    const path = resolve(item)
    for (const method of ['get', 'post', 'put', 'patch', 'delete', 'head', 'options']) {
      const operation = resolve(path[method])
      if (typeof operation.operationId !== 'string' || !operation.operationId) continue
      const description = operation.description ?? operation.summary ?? operation.operationId
      tools.push({
        operation_id: operation.operationId,
        name: operation.operationId,
        description: String(description),
      })
    }
  }
  return tools
}

function RestOperationsEditor({
  rest,
  form,
  onChange,
}: {
  rest: RestConfig
  form: FormState
  onChange: (value: RestConfig, rules: FormState['gatewayRules']) => void
}) {
  const t = useDictionary(dictionary)
  const common = useDictionary(adminMcpResourceServersDictionary)
  let operations: RestConfig['tools'] = []
  let invalid = false
  try {
    operations = openApiOperations(rest.openapi)
  } catch {
    invalid = true
  }
  function changeDocument(openapi: string) {
    const rules = { ...form.gatewayRules }
    for (const tool of rest.tools) delete rules[tool.name]
    onChange({ openapi, tools: [] }, rules)
  }
  function toggle(operation: RestConfig['tools'][number]) {
    const selected = rest.tools.find((tool) => tool.operation_id === operation.operation_id)
    const rules = { ...form.gatewayRules }
    if (selected) {
      delete rules[selected.name]
      onChange({ ...rest, tools: rest.tools.filter((tool) => tool !== selected) }, rules)
    } else {
      rules[operation.name] = { impact: 'irreversible' }
      onChange({ ...rest, tools: [...rest.tools, operation] }, rules)
    }
  }
  function edit(
    selected: RestConfig['tools'][number],
    change: Partial<RestConfig['tools'][number]>,
  ) {
    const next = { ...selected, ...change }
    const rules = { ...form.gatewayRules }
    if (next.name !== selected.name) {
      rules[next.name] = rules[selected.name]
      delete rules[selected.name]
    }
    onChange({ ...rest, tools: rest.tools.map((tool) => (tool === selected ? next : tool)) }, rules)
  }
  return (
    <fieldset className="grid gap-2">
      <Label htmlFor="rest-openapi">{t.restDocument}</Label>
      <Input
        type="file"
        accept=".json,.yaml,.yml"
        onChange={async (event) => {
          const file = event.target.files?.[0]
          if (file) changeDocument(await file.text())
        }}
      />
      <textarea
        id="rest-openapi"
        className="min-h-32 rounded-md border p-2 font-mono text-sm"
        value={rest.openapi}
        onChange={(event) => changeDocument(event.target.value)}
      />
      {invalid && <Alert variant="destructive">{t.restInvalid}</Alert>}
      <legend className="text-sm font-medium">{t.restOperations}</legend>
      {operations.map((operation, index) => {
        const selected = rest.tools.find((tool) => tool.operation_id === operation.operation_id)
        return (
          <div key={operation.operation_id} className="grid gap-2 rounded-md border p-3">
            <label className="flex items-center gap-2">
              <input type="checkbox" checked={!!selected} onChange={() => toggle(operation)} />
              {operation.operation_id}
            </label>
            {selected && (
              <>
                <Label htmlFor={`rest-name-${index}`}>{common.toolName}</Label>
                <Input
                  id={`rest-name-${index}`}
                  value={selected.name}
                  onChange={(event) => edit(selected, { name: event.target.value })}
                />
                <Label htmlFor={`rest-description-${index}`}>{t.restDescription}</Label>
                <Input
                  id={`rest-description-${index}`}
                  value={selected.description}
                  onChange={(event) => edit(selected, { description: event.target.value })}
                />
              </>
            )}
          </div>
        )
      })}
    </fieldset>
  )
}

function AggregationEditor({
  gateway,
  servers,
  aggregation,
  connection,
  onCancel,
  onSave,
}: EditorProps & {
  aggregation?: McpGateway['aggregations'][number]
  onSave: (value: McpGatewayAggregation) => Promise<void>
}) {
  const t = useDictionary(dictionary)
  const common = useDictionary(adminMcpResourceServersDictionary)
  const [path, setPath] = useState(aggregation?.path ?? '')
  const [id, setID] = useState(aggregation?.resource_server_id ?? '')
  const [name, setName] = useState('')
  const [scopes, setScopes] = useState('')
  const [members, setMembers] = useState<Record<string, string>>(
    Object.fromEntries(
      (aggregation?.members ?? []).map((m) => [m.upstream_path, m.tools?.join(' ') ?? '']),
    ),
  )
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function submit(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      const resourceID = await connection(path, id, name, '', scopes)
      setID(resourceID)
      await onSave({
        path,
        resource_server_id: resourceID,
        members: Object.entries(members).map(([upstream_path, tools]) => ({
          upstream_path,
          ...(tools.trim() ? { tools: parseScopes(tools) } : {}),
        })),
      })
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : common.saveFailedError)
    } finally {
      setBusy(false)
    }
  }
  return (
    <form className="grid gap-3 rounded border p-4" onSubmit={submit}>
      {error && <Alert variant="destructive">{error}</Alert>}
      <ConnectionFields
        path={path}
        setPath={setPath}
        id={id}
        setID={setID}
        servers={servers}
        gateway={gateway}
        locked={!!aggregation}
        name={name}
        setName={setName}
        resource=""
        setResource={() => {}}
        scopes={scopes}
        setScopes={setScopes}
      />
      <fieldset className="space-y-3">
        <legend>{t.members}</legend>
        {gateway.upstreams.map((upstream) => (
          <div key={upstream.path} className="space-y-1">
            <label className="flex gap-2">
              <input
                type="checkbox"
                checked={Object.hasOwn(members, upstream.path)}
                onChange={(e) => {
                  const next = { ...members }
                  if (e.target.checked) next[upstream.path] = ''
                  else delete next[upstream.path]
                  setMembers(next)
                }}
              />
              {upstream.path}
            </label>
            {Object.hasOwn(members, upstream.path) && (
              <>
                <Label htmlFor={`tools-${upstream.path}`}>{t.tools}</Label>
                <Input
                  id={`tools-${upstream.path}`}
                  value={members[upstream.path]}
                  onChange={(e) => setMembers({ ...members, [upstream.path]: e.target.value })}
                />
              </>
            )}
          </div>
        ))}
      </fieldset>
      <div className="flex gap-2">
        <Button type="submit" disabled={busy || !Object.keys(members).length}>
          {common.update}
        </Button>
        <Button type="button" variant="outline" onClick={onCancel}>
          {common.cancel}
        </Button>
      </div>
    </form>
  )
}
