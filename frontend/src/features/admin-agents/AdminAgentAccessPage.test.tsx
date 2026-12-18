import { screen } from '@testing-library/react'
import { expect, it } from 'bun:test'
import { renderWithRouter } from '../../test/renderWithRouter'
import type { AdminAgent } from '../../types'
import { AdminAgentAccessPage } from './AdminAgentAccessPage'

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

//spec:covers REQ-IDMANAGEMENT-106: 期限切れと撤回、欠落、段階、条件と上限、二層のガードレールを許可判定と区別する。
it('shows access materials without claiming an execution decision', async () => {
  await renderWithRouter(
    <AdminAgentAccessPage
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
                  deny_when: 'request.hour > 20',
                  require_approval_when: 'request.risky',
                  limits: [{ by: ['agent'], max_requests: 10, window_seconds: 60 }],
                },
              },
            },
          },
          access_rules: [
            {
              resource_type: 'idmagic_mcp_operation',
              relation: 'invoke',
              scopes: ['read'],
              tool: {
                name: 'read',
                display_name: 'Read documents',
                impact: { changes: 'none', personal_data: false },
              },
            },
          ],
        },
      ]}
      stages={{ s: 'use_read' }}
      catalogs={{
        s: { tools: [], complete: true, received_at: '2026-11-13T00:00:00Z' },
      }}
    />,
  )
  for (const value of [
    'Bound client is missing',
    'Expired',
    'Revoked',
    'Read only',
    "Included in the agent's stage",
    'request.hour > 20',
    'request.risky',
    '10 requests per 60 seconds by Agent',
    'None allowed',
    '60',
  ]) {
    expect(screen.getByText(value)).toBeTruthy()
  }
  expect(screen.getByText(/does not guarantee permission/)).toBeTruthy()
  expect(document.querySelector('form')).toBeNull()
})

//spec:covers REQ-IDMANAGEMENT-106: 空の各材料を区別する。
it('explains empty materials', async () => {
  await renderWithRouter(
    <AdminAgentAccessPage
      agent={agent}
      summary={{ as_of: '2026-11-13T00:00:00Z', clients: [], delegations: [] }}
      guardrails={{}}
      resourceServers={[]}
      stages={{}}
      catalogs={{}}
    />,
  )
  expect(screen.getByText('No authentication clients are bound.')).toBeTruthy()
  expect(screen.getByText('No delegation grants.')).toBeTruthy()
  expect(screen.getByText('No connection rules are registered.')).toBeTruthy()
  expect(screen.getAllByText('Not configured')).toHaveLength(2)
})

const toolRule = (name: string, scopes: string[]) => ({
  resource_type: 'idmagic_mcp_operation',
  relation: 'invoke',
  scopes,
  tool: {
    name,
    display_name: name,
    impact: { changes: 'none' as const, personal_data: false },
  },
})

//spec:covers REQ-OAUTH2-094: 接続先ごとに四項目の状態と、不足している設定とその修正先を示す。
it('shows per-server check states with guidance linking to where each gap is fixed', async () => {
  await renderWithRouter(
    <AdminAgentAccessPage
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
          access_rules: [toolRule('read', ['read'])],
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
          access_rules: [toolRule('admin', ['admin'])],
        },
      ]}
      stages={{ 'srv-ok': 'use_read', 'srv-gap': null }}
      catalogs={{
        'srv-ok': { tools: [], complete: true, received_at: '2026-11-13T00:00:00Z' },
        'srv-gap': { tools: [], complete: false },
      }}
    />,
  )
  expect(screen.getAllByText('No issues')).toHaveLength(4)
  expect(screen.getAllByText('Missing settings')).toHaveLength(4)
  const serverEdit = '/admin/mcp-resource-servers/srv-gap/edit'
  for (const [guidance, href] of [
    ['The registration is disabled.', serverEdit],
    ['No evaluation client is bound.', serverEdit],
    ["The agent's stage includes no published tool.", '/admin/mcp-resource-servers/srv-gap'],
    [
      'The Agent guardrail denies issuance for this connection.',
      '/admin/agents/agent-1/edit#agent-guardrails',
    ],
    ['No tool catalog has been received.', serverEdit],
  ] as const) {
    expect(screen.getByRole('link', { name: new RegExp(guidance) })).toHaveAttribute('href', href)
  }
  // テナントのデフォルトは管理コンソールに編集画面がないため、管理 API を案内してリンクにしない。
  const tenantGuidance = screen.getByText(/The tenant default guardrail denies issuance/)
  expect(tenantGuidance.textContent).toContain('PUT /api/admin/v1/agent-guardrail-default')
  expect(tenantGuidance.closest('a')).toBeNull()
  expect(screen.getByText(/does not connect to MCP servers or run business tools/)).toBeTruthy()
})
