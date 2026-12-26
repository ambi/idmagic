import { useEffect, useState } from 'react'
import {
  getAgentAccessSummary,
  getAgentGuardrailPolicy,
  listMcpResourceServersWithGateways,
  tenantURL,
} from '../../api'
import { StepUpRequiredError, UnauthenticatedError } from '../../api/core'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { allowedRange } from './agentScopes'
import { useDictionary, useLocale } from '../../lib/i18n'
import { type McpAssignmentRange, rangeCovers } from '../../lib/mcpAccess'
import type {
  GatewayToolRule,
  AgentAccessSummary,
  AdminAgent,
  AgentGuardrailPolicy,
  AgentGuardrailPolicySet,
  McpResourceServer,
} from '../../types'
import { agentAccessDictionary } from './AgentAccessSection.i18n'
import {
  CONNECTION_CHECK_ITEMS,
  checkMcpConnections,
  type AgentRangeResult,
  type ConnectionCheckGap,
  type ConnectionCheckItem,
  type McpConnectionCheck,
} from './mcpConnectionCheck'

// AccessRow は、マネージド型の規則のツールか、ツールを IdMagic が知らない接続先（tool がない）の行である。
type AccessRow = { server: McpResourceServer; tool?: { name: string; rule: GatewayToolRule } }

type AgentAccessData = {
  summary: AgentAccessSummary
  guardrails: AgentGuardrailPolicySet
  resourceServers: McpResourceServer[]
  ranges: Record<string, AgentRangeResult>
}

// loadAgentRanges は接続先ごとに、判定で Agent が持つ範囲を求める (REQ-OAUTH2-094)。
// 一つの判定の失敗は節全体を止めず、その接続先に 'unknown' を置く。
async function loadAgentRanges(
  csrfToken: string,
  servers: McpResourceServer[],
  agentID: string,
): Promise<Record<string, AgentRangeResult>> {
  const entries = await Promise.all(
    servers.map(async (server): Promise<[string, AgentRangeResult]> => {
      try {
        return [server.id, await allowedRange(csrfToken, server, agentID)]
      } catch (error) {
        if (error instanceof UnauthenticatedError || error instanceof StepUpRequiredError) {
          throw error
        }
        return [server.id, 'unknown']
      }
    }),
  )
  return Object.fromEntries(entries)
}

async function loadAgentAccess(csrfToken: string, agentID: string): Promise<AgentAccessData> {
  const [summary, guardrails, resourceServers] = await Promise.all([
    getAgentAccessSummary(agentID),
    getAgentGuardrailPolicy(agentID),
    listMcpResourceServersWithGateways(),
  ])
  const ranges = await loadAgentRanges(csrfToken, resourceServers, agentID)
  return { summary, guardrails, resourceServers, ranges }
}

// AgentAccessSection は Agent 詳細に権限の材料を示す (REQ-IDMANAGEMENT-106)。材料は詳細とは別に読み、
// 読み取りの失敗を節の中に留めて、停止などの操作を使えるままにする。一部だけが読めた材料は示さない。
export function AgentAccessSection({ agent, csrfToken }: { agent: AdminAgent; csrfToken: string }) {
  const t = useDictionary(agentAccessDictionary)
  const [data, setData] = useState<AgentAccessData>()
  const [failed, setFailed] = useState(false)
  const [attempt, setAttempt] = useState(0)

  // biome-ignore lint/correctness/useExhaustiveDependencies: attempt は再試行で読み直すための依存である。
  useEffect(() => {
    let active = true
    setFailed(false)
    loadAgentAccess(csrfToken, agent.id)
      .then((loaded) => {
        if (active) setData(loaded)
      })
      .catch(() => {
        if (active) setFailed(true)
      })
    return () => {
      active = false
    }
  }, [csrfToken, agent.id, attempt])

  return (
    <section aria-labelledby="agent-access-heading" className="mt-8 space-y-4">
      <h2 id="agent-access-heading" className="text-lg font-semibold">
        {t.title}
      </h2>
      {failed ? (
        <Alert variant="destructive" className="flex flex-wrap items-center justify-between gap-2">
          <span>{t.loadFailed}</span>
          <Button variant="outline" onClick={() => setAttempt((count) => count + 1)}>
            {t.retry}
          </Button>
        </Alert>
      ) : data ? (
        <AgentAccessMaterials agent={agent} {...data} />
      ) : (
        <p className="text-sm text-slate-500">{t.loading}</p>
      )}
    </section>
  )
}

