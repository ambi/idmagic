import type {
  AgentAccessSummary,
  AgentGuardrailPolicy,
  AgentGuardrailPolicySet,
  AgentSummaryResponse,
  McpResourceServerResponse,
} from '../../types'
import { useEffect, useState } from 'react'
import {
  getAgentAccessSummary,
  getAgentGuardrailPolicy,
  listMcpResourceServers,
  tenantURL,
} from '../../api'
import { StepUpRequiredError, UnauthenticatedError } from '../../api/core'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { allowedRange } from './agentScopes'
import { useDictionary, useLocale } from '../../lib/i18n'
import { registeredScopes } from '../mcp-assignments/McpAssignmentRangeField'
import { agentAccessDictionary } from './AgentAccessSection.i18n'
import {
  CONNECTION_CHECK_ITEMS,
  checkMcpConnections,
  type AgentRangeResult,
  type ConnectionCheckGap,
  type ConnectionCheckItem,
  type McpConnectionCheck,
} from './mcpConnectionCheck'

type AgentAccessData = {
  summary: AgentAccessSummary
  guardrails: AgentGuardrailPolicySet
  resourceServers: McpResourceServerResponse[]
  ranges: Record<string, AgentRangeResult>
}

// loadAgentRanges は接続先ごとに、判定で Agent が持つ範囲を求める (REQ-OAUTH2-094)。
// 一つの判定の失敗は節全体を止めず、その接続先に 'unknown' を置く。
async function loadAgentRanges(
  csrfToken: string,
  servers: McpResourceServerResponse[],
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
    listMcpResourceServers(),
  ])
  const ranges = await loadAgentRanges(csrfToken, resourceServers, agentID)
  return { summary, guardrails, resourceServers, ranges }
}

// AgentAccessSection は Agent 詳細に権限の材料を示す (REQ-IDMANAGEMENT-106)。材料は詳細とは別に読み、
// 読み取りの失敗を節の中に留めて、停止などの操作を使えるままにする。一部だけが読めた材料は示さない。
export function AgentAccessSection({
  agent,
  csrfToken,
}: {
  agent: AgentSummaryResponse
  csrfToken: string
}) {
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
}: AgentAccessData & { agent: AgentSummaryResponse }) {
  const t = useDictionary(agentAccessDictionary)
  const { locale } = useLocale()
  const date = (value: string) => new Date(value).toLocaleString(locale)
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
      <McpServersCard agent={agent} checks={checks} total={resourceServers.length} />
      {guardrails.agent || guardrails.tenant_default ? (
        <Card className="space-y-4 p-6">
          <h3 className="font-semibold">{t.guardrails}</h3>
          {guardrails.agent ? (
            <GuardrailPolicy title={t.agentPolicy} policy={guardrails.agent} />
          ) : null}
          {guardrails.tenant_default ? (
            <GuardrailPolicy title={t.tenantPolicy} policy={guardrails.tenant_default} />
          ) : null}
        </Card>
      ) : null}
    </div>
  )
}

// McpServersCard は、エージェントが割当を持つ MCP サーバーごとに、使えるスコープと、登録、割当、トークンの上限の
// 確認の結果を示す (REQ-OAUTH2-094)。判定は mcpConnectionCheck が保存値から行い、ここは結果の表示だけを担う。
function McpServersCard({
  agent,
  checks,
  total,
}: {
  agent: AgentSummaryResponse
  checks: McpConnectionCheck[]
  total: number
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
    serverPage: string,
  ): { text: string; href?: string } => {
    switch (gap) {
      case 'registration_inactive':
        return { text: t.gapRegistrationInactive, href: `${serverPage}/edit` }
      case 'assignment_agent_inactive':
        return { text: t.gapAssignmentAgentInactive, href: agentPage('/edit') }
      case 'assignment_no_credentials':
        return { text: t.gapAssignmentNoCredentials, href: agentPage('/credentials') }
      case 'assignment_unknown':
        return { text: t.gapAssignmentUnknown, href: serverPage }
      case 'agent_guardrail_resource':
        return { text: t.gapAgentGuardrailResource.replace('{agent_id}', agent.id) }
      case 'agent_guardrail_expired':
        return { text: t.gapAgentGuardrailExpired.replace('{agent_id}', agent.id) }
      case 'tenant_guardrail_resource':
        return { text: t.gapTenantGuardrailResource }
      case 'tenant_guardrail_expired':
        return { text: t.gapTenantGuardrailExpired }
    }
  }
  const unassigned = total - checks.length
  return (
    <Card className="space-y-3 p-6">
      <h3 className="font-semibold">{t.mcpServers}</h3>
      <p className="text-sm text-slate-600">{t.mcpServersHelp}</p>
      {checks.map(({ server, range, items }) => {
        const serverPage = `/admin/mcp-resource-servers/${encodeURIComponent(server.id)}`
        const scopes = range === 'unknown' ? [] : registeredScopes(range, server.scopes)
        return (
          <section key={server.id} className="space-y-2 border-t pt-3">
            <h4 className="font-semibold">
              <a className="underline" href={tenantURL(serverPage)}>
                {server.name}
              </a>
            </h4>
            <p className="break-all text-sm text-slate-600">{server.resource}</p>
            {scopes.length > 0 ? (
              <p className="text-sm">
                {t.allowedScopes} <code>{scopes.join(' ')}</code>
              </p>
            ) : null}
            <ul className="space-y-1">
              {CONNECTION_CHECK_ITEMS.map((item) => {
                const gaps = items[item]
                return (
                  <li key={item} className="text-sm">
                    <span className="font-medium">{itemLabels[item]}</span>{' '}
                    {gaps.length === 0 ? t.checkOk : t.checkGap}
                    {gaps.map((gap) => {
                      const { text, href } = gapGuide(gap, serverPage)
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
      })}
      {total === 0 ? (
        <p className="text-sm">{t.noMcpServers}</p>
      ) : unassigned > 0 ? (
        <p className="border-t pt-3 text-sm">
          {t.unassigned.replace('{count}', String(unassigned))}{' '}
          <a className="underline" href={tenantURL(agentPage('/resources'))}>
            {t.assign}
          </a>
        </p>
      ) : null}
    </Card>
  )
}

function GuardrailPolicy({ title, policy }: { title: string; policy: AgentGuardrailPolicy }) {
  const t = useDictionary(agentAccessDictionary)
  const { locale } = useLocale()
  return (
    <section className="space-y-2">
      <h4 className="font-semibold">{title}</h4>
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
              {t.on_violation}: {t[key as keyof NonNullable<AgentGuardrailPolicy['on_violation']>]}
            </dt>
            <dd>{value === 'deny' ? t.deny : t.require_approval_action}</dd>
          </div>
        ))}
      </dl>
    </section>
  )
}
