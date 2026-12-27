import type { AgentSummaryResponse } from '../../types'
import { fireEvent, screen } from '@testing-library/react'
import { afterEach, expect, it, mock, spyOn } from 'bun:test'
import * as api from '../../api'
import { renderWithRouter } from '../../test/renderWithRouter'
import { AgentAccessMaterials, AgentAccessSection } from './AgentAccessSection'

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

afterEach(() => mock.restore())

//spec:covers REQ-IDMANAGEMENT-106, REQ-OAUTH2-094: 期限切れと撤回、欠落、割当のスコープ、二層のガードレールを許可判定と区別する。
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
          scopes: ['read', 'write'],
          state: 'active',
          access_token_ttl_seconds: 300,
          dpop_bound_access_tokens_required: false,
          created_at: '',
          updated_at: '',
        },
        {
          id: 'self',
          tenant_id: 't',
          name: 'Self-hosted',
          resource: 'https://self.example',
          scopes: [],
          state: 'active',
          access_token_ttl_seconds: 300,
          dpop_bound_access_tokens_required: false,
          created_at: '',
          updated_at: '',
        },
      ]}
      ranges={{ s: ['read'], self: 'all' }}
    />,
  )
  for (const value of [
    'Authentication client is missing',
    'Expired',
    'Revoked',
    'None allowed',
    '60',
  ]) {
    expect(screen.getByText(value)).toBeTruthy()
  }
  // 登録の二つのスコープのうち、割り当てた一つだけを示す。
  const documents = screen.getByRole('link', { name: 'Documents' })
  expect(documents).toHaveAttribute('href', '/admin/mcp-resource-servers/s')
  expect(documents.closest('section')?.querySelector('code')?.textContent).toBe('read')
  expect(screen.getByText(/does not guarantee permission/)).toBeTruthy()
  expect(document.querySelector('form')).toBeNull()
})

//spec:covers REQ-IDMANAGEMENT-106: 空の各材料を区別し、設定のないガードレールは示さない。
it('explains empty materials', async () => {
  await renderWithRouter(
    <AgentAccessMaterials
      agent={agent}
      summary={{ as_of: '2026-11-13T00:00:00Z', clients: [], delegations: [] }}
      guardrails={{}}
      resourceServers={[]}
      ranges={{}}
    />,
  )
  expect(screen.getByText('No authentication clients yet.')).toBeTruthy()
  expect(screen.getByText('No delegation grants.')).toBeTruthy()
  expect(screen.getByText('No MCP servers yet.')).toBeTruthy()
  expect(screen.queryByText('Issuance guardrails')).toBeNull()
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
          access_token_ttl_seconds: 300,
          dpop_bound_access_tokens_required: false,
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
          access_token_ttl_seconds: 300,
          dpop_bound_access_tokens_required: false,
          created_at: '',
          updated_at: '',
        },
        {
          id: 'srv-other',
          tenant_id: 't',
          name: 'Unassigned connection',
          resource: 'https://other.example',
          scopes: [],
          state: 'active',
          access_token_ttl_seconds: 300,
          dpop_bound_access_tokens_required: false,
          created_at: '',
          updated_at: '',
        },
      ]}
      ranges={{ 'srv-ok': 'all', 'srv-gap': 'unknown', 'srv-other': null }}
    />,
  )
  expect(screen.getAllByText('No issues')).toHaveLength(3)
  expect(screen.getAllByText('Missing settings')).toHaveLength(3)
  const serverPage = '/admin/mcp-resource-servers/srv-gap'
  for (const [guidance, href] of [
    ['The registration is disabled.', `${serverPage}/edit`],
    ["assignments couldn't be checked", serverPage],
  ] as const) {
    expect(screen.getByRole('link', { name: new RegExp(guidance) })).toHaveAttribute('href', href)
  }
  // 割当のない MCP サーバーは不足とせず、件数と割当の画面への導線だけを示す。
  expect(screen.queryByText('Unassigned connection')).toBeNull()
  expect(screen.getByText(/not assigned to: 1\./)).toBeTruthy()
  expect(screen.getByRole('link', { name: 'MCP server assignments' })).toHaveAttribute(
    'href',
    '/admin/agents/agent-1/resources',
  )
  // ガードレールは管理コンソールに編集画面がないため、管理 API を案内してリンクにしない。
  for (const [guidance, operation] of [
    [/The agent guardrail denies issuance/, 'PUT /api/admin/v1/agents/agent-1/guardrail-policy'],
    [/The tenant default guardrail denies issuance/, 'PUT /api/admin/v1/agent-guardrail-default'],
  ] as const) {
    const item = screen.getByText(guidance)
    expect(item.textContent).toContain(operation)
    expect(item.closest('a')).toBeNull()
  }
  expect(screen.getByText(/does not connect to the MCP servers/)).toBeTruthy()
})

//spec:covers REQ-IDMANAGEMENT-106: 材料の一部の読み取りが失敗したら、読めた材料も示さずに失敗を示し、再試行で読み直す。
it('shows a failure instead of partial materials and reloads on retry', async () => {
  const summary = spyOn(api, 'getAgentAccessSummary')
    .mockRejectedValueOnce(new Error('unavailable'))
    .mockResolvedValue({ as_of: '2026-11-13T00:00:00Z', clients: [], delegations: [] })
  spyOn(api, 'getAgentGuardrailPolicy').mockResolvedValue({})
  spyOn(api, 'listMcpResourceServers').mockResolvedValue([])
  await renderWithRouter(<AgentAccessSection agent={agent} csrfToken="csrf" />)
  expect(await screen.findByRole('alert')).toHaveTextContent("Couldn't load access information.")
  expect(screen.queryByText('No delegation grants.')).toBeNull()
  fireEvent.click(screen.getByRole('button', { name: 'Retry' }))
  expect(await screen.findByText('No delegation grants.')).toBeTruthy()
  expect(screen.queryByRole('alert')).toBeNull()
  expect(summary).toHaveBeenCalledTimes(2)
})
