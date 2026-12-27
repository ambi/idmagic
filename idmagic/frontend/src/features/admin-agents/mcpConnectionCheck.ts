import type {
  AgentAccessSummary,
  AgentGuardrailPolicy,
  AgentGuardrailPolicySet,
  AgentSummaryResponse,
  McpResourceServerResponse,
} from '../../types'
import type { McpAssignmentRange } from '../../lib/mcpAccess'

// MCP 接続の確認項目 (REQ-OAUTH2-094)。IdMagic が保存値と割当の判定だけで求める三項目で、
// MCP サーバーへの到達を要する確認と、ツールの単位の確認（ツールは Gateway の規則にある）は含まない。
export type ConnectionCheckItem = 'registration' | 'assignment' | 'tokenLimits'

export const CONNECTION_CHECK_ITEMS: ConnectionCheckItem[] = [
  'registration',
  'assignment',
  'tokenLimits',
]

// ConnectionCheckGap は項目の不足の理由である。文言と修正先は画面の辞書が持つ。
// ガードレールの拒否は、修正先が異なるため Agent 別とテナントのデフォルトの層で分ける。
export type ConnectionCheckGap =
  | 'registration_inactive'
  | 'assignment_agent_inactive'
  | 'assignment_no_credentials'
  | 'assignment_unknown'
  | 'agent_guardrail_resource'
  | 'agent_guardrail_expired'
  | 'tenant_guardrail_resource'
  | 'tenant_guardrail_expired'

// AgentRangeResult は判定で Agent が持つ範囲である。null は割当がなく、
// 'unknown' は判定を求められなかったことを表す。
export type AgentRangeResult = McpAssignmentRange | null | 'unknown'

// McpConnectionCheck は一つの接続先の確認結果である。不足のない項目は空の配列を持つ。
// range は判定で Agent が持つ範囲で、割当の項目に許されたスコープを示すのに使う。
export type McpConnectionCheck = {
  server: McpResourceServerResponse
  range: Exclude<AgentRangeResult, null>
  items: Record<ConnectionCheckItem, ConnectionCheckGap[]>
}

const GUARDRAIL_GAPS = {
  agent: {
    resource: 'agent_guardrail_resource',
    expired: 'agent_guardrail_expired',
  },
  tenant: {
    resource: 'tenant_guardrail_resource',
    expired: 'tenant_guardrail_expired',
  },
} as const satisfies Record<string, Record<string, ConnectionCheckGap>>

// guardrailDeniedGaps は、一つの層のガードレールが、この接続先の発行を deny で拒否する項目を返す。
// 違反時の扱いを省いた項目は deny である。require_approval への降格と、ポリシー全体の
// require_approval、接続に関係しない項目 (発行の計数、代行の段数、トークンの有効期間) は対象外である。
function guardrailDeniedGaps(
  layer: keyof typeof GUARDRAIL_GAPS,
  policy: AgentGuardrailPolicy | undefined,
  server: McpResourceServerResponse,
  now: Date,
): ConnectionCheckGap[] {
  if (!policy) return []
  const gaps = GUARDRAIL_GAPS[layer]
  const deny = (action: string | undefined) => (action ?? 'deny') === 'deny'
  const result: ConnectionCheckGap[] = []
  const allowedResources = policy.allowed_resources
  if (
    allowedResources !== undefined &&
    !allowedResources.includes(server.resource) &&
    deny(policy.on_violation?.allowed_resources)
  ) {
    result.push(gaps.resource)
  }
  if (
    policy.expires_at !== undefined &&
    now.getTime() >= new Date(policy.expires_at).getTime() &&
    deny(policy.on_violation?.expires_at)
  ) {
    result.push(gaps.expired)
  }
  return result
}

// checkMcpConnections は、接続先ごとに三項目の状態を保存値と割当の判定から求める (REQ-OAUTH2-094)。
// ranges は接続先ごとに判定で Agent が持つ範囲である。割当のない接続先は確かめるものがないので、結果に含めない。
export function checkMcpConnections({
  agent,
  summary,
  guardrails,
  resourceServers,
  ranges,
  now = new Date(),
}: {
  agent: AgentSummaryResponse
  summary: AgentAccessSummary
  guardrails: AgentGuardrailPolicySet
  resourceServers: McpResourceServerResponse[]
  ranges: Record<string, AgentRangeResult>
  now?: Date
}): McpConnectionCheck[] {
  const boundClients = summary.clients.filter((client) => !client.missing)
  return resourceServers.flatMap((server) => {
    const range = server.id in ranges ? ranges[server.id] : 'unknown'
    if (range === null) return []
    const registration: ConnectionCheckGap[] = []
    if (server.state !== 'active') registration.push('registration_inactive')

    const assignment: ConnectionCheckGap[] = []
    if (agent.status !== 'active') assignment.push('assignment_agent_inactive')
    if (boundClients.length === 0) assignment.push('assignment_no_credentials')
    // 判定を求められなければ、割当がないとは示さず、確かめられないことを示す。
    if (range === 'unknown') assignment.push('assignment_unknown')

    // 接続先のスコープはクライアントの登録の外でも発行されるので (REQ-OAUTH2-124)、束縛先のスコープは不足に数えない。
    const tokenLimits: ConnectionCheckGap[] = [
      ...guardrailDeniedGaps('agent', guardrails.agent, server, now),
      ...guardrailDeniedGaps('tenant', guardrails.tenant_default, server, now),
    ]

    return [{ server, range, items: { registration, assignment, tokenLimits } }]
  })
}
