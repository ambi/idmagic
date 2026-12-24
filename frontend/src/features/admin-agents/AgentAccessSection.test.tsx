import { fireEvent, screen } from '@testing-library/react'
import { afterEach, expect, it, mock, spyOn } from 'bun:test'
import * as api from '../../api'
import { renderWithRouter } from '../../test/renderWithRouter'
import type { AdminAgent } from '../../types'
import { AgentAccessMaterials, AgentAccessSection } from './AgentAccessSection'

const agent: AdminAgent = {
  id: 'agent-1',
  tenant_id: 't',
  name: 'Assistant',
  owner_user_id: 'u',
  kind: 'autonomous',
  status: 'active',
  client_ids: [],
  created_at: '',
}

afterEach(() => mock.restore())

//spec:covers REQ-IDMANAGEMENT-106, REQ-OAUTH2-094: 期限切れと撤回、欠落、段階と段階のスコープ、規則の条件と上限、セルフホスト型の規則の所在、関係の規則、二層のガードレールを許可判定と区別する。
it('shows access materials without claiming an execution decision', async () => {
  await renderWithRouter(
    <AgentAccessMaterials
      agent={agent}
      summary={{
        as_of: '2026-11-13T00:00:00Z',
        clients: [{ client_id: 'missing-client', scopes: [], missing: true }],
        delegations: [
          {
            user_id: 'expired-user',
            scopes: ['read'],
            state: 'granted',
            granted_at: '2026-10-01T00:00:00Z',
            expires_at: '2026-11-13T00:00:00Z',
            active: false,
          },
          {
            user_id: 'revoked-user',
            scopes: ['write'],
            state: 'revoked',
            granted_at: '2026-10-01T00:00:00Z',
            expires_at: '2027-01-01T00:00:00Z',
            active: false,
          },
        ],
      }}
      guardrails={{
        agent: { version: 'v', updated_at: '', allowed_resources: [] },
        tenant_default: { version: 'v', updated_at: '', max_token_ttl_seconds: 60 },
      }}
      resourceServers={[
        {
          id: 's',
          tenant_id: 't',
          name: 'Documents',
          resource: 'https://docs.example',
          scopes: ['read'],
          state: 'active',
          created_at: '',
          updated_at: '',
          hosting: {
            upstream_url: 'https://upstream.example/mcp',
            authentication: 'token_exchange',
            gateway_rules: {
              tools: {
                read: {
                  impact: 'none',
                  deny_when: 'request.hour > 20',
                  require_approval_when: 'request.risky',
                  limits: [{ by: ['agent'], max_requests: 10, window_seconds: 60 }],
                },
              },
            },
          },
          access_rules: [{ resource_type: 'document', relation: 'viewer', scopes: ['read'] }],
        },
        {
          id: 'self',
          tenant_id: 't',
          name: 'Self-hosted',
          resource: 'https://self.example',
          scopes: [],
          state: 'active',
          created_at: '',
          updated_at: '',
        },
      ]}
      stages={{ s: 'use_read', self: 'use_reversible' }}
    />,
  )
  for (const value of [
    'Authentication client is missing',
    'Expired',
    'Revoked',
    'Read only',
    "Included in the agent's stage",
    'document#viewer',
    'Tools and change levels are in the Gateway configuration rules',
    'Up to reversible changes',
    'request.hour > 20',
    'request.risky',
    '10 requests per 60 seconds by Agent',
    'None allowed',
    '60',
  ]) {
    expect(screen.getByText(value)).toBeTruthy()
  }
  // 規則の表と接続確認の割当の項目が、段階のスコープをそれぞれ示す。
  expect(screen.getAllByText('mcp.read')).toHaveLength(2)
  expect(screen.getAllByText('mcp.read mcp.write')).toHaveLength(2)
  expect(screen.getByText(/does not guarantee permission/)).toBeTruthy()
  expect(document.querySelector('form')).toBeNull()
})