export function AgentAccessMaterials({
  agent,
  summary,
  guardrails,
  resourceServers,
  ranges,
}: AgentAccessData & { agent: AdminAgent }) {
  const t = useDictionary(agentAccessDictionary)
  const { locale } = useLocale()
  const date = (value: string) => new Date(value).toLocaleString(locale)
  const rows: AccessRow[] = resourceServers.flatMap((server): AccessRow[] =>
    server.hosting
      ? Object.entries(server.hosting.gateway_rules?.tools ?? {})
          .sort(([a], [b]) => a.localeCompare(b))
          .map(([name, rule]) => ({ server, tool: { name, rule } }))
      : [{ server }],
  )
  const checks = checkMcpConnections({
    agent,
    summary,
    guardrails,
    resourceServers,
    ranges,
  })
  return (
    <div className="space-y-6">
      <p className="rounded-md border border-slate-200 bg-slate-50 p-4 text-sm">{t.help}</p>
      <Card className="space-y-3 p-6">
        <dl className="grid gap-3 sm:grid-cols-2">
          <div>
            <dt className="font-semibold">{t.asOf}</dt>
            <dd>{date(summary.as_of)}</dd>
          </div>
          <div>
            <dt className="font-semibold">{t.lastIssued}</dt>
            <dd>
              {summary.last_token_issued_at ? date(summary.last_token_issued_at) : t.noRecord}
            </dd>
          </div>
        </dl>
      </Card>
      <Card className="space-y-3 p-6">
        <h3 className="font-semibold">{t.clients}</h3>
        {summary.clients.length === 0 ? (
          <p>{t.noClients}</p>
        ) : (
          <ul className="space-y-3">
            {summary.clients.map((client) => (
              <li key={client.client_id}>
                <a
                  className="underline"
                  href={tenantURL(`/admin/clients/${encodeURIComponent(client.client_id)}`)}
                >
                  {client.name || client.client_id}
                </a>
                {client.name ? <p className="text-sm">{client.client_id}</p> : null}
                {client.missing ? (
                  <p>{t.missing}</p>
                ) : (
                  <p>{client.scopes.join(', ') || t.noValues}</p>
                )}
              </li>
            ))}
          </ul>
        )}
      </Card>
      <Card className="space-y-3 overflow-x-auto p-6">
        <h3 className="font-semibold">{t.delegations}</h3>
        {summary.delegations.length === 0 ? (
          <p>{t.noDelegations}</p>
        ) : (
          <table className="w-full text-left text-sm">
            <thead>
              <tr>
                {[t.user, t.scopes, t.state, t.expires].map((label) => (
                  <th key={label} className="p-2">
                    {label}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {summary.delegations.map((grant) => (
                <tr key={grant.user_id} className="border-t">
                  <td className="p-2">
                    <a
                      className="underline"
                      href={tenantURL(`/admin/users/${encodeURIComponent(grant.user_id)}`)}
                    >
                      {grant.user_id}
                    </a>
                  </td>
                  <td className="p-2">{grant.scopes.join(', ')}</td>
                  <td className="p-2">
                    {grant.state === 'revoked' ? t.revoked : grant.active ? t.active : t.expired}
                  </td>
                  <td className="p-2">{date(grant.expires_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Card>
      <Card className="space-y-3 overflow-x-auto p-6">
        <h3 className="font-semibold">{t.rules}</h3>
        {rows.length === 0 ? (
          <p>{t.noRules}</p>
        ) : (
          <table className="w-full text-left text-sm">
            <thead>
              <tr>
                {[t.server, t.operation, t.scopes, t.conditions, t.limits].map((label) => (
                  <th key={label} className="p-2">
                    {label}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((row) => {
                const { server, tool } = row
                const range = server.id in ranges ? ranges[server.id] : 'unknown'
                const gatewayRule = tool?.rule
                // 必要なスコープを書いていないツールは、登録のすべてのスコープが要る (REQ-OAUTH2-123)。
                const required = gatewayRule?.scopes?.length ? gatewayRule.scopes : server.scopes
                return (
                  <tr key={`${server.id}/${tool?.name ?? ''}`} className="border-t align-top">
                    <td className="p-2">
                      <a
                        className="underline"
                        href={tenantURL(
                          `/admin/mcp-resource-servers/${encodeURIComponent(server.id)}/edit`,
                        )}
                      >
                        {server.name}
                      </a>
                      <p>{server.resource}</p>
                      <p>{server.state}</p>
                    </td>
                    <td className="p-2">
                      {tool ? <p className="font-mono">{tool.name}</p> : <p>{t.selfHostedTools}</p>}
                      <p>
                        {range === 'unknown'
                          ? t.rangeUnknown
                          : range && (!tool || rangeCovers(range, required))
                            ? t.assigned
                            : t.unassigned}
                      </p>
                    </td>
                    <td className="p-2 font-mono">
                      {tool ? required.join(' ') || '—' : rangeText(range, server)}
                    </td>
                    <td className="space-y-2 p-2">
                      {gatewayRule?.deny_when ? (
                        <div>
                          {t.denyWhen}
                          <code className="block whitespace-pre-wrap">{gatewayRule.deny_when}</code>
                        </div>
                      ) : null}
                      {gatewayRule?.require_approval_when ? (
                        <div>
                          {t.approvalWhen}
                          <code className="block whitespace-pre-wrap">
                            {gatewayRule.require_approval_when}
                          </code>
                        </div>
                      ) : null}
                      {gatewayRule?.require_approval && <p>{t.approval}</p>}
                      {!tool
                        ? t.selfHostedRules
                        : !gatewayRule?.deny_when &&
                            !gatewayRule?.require_approval_when &&
                            !gatewayRule?.require_approval
                          ? t.noConditions
                          : null}
                    </td>
                    <td className="p-2">
                      {gatewayRule?.limits?.length
                        ? gatewayRule.limits.map((limit) => (
                            <p
                              key={`${limit.window_seconds}/${[...(limit.by ?? [])].sort().join(',')}`}
                            >
                              {t.limit
                                .replace(
                                  '{by}',
                                  (limit.by ?? [])
                                    .map((by) => (by === 'agent' ? t.agent : t.user))
                                    .join(', ') || t.global,
                                )
                                .replace('{seconds}', String(limit.window_seconds))
                                .replace('{count}', String(limit.max_requests))}
                            </p>
                          ))
                        : !tool
                          ? t.selfHostedRules
                          : t.noLimits}
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        )}
      </Card>
      <McpConnectionCheckCard agent={agent} checks={checks} />
      <Card className="space-y-4 p-6">
        <h3 className="font-semibold">{t.guardrails}</h3>
        <GuardrailPolicy title={t.agentPolicy} policy={guardrails.agent} />
        <GuardrailPolicy title={t.tenantPolicy} policy={guardrails.tenant_default} />
      </Card>
    </div>
  )
}
// rangeText は、範囲のうち登録にあるスコープを示す。登録にないスコープはトークンに載らない。
function rangeText(range: AgentRangeResult, server: McpResourceServer): string {
  if (range === null || range === 'unknown') return '—'
  return scopesIn(range, server).join(' ') || '—'
}

const scopesIn = (range: McpAssignmentRange, server: McpResourceServer) =>
  range === 'all' ? server.scopes : range

// McpConnectionCheckCard は接続先ごとの確認項目と不足の案内を示す (REQ-OAUTH2-094)。
// 判定は mcpConnectionCheck が保存値から行い、ここは結果の表示だけを担う。
function McpConnectionCheckCard({
  agent,
  checks,
}: {
  agent: AdminAgent
  checks: McpConnectionCheck[]
}) {
  const t = useDictionary(agentAccessDictionary)
  const itemLabels: Record<ConnectionCheckItem, string> = {
    registration: t.itemRegistration,
    assignment: t.itemAssignment,
    tokenLimits: t.itemTokenLimits,
  }
  const agentPage = (suffix: string) => `/admin/agents/${encodeURIComponent(agent.id)}${suffix}`
  // 不足ごとの案内と修正先。修正先の画面がない不足は href を持たない。
  const gapGuide = (
    gap: ConnectionCheckGap,
    serverEdit: string,
    connectionPage: string,
  ): { text: string; href?: string } => {
    switch (gap) {
      case 'registration_inactive':
        return { text: t.gapRegistrationInactive, href: serverEdit }
      case 'assignment_agent_inactive':
        return { text: t.gapAssignmentAgentInactive, href: agentPage('/edit') }
      case 'assignment_no_credentials':
        return { text: t.gapAssignmentNoCredentials, href: agentPage('/credentials') }
      case 'assignment_unassigned':
        return { text: t.gapAssignmentUnassigned, href: agentPage('/resources') }
      case 'assignment_unknown':
        return { text: t.gapAssignmentUnknown, href: connectionPage }
      case 'agent_guardrail_resource':
        return { text: t.gapAgentGuardrailResource, href: agentPage('/edit#agent-guardrails') }
      case 'agent_guardrail_expired':
        return { text: t.gapAgentGuardrailExpired, href: agentPage('/edit#agent-guardrails') }
      case 'tenant_guardrail_resource':
        return { text: t.gapTenantGuardrailResource }
      case 'tenant_guardrail_expired':
        return { text: t.gapTenantGuardrailExpired }
    }
  }
  return (
    <Card className="space-y-3 p-6">
      <h3 className="font-semibold">{t.connectionCheck}</h3>
      <p className="text-sm text-slate-600">{t.connectionCheckHelp}</p>
      {checks.length === 0 ? (
        <p>{t.noConnections}</p>
      ) : (
        checks.map(({ server, range, items }) => {
          const serverEdit = `/admin/mcp-resource-servers/${encodeURIComponent(server.id)}/edit`
          return (
            <section
              key={server.id}
              className="space-y-2 border-t pt-3 first:border-t-0 first:pt-0"
            >
              <h4 className="font-semibold">
                <a className="underline" href={tenantURL(serverEdit)}>
                  {server.name}
                </a>
              </h4>
              <ul className="space-y-2">
                {CONNECTION_CHECK_ITEMS.map((item) => {
                  const gaps = items[item]
                  return (
                    <li key={item} className="text-sm">
                      <p>
                        <span className="font-medium">{itemLabels[item]}</span>{' '}
                        {gaps.length === 0 ? t.checkOk : t.checkGap}
                      </p>
                      {item === 'assignment' && rangeText(range, server) !== '—' ? (
                        <p>
                          {t.allowedScopes} <code>{rangeText(range, server)}</code>
                        </p>
                      ) : null}
                      {gaps.map((gap) => {
                        const { text, href } = gapGuide(
                          gap,
                          serverEdit,
                          `/admin/mcp-resource-servers/${encodeURIComponent(server.id)}`,
                        )
                        return (
                          <p key={gap}>
                            {href ? (
                              <a className="underline" href={tenantURL(href)}>
                                {text}
                              </a>
                            ) : (
                              text
                            )}
                          </p>
                        )
                      })}
                    </li>
                  )
                })}
              </ul>
            </section>
          )
        })
      )}
    </Card>
  )
}

function GuardrailPolicy({ title, policy }: { title: string; policy?: AgentGuardrailPolicy }) {
  const t = useDictionary(agentAccessDictionary)
  const { locale } = useLocale()
  return (
    <section className="space-y-2">
      <h4 className="font-semibold">{title}</h4>
      {!policy ? (
        <p>{t.noPolicy}</p>
      ) : (
        <dl className="grid gap-2 sm:grid-cols-2">
          {(['allowed_resources', 'allowed_authorization_detail_types'] as const).map((key) =>
            policy[key] === undefined ? null : (
              <div key={key}>
                <dt>{t[key]}</dt>
                <dd>{policy[key]!.join(', ') || t.noValues}</dd>
              </div>
            ),
          )}
          {(['max_token_ttl_seconds', 'max_delegation_depth'] as const).map((key) =>
            policy[key] === undefined ? null : (
              <div key={key}>
                <dt>{t[key]}</dt>
                <dd>{policy[key]}</dd>
              </div>
            ),
          )}
          {policy.issuance_rate ? (
            <div>
              <dt>{t.issuance_rate}</dt>
              <dd>
                {t.issuanceRate
                  .replace('{count}', String(policy.issuance_rate.max_issuances))
                  .replace('{seconds}', String(policy.issuance_rate.window_seconds))}
              </dd>
            </div>
          ) : null}
          {policy.expires_at ? (
            <div>
              <dt>{t.expires_at}</dt>
              <dd>{new Date(policy.expires_at).toLocaleString(locale)}</dd>
            </div>
          ) : null}
          <div>
            <dt>{t.require_approval}</dt>
            <dd>{policy.require_approval ? t.yes : t.no}</dd>
          </div>
          {Object.entries(policy.on_violation ?? {}).map(([key, value]) => (
            <div key={key}>
              <dt>
                {t.on_violation}:{' '}
                {t[key as keyof NonNullable<AgentGuardrailPolicy['on_violation']>]}
              </dt>
              <dd>{value === 'deny' ? t.deny : t.require_approval_action}</dd>
            </div>
          ))}
        </dl>
      )}
    </section>
  )
}
