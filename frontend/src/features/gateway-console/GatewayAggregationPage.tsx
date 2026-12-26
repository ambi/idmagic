import { IconArrowLeft } from '@tabler/icons-react'
import { type FormEvent, useMemo, useState } from 'react'
import {
  createMcpResourceServer,
  deleteMcpResourceServer,
  updateMcpGateway,
  updateMcpResourceServer,
} from '../../api'
import { FieldError } from '../../components/FieldError'
import { GatewayShell } from '../../components/GatewayShell'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { formSchema, requiredText, useFormValidation } from '../../lib/form'
import { gatewayURL, issuerURL } from '../../lib/gatewayNav'
import { useDictionary } from '../../lib/i18n'
import { LENGTH } from '../../lib/lengthLimits'
import { parseScopes } from '../../lib/mcpAccess'
import type { McpGateway, McpGatewayAggregation, McpResourceServer } from '../../types'
import { McpConnectionGuide } from '../admin-mcp-resource-servers/McpConnectionGuide'
import { gatewayConsoleDictionary } from './gatewayConsole.i18n'
import {
  aggregationsInput,
  managedGateways,
  relayedServers,
  serverErrorMessage,
} from './gatewayServers'
import { publicPath } from './relayForm'

type Members = { gatewayID?: string; tools: Record<string, string> }