//spec:covers REQ-IDMANAGEMENT-106: 空の各材料を区別する。
it('explains empty materials', async () => {
  await renderWithRouter(
    <AgentAccessMaterials
      agent={agent}
      summary={{ as_of: '2026-11-13T00:00:00Z', clients: [], delegations: [] }}
      guardrails={{}}
      resourceServers={[]}
      stages={{}}
    />,
  )
  expect(screen.getByText('No authentication clients yet.')).toBeTruthy()
  expect(screen.getByText('No delegation grants.')).toBeTruthy()
  expect(screen.getByText('No connection rules are registered.')).toBeTruthy()
  expect(screen.getAllByText('Not configured')).toHaveLength(2)
})

//spec:covers REQ-OAUTH2-094: 接続先ごとに三項目の状態と、不足している設定とその修正先を示す。
it('shows per-server check states with guidance linking to where each gap is fixed', async () => {
  await renderWithRouter(
    <AgentAccessMaterials
      agent={agent}
      summary={{
        as_of: '2026-11-13T00:00:00Z',
        clients: [{ client_id: 'bound-client', scopes: ['read'], missing: false }],
        delegations: [],
      }}
      guardrails={{
        agent: {
          version: 'v',
          updated_at: '',
          allowed_resources: ['https://ok.example'],
        },
        tenant_default: {
          version: 'v',
          updated_at: '',
          allowed_resources: ['https://ok.example'],
        },
      }}
      resourceServers={[
        {
          id: 'srv-ok',
          tenant_id: 't',
          name: 'Ready connection',
          resource: 'https://ok.example',
          scopes: ['read'],
          client_id: 'eval-client',
          state: 'active',
          created_at: '',
          updated_at: '',
        },
        {
          id: 'srv-gap',
          tenant_id: 't',
          name: 'Incomplete connection',
          resource: 'https://gap.example',
          scopes: ['admin'],
          state: 'disabled',
          created_at: '',
          updated_at: '',
        },
      ]}
      stages={{ 'srv-ok': 'use_read', 'srv-gap': null }}
    />,
  )
  expect(screen.getAllByText('No issues')).toHaveLength(3)
  expect(screen.getAllByText('Missing settings')).toHaveLength(3)
  const serverEdit = '/admin/mcp-resource-servers/srv-gap/edit'
  for (const [guidance, href] of [
    ['The registration is disabled.', serverEdit],
    ['The Agent has no stage on this connection.', '/admin/mcp-resource-servers/srv-gap'],
    [
      'The Agent guardrail denies issuance for this connection.',
      '/admin/agents/agent-1/edit#agent-guardrails',
    ],
  ] as const) {
    expect(screen.getByRole('link', { name: new RegExp(guidance) })).toHaveAttribute('href', href)
  }
  // テナントのデフォルトは管理コンソールに編集画面がないため、管理 API を案内してリンクにしない。
  const tenantGuidance = screen.getByText(/The tenant default guardrail denies issuance/)
  expect(tenantGuidance.textContent).toContain('PUT /api/admin/v1/agent-guardrail-default')
  expect(tenantGuidance.closest('a')).toBeNull()
  expect(screen.getByText(/does not connect to MCP servers or run business tools/)).toBeTruthy()
})

//spec:covers REQ-IDMANAGEMENT-106: 材料の一部の読み取りが失敗したら、読めた材料も示さずに失敗を示し、再試行で読み直す。
it('shows a failure instead of partial materials and reloads on retry', async () => {
  const summary = spyOn(api, 'getAgentAccessSummary')
    .mockRejectedValueOnce(new Error('unavailable'))
    .mockResolvedValue({ as_of: '2026-11-13T00:00:00Z', clients: [], delegations: [] })
  spyOn(api, 'getAgentGuardrailPolicy').mockResolvedValue({})
  spyOn(api, 'listMcpResourceServersWithGateways').mockResolvedValue([])
  await renderWithRouter(<AgentAccessSection agent={agent} csrfToken="csrf" />)
  expect(await screen.findByRole('alert')).toHaveTextContent("Couldn't load access information.")
  expect(screen.queryByText('Not configured')).toBeNull()
  fireEvent.click(screen.getByRole('button', { name: 'Retry' }))
  expect(await screen.findByText('No delegation grants.')).toBeTruthy()
  expect(screen.queryByRole('alert')).toBeNull()
  expect(summary).toHaveBeenCalledTimes(2)
})
