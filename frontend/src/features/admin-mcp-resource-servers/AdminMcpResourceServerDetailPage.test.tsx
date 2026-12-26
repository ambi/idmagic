import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, mock } from 'bun:test'
import { renderWithRouter } from '../../test/renderWithRouter'
import { chooseSelectValue } from '../../test/select'
import type {
  AdminAgent,
  AdminGroup,
  AdminUser,
  McpResourceServer,
  RelationTuple,
} from '../../types'
import { AdminMcpResourceServerDetailPage } from './AdminMcpResourceServerDetailPage'

const originalFetch = globalThis.fetch
afterEach(() => {
  globalThis.fetch = originalFetch
})

const server: McpResourceServer = {
  id: 's1',
  tenant_id: 't',
  name: 'Team Docs',
  resource: 'https://idmagic.example/realms/t/mcp/s1',
  scopes: ['docs.read', 'docs.write'],
  state: 'active',
  created_at: '',
  updated_at: '',
  hosting: {
    upstream_url: 'https://upstream.example/mcp',
    authentication: 'token_exchange',
  },
}
const users = [{ id: 'u1', preferred_username: 'alice', status: 'active' }] as AdminUser[]
const groups = [
  { id: 'g1', name: 'Bots', member_type: 'agent', roles: [], member_count: 0 },
  { id: 'g2', name: 'Editors', member_type: 'user', roles: [], member_count: 0 },
] as unknown as AdminGroup[]
const agents = [
  { id: 'a1', name: 'Writer', status: 'active' },
  { id: 'a2', name: 'Reviewer', status: 'active' },
] as AdminAgent[]
const assignment = (subject: Partial<RelationTuple> = {}): RelationTuple => ({
  resource_type: 'idmagic_mcp_operation',
  resource_id: 's1',
  relation: 'use',
  subject_type: 'user',
  subject_id: 'u1',
  ...subject,
})

type Call = { url: string; method: string; body?: unknown }

function recordRequests(answer: (call: Call) => Response | undefined = () => undefined) {
  const calls: Call[] = []
  globalThis.fetch = mock(async (input: RequestInfo | URL, init?: RequestInit) => {
    const call = {
      url: String(input),
      method: init?.method ?? 'GET',
      body: init?.body ? JSON.parse(String(init.body)) : undefined,
    }
    calls.push(call)
    return answer(call) ?? Response.json({ written_count: 1, deleted_count: 1, consistency: 'c' })
  }) as unknown as typeof fetch
  return calls
}

async function renderPage(
  overrides: Partial<Parameters<typeof AdminMcpResourceServerDetailPage>[0]> = {},
) {
  await renderWithRouter(
    <AdminMcpResourceServerDetailPage
      csrfToken="csrf"
      server={server}
      tuples={[]}
      truncated={false}
      users={users}
      groups={groups}
      agents={agents}
      wagProviders={[]}
      {...overrides}
    />,
    { locale: 'ja' },
  )
}

const usersSection = () => screen.getByRole('region', { name: '使えるユーザー' })
const agentsSection = () => screen.getByRole('region', { name: '使えるエージェント' })

