import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, mock } from 'bun:test'
import { renderWithRouter } from '../../test/renderWithRouter'
import { chooseSelectValue } from '../../test/select'
import type {
  AdminAgent,
  AdminApplication,
  AdminGroup,
  AdminUser,
  McpResourceServer,
  RelationTuple,
} from '../../types'
import { AdminMcpResourceServerDetailPage } from './AdminMcpResourceServerDetailPage'
import { CLAUDE_CODE_METADATA_URL } from './McpAiApplications'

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
  ai_application_ids: [],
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
const claudeCode = {
  id: 'app-claude',
  name: 'Claude Code',
  protocol: { type: 'oidc', client_id: CLAUDE_CODE_METADATA_URL },
} as AdminApplication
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
      applications={[]}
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

  //spec:covers REQ-OAUTH2-119: 割り当て済みの主体を種類と段階で示し、段階の変更と取消をそれぞれ一つの差分で書く
  it('changes and revokes the stage of an assigned subject in one change each', async () => {
    const calls = recordRequests()
    await renderPage({
      tuples: [
        stage('use_read', {}),
        stage('use_all', { subject_type: 'group', subject_id: 'g1', subject_relation: 'member' }),
      ],
    })
    const table = screen.getByRole('table')
    expect(within(table).getByText('Group（エージェントの Group）')).toBeTruthy()
    expect(screen.getByText(/AI アプリには割り当ては要りません/)).toBeTruthy()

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
    expect(screen.getByText(/ほかの割り当てが存在し得ます/)).toBeTruthy()
    expect(screen.getByRole('button', { name: '取り消す' })).toBeDisabled()
  })

  //spec:covers REQ-OAUTH2-119: 追加の候補から割り当て済みの主体を除き、選んだ段階を書く
  it('adds an agent with the chosen stage and hides subjects already assigned', async () => {
    const calls = recordRequests()
    await renderPage({ tuples: [stage('use_read', {})] })
    await chooseSelectValue(screen.getByLabelText('種類'), 'agent')
    fireEvent.mouseDown(screen.getByLabelText('名前'))
    fireEvent.click(await screen.findByRole('option', { name: 'Writer' }))
    await chooseSelectValue(screen.getByLabelText('段階'), 'use_all')
    fireEvent.click(screen.getByRole('button', { name: '割り当てる' }))
    await waitFor(() => expect(calls).toHaveLength(1))
    expect(calls[0]!.body).toEqual({
      writes: [stage('use_all', { subject_type: 'agent', subject_id: 'a1' })],
      deletes: [],
    })
  })

  //spec:covers REQ-OAUTH2-121: プリセットの AI アプリは、同じ URL のアプリケーションがなければ作り、接続先の許可に加え、接続の手順を示す
  it('creates the preset application when missing, allows it and shows the connection command', async () => {
    const calls = recordRequests((call) => {
      if (call.url.endsWith('/api/admin/v1/applications') && call.method === 'POST') {
        return Response.json({ application: claudeCode }, { status: 201 })
      }
      if (call.url.endsWith('/api/admin/v1/mcp-resource-servers/s1')) {
        return Response.json({ ...server, ai_application_ids: ['app-claude'] })
      }
      return undefined
    })
    await renderPage()
    expect(screen.getByText('まだ AI アプリを許可していません。')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: '追加' }))
    await screen.findByText(
      'claude mcp add --transport http team-docs https://idmagic.example/realms/t/mcp/s1',
    )
    expect(calls[0]!.body).toEqual({
      name: 'Claude Code',
      type: 'oidc',
      client_id_metadata_document: CLAUDE_CODE_METADATA_URL,
      // 段階のスコープは登録しなくても許されるので、接続先のスコープが空なら offline_access だけを登録する (REQ-OAUTH2-124)。
      scope: 'offline_access',
    })
    expect(calls[1]).toMatchObject({
      method: 'PATCH',
      body: { ai_application_ids: ['app-claude'] },
    })
  })

  //spec:covers REQ-OAUTH2-121: 同じ URL を許可したアプリケーションがあれば作らずに使い、外してもアプリケーションを消さない
  it('reuses an existing application and removes it without deleting the application', async () => {
    const calls = recordRequests((call) =>
      call.url.endsWith('/api/admin/v1/mcp-resource-servers/s1')
        ? Response.json({
            ...server,
            ai_application_ids: (call.body as { ai_application_ids: string[] }).ai_application_ids,
          })
        : undefined,
    )
    await renderPage({ applications: [claudeCode] })
    fireEvent.click(screen.getByRole('button', { name: '追加' }))
    await screen.findByRole('link', { name: 'Claude Code' })
    fireEvent.click(screen.getByRole('button', { name: '外す' }))
    await screen.findByText('まだ AI アプリを許可していません。')
    expect(calls.map((call) => [call.method, call.body])).toEqual([
      ['PATCH', { ai_application_ids: ['app-claude'] }],
      ['PATCH', { ai_application_ids: [] }],
    ])
  })
})
