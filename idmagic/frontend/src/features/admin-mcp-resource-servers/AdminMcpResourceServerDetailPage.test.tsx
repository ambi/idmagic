import type {
  AdminUserResponse,
  AgentSummaryResponse,
  GroupSummaryResponse,
  McpAssignment,
  McpResourceServerResponse,
} from '../../types'
import { screen, within } from '@testing-library/react'
import { expect, it } from 'bun:test'
import { renderWithRouter } from '../../test/renderWithRouter'
import { AdminMcpResourceServerDetailPage } from './AdminMcpResourceServerDetailPage'

const server: McpResourceServerResponse = {
  id: 's1',
  tenant_id: 't',
  name: 'Team Docs',
  resource: 'https://idmagic.example/realms/t/mcp/s1',
  scopes: ['docs.read', 'docs.write'],
  state: 'active',
  access_token_ttl_seconds: 300,
  dpop_bound_access_tokens_required: false,
  created_at: '',
  updated_at: '',
}
const assignment = (
  subject_type: McpAssignment['subject_type'],
  subject_id: string,
  scopes?: string[],
): McpAssignment => ({
  resource_type: 'idmagic_mcp_operation',
  resource_id: 's1',
  relation: 'use',
  subject_type,
  subject_id,
  ...(scopes ? { scopes } : {}),
})

const renderPage = () =>
  renderWithRouter(
    <AdminMcpResourceServerDetailPage
      server={server}
      tuples={[assignment('user', 'u1', ['docs.read']), assignment('agent', 'a1')]}
      truncated={false}
      users={[{ id: 'u1', preferred_username: 'alice' }] as AdminUserResponse[]}
      groups={[] as GroupSummaryResponse[]}
      agents={[{ id: 'a1', name: 'Writer' }] as AgentSummaryResponse[]}
    />,
    { locale: 'ja' },
  )

//spec:covers REQ-OAUTH2-119: 詳細は登録と割当を参照だけで示し、変更は編集と割当の画面へ進ませる
it('shows the registration and the assignments without any input', async () => {
  await renderPage()
  const cells = (name: string) =>
    [...within(screen.getByRole('region', { name })).getAllByRole('row')[1]!.children].map(
      (cell) => cell.textContent,
    )
  expect(cells('使えるユーザー')).toEqual(['ユーザー', 'alice', 'docs.read'])
  expect(cells('使えるエージェント')).toEqual([
    'エージェント',
    'Writer',
    'docs.read docs.write後で登録するスコープも使えます。',
  ])
  const main = screen.getByRole('main')
  expect(main.querySelector('form, input, select')).toBeNull()
  for (const [name, href] of [
    ['割り当てを変更', '/admin/mcp-resource-servers/s1/assignments'],
    ['編集', '/admin/mcp-resource-servers/s1/edit'],
  ] as const) {
    expect(screen.getByRole('button', { name })).toHaveAttribute('href', href)
  }
})

//spec:covers REQ-OAUTH2-119: MCP サーバーの URL と、Claude Code、Codex、VS Code での接続の手順を同列に示す
it('shows the commands of each client', async () => {
  await renderPage()
  const code = [...document.querySelectorAll('code, pre')].map((item) => item.textContent)
  expect(code).toContain(server.resource)
  expect(code).toContain(`claude mcp add --transport http team-docs ${server.resource}`)
  expect(code).toContain(
    `codex mcp add team-docs --url ${server.resource}\ncodex mcp login team-docs`,
  )
  expect(code).toContain(
    `code --add-mcp '{"name":"team-docs","type":"http","url":"${server.resource}"}'`,
  )
})