describe('AdminMcpResourceServerDetailPage', () => {
  //spec:covers REQ-OAUTH2-119: ユーザーと人の Group、Agent とエージェントの Group を二つの一覧に分け、両方の割当が要ることを示す
  it('splits assignments into users and agents and says both are needed', async () => {
    await renderPage({
      tuples: [
        assignment(),
        assignment({ subject_type: 'group', subject_id: 'g2', subject_relation: 'member' }),
        assignment({ subject_type: 'agent', subject_id: 'a1' }),
        assignment({ subject_type: 'group', subject_id: 'g1', subject_relation: 'member' }),
        assignment({ subject_type: 'wag_policy', subject_id: 'w1/p1' }),
      ],
    })
    const rows = (region: HTMLElement) =>
      within(region)
        .getAllByRole('row')
        .slice(1)
        .map((row) => [...row.querySelectorAll('td')].slice(0, 2).map((cell) => cell.textContent))
    expect(rows(usersSection())).toEqual([
      ['ユーザー', 'alice'],
      ['グループ', 'Editors'],
    ])
    expect(rows(agentsSection())).toEqual([
      ['エージェント', 'Writer'],
      ['エージェントのグループ', 'Bots'],
      ['WAG の発行ポリシー', 'w1/p1'],
    ])
    expect(
      within(agentsSection()).getByText(/ユーザーとエージェントの両方の割り当てが要り/),
    ).toBeTruthy()
  })

  //spec:covers REQ-OAUTH2-119: 範囲を「すべて」から選んだスコープへ変え、取り消しとともに、それぞれ一つの差分で書く
  it('narrows and revokes the assignment of a subject in one change each', async () => {
    const calls = recordRequests()
    const bots = { subject_type: 'group', subject_id: 'g1', subject_relation: 'member' } as const
    await renderPage({ tuples: [assignment(), assignment(bots)] })
    const row = within(screen.getByRole('row', { name: /alice/ }))
    expect(row.getByRole('button', { name: '変更' })).toBeDisabled()
    await chooseSelectValue(screen.getByLabelText('範囲: alice'), 'selected')
    expect(row.getByText('スコープを一つ以上選んでください。')).toBeTruthy()
    expect(row.getByRole('button', { name: '変更' })).toBeDisabled()
    fireEvent.click(row.getByRole('checkbox', { name: 'docs.read' }))
    fireEvent.click(row.getByRole('button', { name: '変更' }))
    await waitFor(() => expect(calls).toHaveLength(1))
    expect(calls[0]!.body).toEqual({ writes: [assignment({ scopes: ['docs.read'] })] })

    fireEvent.click(
      within(screen.getByRole('row', { name: /Bots/ })).getByRole('button', { name: '取り消す' }),
    )
    fireEvent.click(await screen.findByRole('button', { name: '割り当てを取り消す' }))
    await waitFor(() => expect(calls).toHaveLength(2))
    expect(calls[1]!.body).toEqual({ deletes: [assignment(bots)] })
  })

  //spec:covers REQ-OAUTH2-119: 登録から消えたスコープを示し、変更ではそのスコープを書かない
  it('shows the assigned scopes that are no longer registered', async () => {
    const calls = recordRequests()
    await renderPage({ tuples: [assignment({ scopes: ['docs.read', 'docs.old'] })] })
    expect(screen.getByText('登録にないスコープ（トークンに載りません）：docs.old')).toBeTruthy()
    const row = within(screen.getByRole('row', { name: /alice/ }))
    fireEvent.click(row.getByRole('checkbox', { name: 'docs.write' }))
    fireEvent.click(row.getByRole('button', { name: '変更' }))
    await waitFor(() => expect(calls).toHaveLength(1))
    expect(calls[0]!.body).toEqual({
      writes: [assignment({ scopes: ['docs.read', 'docs.write'] })],
    })
  })

  //spec:covers REQ-OAUTH2-119: 登録にスコープがなければ範囲の欄を示さず、「すべて」で割り当てる
  it('offers no range when the server has no scopes', async () => {
    const calls = recordRequests()
    await renderPage({ server: { ...server, scopes: [] }, tuples: [assignment()] })
    expect(screen.queryByLabelText('範囲: alice')).toBeNull()
    const section = within(agentsSection())
    fireEvent.mouseDown(section.getByLabelText('名前'))
    fireEvent.click(await screen.findByRole('option', { name: 'Writer' }))
    expect(section.queryByLabelText('範囲')).toBeNull()
    fireEvent.click(section.getByRole('button', { name: '割り当てる' }))
    await waitFor(() => expect(calls).toHaveLength(1))
    expect(calls[0]!.body).toEqual({
      writes: [assignment({ subject_type: 'agent', subject_id: 'a1' })],
    })
  })

  //spec:covers REQ-OAUTH2-119: 書き込みに失敗したら、選んだ範囲を残して失敗を示す
  it('keeps the chosen range when the change fails', async () => {
    recordRequests(() => Response.json({}, { status: 500 }))
    await renderPage({ tuples: [assignment()] })
    await chooseSelectValue(screen.getByLabelText('範囲: alice'), 'selected')
    const row = within(screen.getByRole('row', { name: /alice/ }))
    fireEvent.click(row.getByRole('checkbox', { name: 'docs.write' }))
    fireEvent.click(row.getByRole('button', { name: '変更' }))
    expect(await screen.findByText(/割り当てられませんでした/)).toBeTruthy()
    expect(row.getByRole('checkbox', { name: 'docs.write' })).toBeChecked()
  })

  //spec:covers REQ-OAUTH2-119: 取得上限に達したら、ほかの割り当てがあり得ることを示し、変更と取消をさせない
  it('disables changes when assignments may be incomplete', async () => {
    await renderPage({ tuples: [assignment()], truncated: true })
    expect(within(usersSection()).getByText(/ほかの割り当てが存在し得ます/)).toBeTruthy()
    expect(screen.getByRole('button', { name: '取り消す' })).toBeDisabled()
  })

  //spec:covers REQ-OAUTH2-119: 「使えるエージェント」から Agent を追加し、選んだスコープを書く
  it('adds an agent with the chosen scopes', async () => {
    const calls = recordRequests()
    await renderPage()
    const section = within(agentsSection())
    fireEvent.mouseDown(section.getByLabelText('名前'))
    fireEvent.click(await screen.findByRole('option', { name: 'Writer' }))
    await chooseSelectValue(section.getByLabelText('範囲'), 'selected')
    expect(section.getByRole('button', { name: '割り当てる' })).toBeDisabled()
    fireEvent.click(section.getByRole('checkbox', { name: 'docs.write' }))
    // 対象を選び直しても、選んだスコープを「すべて」へ戻さない。
    fireEvent.mouseDown(section.getByLabelText('名前'))
    fireEvent.click(await screen.findByRole('option', { name: 'Reviewer' }))
    expect(section.getByRole('checkbox', { name: 'docs.write' })).toBeChecked()
    fireEvent.click(section.getByRole('button', { name: '割り当てる' }))
    await waitFor(() => expect(calls).toHaveLength(1))
    expect(calls[0]!.body).toEqual({
      writes: [assignment({ subject_type: 'agent', subject_id: 'a2', scopes: ['docs.write'] })],
    })
  })

  //spec:covers REQ-OAUTH2-119: Group の候補は、追加する一覧の種別だけにし、割り当て済みのものを除く
  it('offers only groups of the kind that the list holds', async () => {
    recordRequests((call) =>
      call.url.includes('/api/admin/v1/groups')
        ? Response.json({
            groups: [...groups, { ...groups[1]!, id: 'g3', name: 'Assigned editors' }],
          })
        : undefined,
    )
    await renderPage({
      tuples: [assignment({ subject_type: 'group', subject_id: 'g3', subject_relation: 'member' })],
    })
    const section = within(usersSection())
    await chooseSelectValue(section.getByLabelText('種類'), 'group')
    fireEvent.mouseDown(section.getByLabelText('名前'))
    await screen.findByRole('option', { name: 'Editors' })
    expect(screen.queryByRole('option', { name: 'Bots' })).toBeNull()
    expect(screen.queryByRole('option', { name: 'Assigned editors' })).toBeNull()
  })

  //spec:covers REQ-OAUTH2-119: MCP サーバーの URL と、Claude Code での接続の手順を示す
  it('shows the Claude Code command for the server', async () => {
    await renderPage()
    expect(
      screen.getByText(
        'claude mcp add --transport http team-docs https://idmagic.example/realms/t/mcp/s1',
      ),
    ).toBeTruthy()
  })
})