// GatewayAggregationPage は集約の追加と編集で共有する画面である (REQ-OAUTH2-129)。saved がなければ追加を表す。
export function GatewayAggregationPage({
  csrfToken,
  actorUsername,
  gateways,
  servers,
  saved,
}: {
  csrfToken: string
  actorUsername?: string
  gateways: McpGateway[]
  servers: McpResourceServer[]
  // saved は編集する集約と、Gateway の情報を加えた接続先である。
  saved?: { server: McpResourceServer; gateway: McpGateway; aggregation: McpGatewayAggregation }
}) {
  const t = useDictionary(gatewayConsoleDictionary)
  const [name, setName] = useState(saved?.server.name ?? '')
  const [path, setPath] = useState(saved?.aggregation.path ?? '')
  const [members, setMembers] = useState<Members>({
    gatewayID: saved?.gateway.id,
    tools: Object.fromEntries(
      (saved?.aggregation.members ?? []).map((item) => [
        item.upstream_path,
        item.tools?.join(' ') ?? '',
      ]),
    ),
  })
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const schema = useMemo(
    () => formSchema({ name: requiredText(LENGTH.displayName), path: publicPath(t) }),
    [t],
  )
  const validation = useFormValidation(schema, { name, path })
  const candidates = relayedServers(gateways, servers)
  const chosen = Object.keys(members.tools)
  // 一つの集約に載せられるのは同じ Gateway の上流だけなので、最初に選んだものに合わせる。
  const gatewayID = saved || chosen.length > 0 ? members.gatewayID : undefined
  const excluded =
    gatewayID !== undefined && candidates.some((item) => item.gateway.id !== gatewayID)

  function toggle(gateway: string, upstreamPath: string, checked: boolean) {
    const tools = { ...members.tools }
    if (checked) tools[upstreamPath] = ''
    else delete tools[upstreamPath]
    setMembers({ gatewayID: gateway, tools })
  }

  async function saveTo(gateway: McpGateway, resourceServerID: string) {
    const aggregation: McpGatewayAggregation = {
      path: path.trim(),
      resource_server_id: resourceServerID,
      members: Object.entries(members.tools).map(([upstream_path, tools]) => ({
        upstream_path,
        ...(tools.trim() ? { tools: parseScopes(tools) } : {}),
      })),
    }
    await updateMcpGateway(csrfToken, gateway.id, {
      aggregations: [
        ...aggregationsInput(gateway).filter((item) => item.path !== saved?.aggregation.path),
        aggregation,
      ],
    })
  }

  async function save(gateway: McpGateway): Promise<string> {
    // 集約のトークンは集約の登録のスコープしか持てないので、選んだ上流のスコープをすべて登録する (REQ-OAUTH2-129)。
    const memberScopes = candidates
      .filter((item) => item.gateway.id === gateway.id && chosen.includes(item.upstream.path))
      .flatMap((item) => item.scopes)
    if (saved) {
      const scopes = [...new Set([...saved.server.scopes, ...memberScopes])]
      if (name.trim() !== saved.server.name || scopes.length !== saved.server.scopes.length) {
        await updateMcpResourceServer(csrfToken, saved.server.id, { name: name.trim(), scopes })
      }
      await saveTo(gateway, saved.server.id)
      return saved.server.id
    }
    // 公開 URL は IdMagic 自身が検証するので、DPoP は中継と同じく求めない (REQ-OAUTH2-137)。
    const created = await createMcpResourceServer(csrfToken, {
      name: name.trim(),
      resource: `${issuerURL()}/mcp/${path.trim()}`,
      scopes: [...new Set(memberScopes)],
      dpop_bound_access_tokens_required: false,
    })
    try {
      await saveTo(gateway, created.id)
    } catch (cause) {
      // 集約に対応しない接続先を残さない。
      await deleteMcpResourceServer(csrfToken, created.id).catch(() => undefined)
      throw cause
    }
    return created.id
  }

  async function submit(event: FormEvent) {
    event.preventDefault()
    const gateway = managedGateways(gateways).find((item) => item.id === members.gatewayID)
    if (!validation.data || !gateway) {
      validation.revealAll()
      return
    }
    setBusy(true)
    setError('')
    try {
      const id = await save(gateway)
      window.location.assign(saved ? gatewayURL('aggregations') : gatewayURL('aggregations', id))
    } catch (cause) {
      setError(serverErrorMessage(cause, t, t.saveFailed))
      setBusy(false)
    }
  }

  return (
    <GatewayShell
      active="aggregations"
      actorUsername={actorUsername}
      title={saved?.server.name ?? t.addAggregation}
      description={t.aggregationsDescription}
      actions={
        <Button
          variant="outline"
          nativeButton={false}
          render={<a href={gatewayURL('aggregations')} />}
        >
          <IconArrowLeft size={16} aria-hidden="true" />
          {t.backToList}
        </Button>
      }
    >
      <div className="space-y-4">
        {saved ? (
          <Card className="p-4">
            <McpConnectionGuide server={saved.server} inGatewayConsole />
          </Card>
        ) : null}
        {error ? <Alert variant="destructive">{error}</Alert> : null}
        <Card className="w-full admin-form p-4">
          <form className="grid items-start gap-4 md:grid-cols-2" onSubmit={submit}>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="name" required>
                {t.name}
              </Label>
              <Input
                id="name"
                value={name}
                required
                onChange={(event) => setName(event.target.value)}
                {...validation.fieldProps('name')}
              />
              <FieldError form={validation} name="name" />
            </div>
            {saved ? null : (
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="public-path" required>
                  {t.publicPath}
                </Label>
                <Input
                  id="public-path"
                  value={path}
                  required
                  onChange={(event) => setPath(event.target.value)}
                  {...validation.fieldProps('path')}
                />
                <FieldError form={validation} name="path" />
                <p className="break-all text-xs leading-5 text-slate-500">
                  {t.publicPathHelp} {`${issuerURL()}/mcp/${path}`}
                </p>
              </div>
            )}
            <fieldset className="space-y-3 md:col-span-2">
              <legend className="text-sm font-medium">{t.members}</legend>
              {candidates.map((item) => {
                const upstreamPath = item.upstream.path
                const checked =
                  item.gateway.id === gatewayID && Object.hasOwn(members.tools, upstreamPath)
                return (
                  <div key={item.id} className="space-y-1.5">
                    <label className="flex gap-2 text-sm">
                      <input
                        type="checkbox"
                        checked={checked}
                        disabled={gatewayID !== undefined && item.gateway.id !== gatewayID}
                        onChange={(event) =>
                          toggle(item.gateway.id, upstreamPath, event.target.checked)
                        }
                      />
                      {item.name}
                    </label>
                    {checked ? (
                      <div className="ml-6 space-y-1">
                        <Label htmlFor={`tools-${upstreamPath}`}>{t.memberTools}</Label>
                        <Input
                          id={`tools-${upstreamPath}`}
                          value={members.tools[upstreamPath]}
                          onChange={(event) =>
                            setMembers({
                              ...members,
                              tools: { ...members.tools, [upstreamPath]: event.target.value },
                            })
                          }
                        />
                      </div>
                    ) : null}
                  </div>
                )
              })}
              {excluded ? <p className="text-xs text-slate-500">{t.membersExcluded}</p> : null}
            </fieldset>
            <div className="md:col-span-2">
              <Button type="submit" disabled={busy || !validation.data || chosen.length === 0}>
                {saved ? t.save : t.add}
              </Button>
            </div>
          </form>
        </Card>
      </div>
    </GatewayShell>
  )
}
