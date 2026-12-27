import type {
  AgentAccessSummary,
  AgentGuardrailPolicySet,
  AgentSummaryResponse,
  McpResourceServerResponse,
} from '../../types'
import { expect, it } from 'bun:test'
import {
  type AgentRangeResult,
  CONNECTION_CHECK_ITEMS,
  checkMcpConnections,
  type ConnectionCheckGap,
  type ConnectionCheckItem,
} from './mcpConnectionCheck'

const agent: AgentSummaryResponse = {
  id: 'agent-1',
  tenant_id: 't',
  name: 'Assistant',
  owner_user_id: 'u',
  kind: 'autonomous',
  status: 'active',
  client_ids: [],
  created_at: '',
}

const summary = (clients: AgentAccessSummary['clients']): AgentAccessSummary => ({
  as_of: '2026-11-13T00:00:00Z',
  clients,
  delegations: [],
})

const boundClient = { client_id: 'c1', scopes: ['read'], missing: false }

const server = (overrides: Partial<McpResourceServerResponse> = {}): McpResourceServerResponse => ({
  id: 'srv-1',
  tenant_id: 't',
  name: 'Docs',
  resource: 'https://docs.example',
  scopes: [],
  client_id: 'eval-client',
  state: 'active',
  access_token_ttl_seconds: 300,
  dpop_bound_access_tokens_required: false,
  created_at: '',
  updated_at: '',
  ...overrides,
})

function check(overrides: {
  agent?: AgentSummaryResponse
  summary?: AgentAccessSummary
  guardrails?: AgentGuardrailPolicySet
  servers?: McpResourceServerResponse[]
  range?: AgentRangeResult
  now?: Date
}) {
  const result = checkMcpConnections({
    agent: overrides.agent ?? agent,
    summary: overrides.summary ?? summary([boundClient]),
    guardrails: overrides.guardrails ?? {},
    resourceServers: overrides.servers ?? [server()],
    ranges: { 'srv-1': overrides.range === undefined ? 'all' : overrides.range },
    now: overrides.now,
  })
  expect(result).toHaveLength(overrides.servers?.length ?? 1)
  return result[0]!
}

const gapsOf = (result: ReturnType<typeof check>, item: ConnectionCheckItem) => result.items[item]

//spec:covers REQ-OAUTH2-094: 登録、割当、トークンの上限の三項目を保存値と割当の判定だけで求め、ツールの単位の確認は示さない。
it('reports no gaps for a fully configured connection', () => {
  const result = check({})
  expect(CONNECTION_CHECK_ITEMS).toEqual(['registration', 'assignment', 'tokenLimits'])
  for (const item of CONNECTION_CHECK_ITEMS) {
    expect(gapsOf(result, item)).toEqual([])
  }
  expect(result.range).toBe('all')
})

//spec:covers REQ-OAUTH2-094: 登録の不足は接続先の状態で示す。
it('flags an inactive registration and accepts a direct connection', () => {
  const result = check({
    servers: [server({ state: 'disabled', client_id: undefined })],
  })
  expect(gapsOf(result, 'registration')).toEqual(['registration_inactive'])
  expect(gapsOf(check({ servers: [server({ client_id: undefined })] }), 'registration')).toEqual([])
})

//spec:covers REQ-OAUTH2-094: 割当の不足は Agent の状態、資格情報、判定の結果で示す。
it('flags each assignment gap independently', () => {
  const cases: Array<{
    name: string
    overrides: Parameters<typeof check>[0]
    expected: ConnectionCheckGap[]
  }> = [
    {
      name: 'agent not active',
      overrides: { agent: { ...agent, status: 'disabled' } },
      expected: ['assignment_agent_inactive'],
    },
    {
      name: 'no bound credentials',
      overrides: { summary: summary([{ client_id: 'gone', scopes: [], missing: true }]) },
      expected: ['assignment_no_credentials'],
    },
  ]
  for (const { name, overrides, expected } of cases) {
    expect({ name, gaps: gapsOf(check(overrides), 'assignment') }).toEqual({
      name,
      gaps: expected,
    })
  }
})

//spec:covers REQ-OAUTH2-094: 割当のない MCP サーバーは不足として示さない。
it('leaves out servers that are not assigned', () => {
  expect(
    checkMcpConnections({
      agent,
      summary: summary([boundClient]),
      guardrails: {},
      resourceServers: [server()],
      ranges: { 'srv-1': null },
    }),
  ).toEqual([])
})

//spec:covers REQ-OAUTH2-094: 判定を完了できなければ、割当がないと示さず確かめられないことを示す。
it('does not claim missing assignments when the range could not be decided', () => {
  expect(gapsOf(check({ range: 'unknown' }), 'assignment')).toEqual(['assignment_unknown'])
})

//spec:covers REQ-OAUTH2-124: 接続先のスコープはクライアントの登録の外でも発行されるので、束縛先のスコープは不足に数えない。
it('does not count client scopes as token limit gaps', () => {
  const unscoped = summary([{ client_id: 'c1', scopes: [], missing: false }])
  expect(gapsOf(check({ summary: unscoped }), 'tokenLimits')).toEqual([])
})

//spec:covers REQ-OAUTH2-094: require_approval への降格は発行の不足に数えない。
it('does not count require_approval demotions as token limit gaps', () => {
  const result = check({
    guardrails: {
      agent: {
        version: 'v',
        updated_at: '',
        allowed_resources: ['https://other.example'],
        on_violation: { allowed_resources: 'require_approval' },
      },
      tenant_default: { version: 'v', updated_at: '', require_approval: true },
    },
  })
  expect(gapsOf(result, 'tokenLimits')).toEqual([])
})

//spec:covers REQ-OAUTH2-094: ガードレールの deny を、リソース、期限切れと、拒否した層で区別して示す。
it('flags guardrail denials by kind and by the layer that denies', () => {
  const result = check({
    guardrails: {
      agent: {
        version: 'v',
        updated_at: '',
        expires_at: '2026-11-12T00:00:00Z',
      },
      tenant_default: {
        version: 'v',
        updated_at: '',
        allowed_resources: ['https://other.example'],
      },
    },
    now: new Date('2026-11-13T00:00:00Z'),
  })
  expect(gapsOf(result, 'tokenLimits')).toEqual([
    'agent_guardrail_expired',
    'tenant_guardrail_resource',
  ])
})
