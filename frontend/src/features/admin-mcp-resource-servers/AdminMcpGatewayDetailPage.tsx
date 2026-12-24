import { IconArrowLeft, IconPlus } from '@tabler/icons-react'
import { type ReactNode, useState } from 'react'
import {
  AuthenticationAPIError,
  createMcpResourceServer,
  type McpGatewayInput,
  updateMcpGateway,
} from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { ConfirmActionDialog } from '../../components/ConfirmActionDialog'
import { CopyableValue } from '../../components/CopyableValue'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Toast } from '../../components/ui/toast'
import { useDictionary } from '../../lib/i18n'
import type {
  McpGateway,
  McpGatewayAggregation,
  McpGatewayUpstream,
  McpResourceServer,
} from '../../types'
import { adminMcpGatewaysDictionary } from './AdminMcpGatewayPages.i18n'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import { detailURL, gatewayListURL, issuerURL } from './AdminMcpResourceServersShared'
import { AggregationEditor, UpstreamEditor } from './McpGatewayConnectionEditors'
import { type FormState, parseScopes } from './mcpResourceServerForm'

type Entry = { kind: 'upstream' | 'aggregation'; path: string }

// 応答だけが持つ resource を除き、保存の入力へ戻す。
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
}: {
  csrfToken: string
  actorUsername?: string
  gateway: McpGateway
  resourceServers: McpResourceServer[]
  otherGateways?: McpGateway[]
}) {
  const t = useDictionary(adminMcpGatewaysDictionary)
  const labels = useDictionary(adminMcpResourceServersDictionary)
  const [gateway, setGateway] = useState(initial)
  const [servers, setServers] = useState(resourceServers)
  // path が空の editor は新しい項目の追加を表す。
  const [editor, setEditor] = useState<Entry>()
  const [removing, setRemoving] = useState<Entry>()
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [busy, setBusy] = useState(false)

  const editedUpstream = gateway.upstreams.find((item) => item.path === editor?.path)
  const editedAggregation = gateway.aggregations.find((item) => item.path === editor?.path)
  const occupied = new Set(
    [gateway, ...otherGateways].flatMap((item) =>
      [...item.upstreams, ...item.aggregations].map((entry) => entry.resource_server_id),
    ),
  )
  const editedServer = (editedUpstream ?? editedAggregation)?.resource_server_id
  const availableServers = servers.filter(
    (server) => !occupied.has(server.id) || server.id === editedServer,
  )

  async function save(input: McpGatewayInput) {
    setBusy(true)
    setError('')
    try {
      setGateway(await updateMcpGateway(csrfToken, gateway.id, input))
      setNotice(t.updatedNotice.replace('{name}', gateway.name))
      setEditor(undefined)
      setRemoving(undefined)
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : labels.saveFailedError)
    } finally {
      setBusy(false)
    }
  }

  async function createConnection(form: FormState) {
    const created = await createMcpResourceServer(csrfToken, {
      name: form.name.trim(),
      resource:
        gateway.hosting === 'managed' ? `${issuerURL()}/mcp/${form.path}` : form.resource.trim(),
      scopes: parseScopes(form.scopes),
    })
    setServers((previous) => [...previous, created])
    return created.id
  }

  function open(entry: Entry) {
    setError('')
    setEditor(entry)
  }
  function askRemoval(entry: Entry) {
    setError('')
    setRemoving(entry)
  }

  return (
    <AdminShell
      active="mcp-gateways"
      actorUsername={actorUsername}
      title={gateway.name}
      description={t.description}
      actions={
        <Button variant="outline" nativeButton={false} render={<a href={gatewayListURL()} />}>
          <IconArrowLeft size={16} aria-hidden="true" />
          {labels.backToList}
        </Button>
      }
    >
      {error && !removing ? <Alert variant="destructive">{error}</Alert> : null}
      <Toast message={notice} onDismiss={() => setNotice('')} />
      <div className="space-y-4">
        <Card className="space-y-3 p-4">
          <p className="text-sm">
            {gateway.hosting === 'managed' ? labels.managed : labels.selfHosted}
          </p>
          <CopyableValue
            id="gateway-client-id"
            value={gateway.client_id}
            copyLabel={labels.resultClientID}
          />
          {gateway.gateway_dpop_jwk ? (
            <>
              <CopyableValue
                id="gateway-public-key"
                value={JSON.stringify(gateway.gateway_dpop_jwk, null, 2)}
                copyLabel={labels.publicKey}
                multiline
              />
              <p className="text-sm">{labels.exchangeBypassHelp}</p>
            </>
          ) : null}
        </Card>
        <EntryCard
          heading={t.upstreams}
          empty={t.upstreamsEmpty}
          addLabel={t.addUpstream}
          addDisabled={busy}
          onAdd={() => open({ kind: 'upstream', path: '' })}
          entries={gateway.upstreams.map((item) => ({
            ...item,
            removable: !gateway.aggregations.some((aggregation) =>
              aggregation.members.some((member) => member.upstream_path === item.path),
            ),
          }))}
          busy={busy}
          onEdit={(path) => open({ kind: 'upstream', path })}
          onRemove={(path) => askRemoval({ kind: 'upstream', path })}
        >
          {editor?.kind === 'upstream' ? (
            <UpstreamEditor
              key={editor.path}
              gateway={gateway}
              upstream={editedUpstream}
              servers={availableServers}
              csrfToken={csrfToken}
              createConnection={createConnection}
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
          ) : null}
        </EntryCard>
        {gateway.hosting === 'managed' ? (
          <EntryCard
            heading={t.aggregations}
            help={t.aggregationsHelp}
            empty={t.aggregationsEmpty}
            addLabel={t.addAggregation}
            addDisabled={busy || gateway.upstreams.length === 0}
            onAdd={() => open({ kind: 'aggregation', path: '' })}
            entries={gateway.aggregations.map((item) => ({
              ...item,
              detail: item.members.map((member) => member.upstream_path).join(', '),
              removable: true,
            }))}
            busy={busy}
            onEdit={(path) => open({ kind: 'aggregation', path })}
            onRemove={(path) => askRemoval({ kind: 'aggregation', path })}
          >
            {editor?.kind === 'aggregation' ? (
              <AggregationEditor
                key={editor.path}
                gateway={gateway}
                aggregation={editedAggregation}
                servers={availableServers}
                createConnection={createConnection}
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
            ) : null}
          </EntryCard>
        ) : (
          <Card className="space-y-3 p-4">
            <h2 className="text-base font-semibold">{t.config}</h2>
            <CopyableValue
              id="gateway-config"
              multiline
              copyLabel={t.config}
              value={exampleConfiguration(gateway)}
            />
          </Card>
        )}
      </div>
      {removing ? (
        <ConfirmActionDialog
          title={removing.kind === 'upstream' ? t.removeUpstreamTitle : t.removeAggregationTitle}
          target={removing.path}
          description={t.removeDescription}
          confirmLabel={t.remove}
          busy={busy}
          error={error}
          onClose={() => setRemoving(undefined)}
          onConfirm={() =>
            void save(
              removing.kind === 'upstream'
                ? {
                    upstreams: gateway.upstreams
                      .filter((item) => item.path !== removing.path)
                      .map(upstreamInput),
                  }
                : {
                    aggregations: gateway.aggregations
                      .filter((item) => item.path !== removing.path)
                      .map(aggregationInput),
                  },
            )
          }
        />
      ) : null}
    </AdminShell>
  )
}

