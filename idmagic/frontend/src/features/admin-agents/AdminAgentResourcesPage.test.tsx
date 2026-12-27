import type { AgentSummaryResponse, McpAssignment, McpResourceServerResponse } from '../../types'
import { fireEvent, screen, within } from '@testing-library/react'
import { afterEach, expect, mock, test } from 'bun:test'
import { RELATION_TUPLE_LIST_LIMIT } from '../../api/admin'
import { MCP_CLIENTS } from '../../lib/mcpClients'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import { mcpAssignmentsDictionary } from '../mcp-assignments/mcpAssignments.i18n'
import { AdminAgentResourcesPage } from './AdminAgentResourcesPage'
import { agentResourcesDictionary } from './agentResources.i18n'

const agent: AgentSummaryResponse = {
  id: 'a1',
  tenant_id: 't',
  name: 'Assistant',
  owner_user_id: 'u1',
  kind: 'autonomous',
  status: 'active',
  client_ids: ['auth-client'],
  created_at: '',
}
const server: McpResourceServerResponse = {
  id: 's1',
  tenant_id: 't',
  name: 'Documents',
  resource: 'https://docs.example',
  scopes: ['read', 'write'],
  state: 'active',
  access_token_ttl_seconds: 300,
  dpop_bound_access_tokens_required: false,
  created_at: '',
  updated_at: '',
}
const assignment = (subjectID = 'a1', scopes?: string[]): McpAssignment => ({
  resource_type: 'idmagic_mcp_operation',
  resource_id: 's1',
  relation: 'use',
  subject_type: 'agent',
  subject_id: subjectID,
  ...(scopes ? { scopes } : {}),
})

const second: McpResourceServerResponse = { ...server, id: 's2', name: 'Calendar' }
const disabled: McpResourceServerResponse = {
  ...second,
  id: 's3',
  name: 'Archive',
  state: 'disabled',
  access_token_ttl_seconds: 300,
  dpop_bound_access_tokens_required: false,
}
const t = agentResourcesDictionary.en
const labels = mcpAssignmentsDictionary.en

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

const renderPage = (
  tuples: ReturnType<typeof assignment>[],
  patch: Partial<AgentSummaryResponse> = {},
) =>
  renderWithRouter(
    <AdminAgentResourcesPage
      csrfToken="csrf"
      agent={{ ...agent, ...patch }}
      resourceServers={[server, second, disabled]}
      tuples={tuples}
    />,
  )

//spec:covers REQ-IDMANAGEMENT-120: Agent に直接付けた割当だけを、許すスコープとともに示し、両方の割当が要ることを示す
test('shows the direct assignment and its scopes per MCP server', async () => {
  await renderPage([assignment('a1', ['read']), assignment('other-agent')])
  const row = screen.getByRole('row', { name: /Documents/ })
  expect(within(row).getByRole('checkbox', { name: 'read' })).toBeChecked()
  expect(within(row).getByRole('checkbox', { name: 'write' })).not.toBeChecked()
  expect(within(row).getByRole('link', { name: 'Documents' }).getAttribute('href')).toEndWith(
    '/admin/mcp-resource-servers/s1',
  )
  expect(screen.getByText(t.help)).toBeInTheDocument()
})

//spec:covers REQ-IDMANAGEMENT-120: 候補は active で未割当の MCP サーバーだけで、追加は選んだスコープを書く
test('assigns an active MCP server that is not assigned yet', async () => {
  const bodies = captureWrites()
  await renderPage([assignment()])
  const input = screen.getByRole('combobox', { name: t.server })
  fireEvent.mouseDown(input)
  expect((await screen.findAllByRole('option')).map((option) => option.textContent)).toEqual([
    'Calendar',
  ])
  fireEvent.click(screen.getByRole('option', { name: 'Calendar' }))
  expect(screen.getByRole('button', { name: labels.add })).toBeDisabled()
  fireEvent.click(
    within(screen.getByRole('group', { name: labels.scopes })).getByRole('checkbox', {
      name: 'read',
    }),
  )
  fireEvent.click(screen.getByRole('button', { name: labels.add }))
  expect(await screen.findByRole('row', { name: /Calendar/ })).toBeInTheDocument()
  expect(bodies).toEqual([{ writes: [{ ...assignment('a1', ['read']), resource_id: 's2' }] }])
})

//spec:covers REQ-IDMANAGEMENT-120: 取り消しは確認の後で割当を消し、失敗したら割当を残して失敗を示す
test.each([200, 500])('revokes an assignment with status %d', async (status) => {
  const bodies = captureWrites(status)
  await renderPage([assignment()])
  fireEvent.click(screen.getByRole('button', { name: labels.revoke }))
  expect(bodies).toEqual([])
  fireEvent.click(
    within(await screen.findByRole('dialog')).getByRole('button', { name: labels.revokeConfirm }),
  )
  if (status === 200) {
    expect(await screen.findByText(t.noAccess)).toBeInTheDocument()
  } else {
    expect(await screen.findByText(labels.revokeFailed)).toBeInTheDocument()
    expect(screen.queryByText(t.noAccess)).toBeNull()
  }
  expect(bodies).toEqual([{ deletes: [assignment()] }])
})

//spec:covers REQ-IDMANAGEMENT-120: 取得上限に達した一覧では、ほかの割当が存在し得ることを示し、スコープの変更と取り消しを確定させない
test('blocks changes when the assignment list is truncated', async () => {
  await renderPage(
    Array.from({ length: RELATION_TUPLE_LIST_LIMIT }, (_, index) =>
      index === 0 ? assignment() : { ...assignment(), resource_id: `x${index}` },
    ),
  )
  expect(screen.getByText(labels.truncated)).toBeInTheDocument()
  expect(screen.getByRole('button', { name: labels.revoke })).toBeDisabled()
  expect(screen.getByRole('button', { name: labels.change })).toBeDisabled()
})

//spec:covers REQ-IDMANAGEMENT-120: メタデータ文書の URL から分かる製品のエージェントにだけ、その製品の接続の手順を示す
test('shows only the commands of the product that the agent is', async () => {
  const commands = () =>
    MCP_CLIENTS.filter((client) =>
      document.body.textContent?.includes(client.commands(server)[0]!),
    ).map((client) => client.name)
  const { unmount } = await renderPage([assignment()])
  expect(commands()).toEqual([])
  unmount()
  for (const client of MCP_CLIENTS) {
    const page = await renderPage([assignment()], { client_ids: [client.metadataURL] })
    expect(commands()).toEqual([client.name])
    page.unmount()
  }
})
