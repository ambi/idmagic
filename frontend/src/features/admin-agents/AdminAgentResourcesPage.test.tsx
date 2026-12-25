import { fireEvent, screen, within } from '@testing-library/react'
import { afterEach, expect, mock, test } from 'bun:test'
import { RELATION_TUPLE_LIST_LIMIT } from '../../api/admin'
import { CLAUDE_CODE_METADATA_URL } from '../../lib/claudeCode'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import type { AdminAgent, McpResourceServer } from '../../types'
import { stageAssignmentsDictionary } from '../mcp-assignments/stageAssignments.i18n'
import { AdminAgentResourcesPage } from './AdminAgentResourcesPage'
import { agentResourcesDictionary } from './agentResources.i18n'

const agent: AdminAgent = {
  id: 'a1',
  tenant_id: 't',
  name: 'Assistant',
  owner_user_id: 'u1',
  kind: 'autonomous',
  status: 'active',
  client_ids: ['auth-client'],
  created_at: '',
}
const server: McpResourceServer = {
  id: 's1',
  tenant_id: 't',
  name: 'Documents',
  resource: 'https://docs.example',
  scopes: ['read', 'write'],
  state: 'active',
  created_at: '',
  updated_at: '',
  hosting: {
    upstream_url: 'https://upstream.example/mcp',
    authentication: 'token_exchange',
    gateway_rules: {
      tools: { read_document: { impact: 'none' }, delete_document: { require_approval: true } },
    },
  },
}
const stageTuple = (relation: string, subjectID = 'a1') => ({
  resource_type: 'idmagic_mcp_operation',
  resource_id: 's1',
  relation,
  subject_type: 'agent',
  subject_id: subjectID,
})

const second: McpResourceServer = { ...server, id: 's2', name: 'Calendar', hosting: undefined }
const disabled: McpResourceServer = { ...second, id: 's3', name: 'Archive', state: 'disabled' }
const t = agentResourcesDictionary.en
const stages = stageAssignmentsDictionary.en

afterEach(() => restoreGlobals())

function captureWrites(status = 200) {
  const bodies: unknown[] = []
  stubGlobal(
    'fetch',
    mock((_url: string, init?: RequestInit) => {
      bodies.push(JSON.parse(String(init?.body)))
      return Promise.resolve({
        ok: status < 300,
        status,
        json: () => Promise.resolve({}),
        headers: new Headers(),
      })
    }),
  )
  return bodies
}

const renderPage = (tuples: ReturnType<typeof stageTuple>[], patch: Partial<AdminAgent> = {}) =>
  renderWithRouter(
    <AdminAgentResourcesPage
      csrfToken="csrf"
      agent={{ ...agent, ...patch }}
      resourceServers={[server, second, disabled]}
      tuples={tuples}
    />,
  )

//spec:covers REQ-IDMANAGEMENT-120: Agent に直接付けた割当だけを、段階とその段階が含むツールとともに示し、両方の割当が要ることを示す
test('shows the direct stage and its tools per MCP server', async () => {
  await renderPage([stageTuple('use_read'), stageTuple('use_all', 'other-agent')])
  const row = screen.getByRole('row', { name: /Documents/ })
  expect(row.textContent).toContain('Read only')
  expect(row.textContent).toContain('read_document')
  // 変更度のないツールは「すべて」にだけ含まれるので、読み取りの段階には出ない。
  expect(row.textContent).not.toContain('delete_document')
  expect(within(row).getByRole('link', { name: 'Documents' }).getAttribute('href')).toEndWith(
    '/admin/mcp-resource-servers/s1',
  )
  expect(screen.getByText(t.help)).toBeInTheDocument()
})

//spec:covers REQ-IDMANAGEMENT-120: 候補は active で未割当の MCP サーバーだけで、追加は選んだ段階を書く
test('assigns an active MCP server that is not assigned yet', async () => {
  const bodies = captureWrites()
  await renderPage([stageTuple('use_read')])
  const input = screen.getByRole('combobox', { name: t.server })
  fireEvent.mouseDown(input)
  expect((await screen.findAllByRole('option')).map((option) => option.textContent)).toEqual([
    'Calendar',
  ])
  fireEvent.click(screen.getByRole('option', { name: 'Calendar' }))
  fireEvent.click(screen.getByRole('button', { name: stages.add }))
  expect(await screen.findByRole('row', { name: /Calendar/ })).toBeInTheDocument()
  expect(bodies).toEqual([
    { writes: [{ ...stageTuple('use_read'), resource_id: 's2' }], deletes: [] },
  ])
})

//spec:covers REQ-IDMANAGEMENT-120: 取り消しは確認の後で割当を消し、失敗したら割当を残して失敗を示す
test.each([200, 500])('revokes an assignment with status %d', async (status) => {
  const bodies = captureWrites(status)
  await renderPage([stageTuple('use_read')])
  fireEvent.click(screen.getByRole('button', { name: stages.revoke }))
  expect(bodies).toEqual([])
  fireEvent.click(
    within(await screen.findByRole('dialog')).getByRole('button', { name: stages.revokeConfirm }),
  )
  if (status === 200) {
    expect(await screen.findByText(t.noAccess)).toBeInTheDocument()
  } else {
    expect(await screen.findByText(stages.revokeFailed)).toBeInTheDocument()
    expect(screen.queryByText(t.noAccess)).toBeNull()
  }
  expect(bodies).toEqual([{ writes: [], deletes: [stageTuple('use_read')] }])
})

//spec:covers REQ-IDMANAGEMENT-120: 取得上限に達した一覧では、ほかの割当が存在し得ることを示し、段階の変更と取り消しを確定させない
test('blocks changes when the assignment list is truncated', async () => {
  await renderPage(
    Array.from({ length: RELATION_TUPLE_LIST_LIMIT }, (_, index) =>
      index === 0
        ? stageTuple('use_read')
        : { ...stageTuple('use_read'), resource_id: `x${index}` },
    ),
  )
  expect(screen.getByText(stages.truncated)).toBeInTheDocument()
  expect(screen.getByRole('button', { name: stages.revoke })).toBeDisabled()
  expect(screen.getByRole('button', { name: stages.change })).toBeDisabled()
})

//spec:covers REQ-IDMANAGEMENT-120: Claude Code のエージェントだけに、割り当てた MCP サーバーへ接続する手順を示す
test('shows the Claude Code command only for the Claude Code agent', async () => {
  const command = 'claude mcp add --transport http documents https://docs.example'
  const { unmount } = await renderPage([stageTuple('use_read')])
  expect(screen.queryByText(command)).toBeNull()
  unmount()
  await renderPage([stageTuple('use_read')], { client_ids: [CLAUDE_CODE_METADATA_URL] })
  expect(screen.getByText(command)).toBeInTheDocument()
})
