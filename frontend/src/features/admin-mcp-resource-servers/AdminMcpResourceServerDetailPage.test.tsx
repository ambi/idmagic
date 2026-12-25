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
  scopes: [],
  state: 'active',
  created_at: '',
  updated_at: '',
  hosting: {
    upstream_url: 'https://upstream.example/mcp',
    authentication: 'token_exchange',
    gateway_rules: {
      tools: { read_documents: { impact: 'none' }, purge_documents: { require_approval: true } },
    },
  },
}
const users = [{ id: 'u1', preferred_username: 'alice', status: 'active' }] as AdminUser[]
const groups = [
  { id: 'g1', name: 'Bots', member_type: 'agent', roles: [], member_count: 0 },
  { id: 'g2', name: 'Editors', member_type: 'user', roles: [], member_count: 0 },
] as unknown as AdminGroup[]
const agents = [{ id: 'a1', name: 'Writer', status: 'active' }] as AdminAgent[]
const stage = (relation: string, subject: Partial<RelationTuple>): RelationTuple => ({
  resource_type: 'idmagic_mcp_operation',
  resource_id: 's1',
  relation,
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
  //spec:covers REQ-OAUTH2-119: 段階ごとに段階のスコープと変更度を示し、マネージド型では規則の変更度から含むツールを示し、変更度のないツールは「すべて」にだけ含める
  it('lists the tier scopes and the tools of each cumulative stage', async () => {
    await renderPage()
    const read = screen.getByText('読み取りだけ', { selector: 'dt' }).parentElement!
    expect(read.textContent).toContain('mcp.read')
    expect(read.textContent).not.toContain('mcp.write')
    expect(read.textContent).toContain('read_documents')
    expect(read.textContent).not.toContain('purge_documents')
    const all = screen.getByText('すべて', { selector: 'dt' }).parentElement!
    expect(all.textContent).toContain('mcp.read mcp.write mcp.destructive')
    expect(all.textContent).toContain('purge_documents （変更度が未登録）')
  })

  //spec:covers REQ-OAUTH2-119: セルフホスト型ではツール名を示さず、規則が Gateway の設定にあることを示す
  it('shows no tool names for a self-hosted gateway', async () => {
    await renderPage({ server: { ...server, hosting: undefined, gateway_hosting: 'self_hosted' } })
    const read = screen.getByText('読み取りだけ', { selector: 'dt' }).parentElement!
    expect(read.textContent).toContain('mcp.read')
    expect(read.textContent).not.toContain('含むツールはありません')
    expect(
      screen.getByText(
        /自分で運用するゲートウェイのツールと変更度はゲートウェイの設定の rules にあります/,
      ),
    ).toBeTruthy()
  })

  //spec:covers REQ-OAUTH2-119: ユーザーと人の Group、Agent とエージェントの Group を二つの一覧に分け、両方の割当が要ることを示す
  it('splits assignments into users and agents and says both are needed', async () => {
    await renderPage({
      tuples: [
        stage('use_read', {}),
        stage('use_read', { subject_type: 'group', subject_id: 'g2', subject_relation: 'member' }),
        stage('use_all', { subject_type: 'agent', subject_id: 'a1' }),
        stage('use_all', { subject_type: 'group', subject_id: 'g1', subject_relation: 'member' }),
        stage('use_read', { subject_type: 'wag_policy', subject_id: 'w1/p1' }),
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

  //spec:covers REQ-OAUTH2-119: 段階の変更と取消をそれぞれ一つの差分で書く
  it('changes and revokes the stage of an assigned subject in one change each', async () => {
    const calls = recordRequests()
    await renderPage({
      tuples: [
        stage('use_read', {}),
        stage('use_all', { subject_type: 'group', subject_id: 'g1', subject_relation: 'member' }),
      ],
    })
    await chooseSelectValue(screen.getByLabelText('段階: alice'), 'use_reversible')
    fireEvent.click(
      within(screen.getByRole('row', { name: /alice/ })).getByRole('button', { name: '変更' }),
    )
    await waitFor(() => expect(calls).toHaveLength(1))
    expect(calls[0]!.body).toEqual({
      writes: [stage('use_reversible', {})],
      deletes: [stage('use_read', {})],
    })

    fireEvent.click(
      within(screen.getByRole('row', { name: /Bots/ })).getByRole('button', { name: '取り消す' }),
    )
    fireEvent.click(await screen.findByRole('button', { name: '割り当てを取り消す' }))
    await waitFor(() => expect(calls).toHaveLength(2))
    expect(calls[1]!.body).toEqual({
      writes: [],
      deletes: [
        stage('use_all', { subject_type: 'group', subject_id: 'g1', subject_relation: 'member' }),
      ],
    })
  })

  //spec:covers REQ-OAUTH2-119: 取得上限に達したら、ほかの割り当てがあり得ることを示し、変更と取消をさせない
  it('disables changes when assignments may be incomplete', async () => {
    await renderPage({ tuples: [stage('use_read', {})], truncated: true })
    expect(within(usersSection()).getByText(/ほかの割り当てが存在し得ます/)).toBeTruthy()
    expect(screen.getByRole('button', { name: '取り消す' })).toBeDisabled()
  })

  //spec:covers REQ-OAUTH2-119: 「使えるエージェント」から Agent を追加し、選んだ段階を書く
  it('adds an agent with the chosen stage', async () => {
    const calls = recordRequests()
    await renderPage()
    const section = within(agentsSection())
    fireEvent.mouseDown(section.getByLabelText('名前'))
    fireEvent.click(await screen.findByRole('option', { name: 'Writer' }))
    await chooseSelectValue(section.getByLabelText('段階'), 'use_all')
    fireEvent.click(section.getByRole('button', { name: '割り当てる' }))
    await waitFor(() => expect(calls).toHaveLength(1))
    expect(calls[0]!.body).toEqual({
      writes: [stage('use_all', { subject_type: 'agent', subject_id: 'a1' })],
      deletes: [],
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
      tuples: [
        stage('use_read', { subject_type: 'group', subject_id: 'g3', subject_relation: 'member' }),
      ],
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