// EntryCard は上流と集約の一覧で、同じ並びと操作を示す。編集のフォームは一覧の下に置く。
function EntryCard({
  heading,
  help,
  empty,
  addLabel,
  addDisabled,
  onAdd,
  entries,
  busy,
  onEdit,
  onRemove,
  children,
}: {
  heading: string
  help?: string
  empty: string
  addLabel: string
  addDisabled: boolean
  onAdd: () => void
  entries: {
    path: string
    resource: string
    resource_server_id: string
    detail?: string
    removable: boolean
  }[]
  busy: boolean
  onEdit: (path: string) => void
  onRemove: (path: string) => void
  children: ReactNode
}) {
  const t = useDictionary(adminMcpGatewaysDictionary)
  return (
    <Card className="space-y-4 p-4">
      <div className="flex items-center justify-between gap-3">
        <h2 className="text-base font-semibold">{heading}</h2>
        <Button type="button" disabled={addDisabled} onClick={onAdd}>
          <IconPlus size={17} aria-hidden="true" />
          {addLabel}
        </Button>
      </div>
      {help ? <p className="text-sm text-slate-500">{help}</p> : null}
      {entries.length === 0 ? <p className="text-sm text-slate-500">{empty}</p> : null}
      {entries.map((item) => (
        <div
          key={item.path}
          className="flex items-center justify-between gap-3 border-t border-slate-100 pt-3"
        >
          <div className="min-w-0">
            <a className="font-semibold underline" href={detailURL(item.resource_server_id)}>
              {item.path}
            </a>
            <p className="break-all font-mono text-xs text-slate-500">{item.resource}</p>
            {item.detail ? <p className="text-sm">{item.detail}</p> : null}
          </div>
          <div className="flex gap-2">
            <Button
              type="button"
              variant="outline"
              disabled={busy}
              onClick={() => onEdit(item.path)}
            >
              {t.edit}
            </Button>
            <Button
              type="button"
              variant="outline"
              disabled={busy || !item.removable}
              onClick={() => onRemove(item.path)}
            >
              {t.remove}
            </Button>
          </div>
        </div>
      ))}
      {children}
    </Card>
  )
}

function exampleConfiguration(gateway: McpGateway): string {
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
      ...(upstream.downstream
        ? [
            '    downstream:',
            `      resource: ${JSON.stringify(upstream.downstream.resource)}`,
            `      dpop_key_file: /etc/idmagic-mcp-gateway/${upstream.path}-dpop.pem`,
          ]
        : []),
      '    rules:',
      '      tools:',
      '        read_document:',
      '          impact: none',
    ]),
  ].join('\n')
}
