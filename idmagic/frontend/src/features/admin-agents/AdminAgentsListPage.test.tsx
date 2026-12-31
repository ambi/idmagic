import type { AgentSummaryResponse } from '../../types'
import { afterEach, describe, it, expect, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { screen, fireEvent, within } from '@testing-library/react'
import { renderWithRouter } from '../../test/renderWithRouter'
import { AdminAgentsPage } from './AdminAgentsListPage'
import { adminAgentsDictionary } from './AdminAgentsPage.i18n'
import { commonDictionary } from '../../lib/i18n/common.i18n'

const t = adminAgentsDictionary.en
const tCommon = commonDictionary.en

const response = (status: number, body: unknown = {}, headers: Record<string, string> = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
  headers: new Headers({
    'Pagination-Total-Items': '0',
    'Pagination-Total-Pages': '0',
    'Pagination-Current-Page': '0',
    'Pagination-Page-Size': '50',
    ...headers,
  }),
})

const agent: AgentSummaryResponse = {
  id: 'agent-1',
  tenant_id: 'tenant-1',
  name: 'invoice-bot',
  kind: 'autonomous',
  owner_user_id: 'user-1',
  status: 'active',
  client_ids: [],
  created_at: '2026-01-01T00:00:00Z',
}

describe('locale', () => {
  afterEach(() => restoreGlobals())

  it('renders the agent list in English by default', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, { agents: [] }))),
    )
    await renderWithRouter(<AdminAgentsPage csrfToken="csrf" agents={[]} nextCursor={null} />)
    expect(
      screen.getByRole('heading', { level: 1, name: adminAgentsDictionary.en.pageTitle }),
    ).toBeInTheDocument()
    expect(screen.getByText(adminAgentsDictionary.en.selectAgentPrompt)).toBeInTheDocument()
  })

  it('renders the agent list in Japanese when explicitly selected', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, { agents: [] }))),
    )
    await renderWithRouter(<AdminAgentsPage csrfToken="csrf" agents={[]} nextCursor={null} />, {
      locale: 'ja',
    })
    expect(
      screen.getByRole('heading', { level: 1, name: adminAgentsDictionary.ja.pageTitle }),
    ).toBeInTheDocument()
  })
})

describe('AdminAgentsPage', () => {
  afterEach(() => restoreGlobals())

  //spec:covers WCAG22-KEYBOARD: 表のエージェントを名前のあるボタンから選択でき、選択状態と詳細が選んだ行に一致する。
  it('selects an agent through a named button in the table', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, { agents: [] }))),
    )
    const other = { ...agent, id: 'agent-2', name: 'report-bot' }
    await renderWithRouter(
      <AdminAgentsPage csrfToken="csrf" agents={[agent, other]} nextCursor={null} />,
    )
    const table = within(screen.getByRole('table'))
    const first = table.getByRole('button', { name: /invoice-bot/ })
    const second = table.getByRole('button', { name: /report-bot/ })
    expect(first).toHaveAttribute('aria-pressed', 'true')
    expect(second).toHaveAttribute('aria-pressed', 'false')

    fireEvent.click(second)

    expect(first).toHaveAttribute('aria-pressed', 'false')
    expect(second).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByRole('button', { name: new RegExp(t.edit) })).toHaveAttribute(
      'href',
      '/admin/agents/agent-2/edit',
    )
  })

  it('links "add agent" to the dedicated create route instead of a modal', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, { agents: [agent] }))),
    )
    await renderWithRouter(<AdminAgentsPage csrfToken="csrf" agents={[agent]} nextCursor={null} />)

    const addLink = screen.getByRole('button', { name: new RegExp(t.addAgent) })
    expect(addLink).toHaveAttribute('href', '/admin/agents/new')
  })

  it('is read-only for credentials: no bind input on the list right pane', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, { agents: [agent] }))),
    )
    await renderWithRouter(<AdminAgentsPage csrfToken="csrf" agents={[agent]} nextCursor={null} />)

    expect(screen.queryByLabelText(t.bindClientIdAria)).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: t.bind })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: new RegExp(t.edit) })).toHaveAttribute(
      'href',
      '/admin/agents/agent-1/edit',
    )
  })

  it('deletes an agent and refreshes the list on success', async () => {
    stubGlobal(
      'fetch',
      mock((url: string, init?: RequestInit) => {
        if (url.includes('/api/admin/v1/agents/agent-1') && init?.method === 'DELETE') {
          return Promise.resolve(response(204))
        }
        if (url.includes('/api/admin/v1/agents')) {
          return Promise.resolve(response(200, { agents: [] }))
        }
        throw new Error(`unexpected fetch ${url}`)
      }),
    )
    await renderWithRouter(<AdminAgentsPage csrfToken="csrf" agents={[agent]} nextCursor={null} />)

    fireEvent.click(screen.getByRole('button', { name: t.deleteAgent }))
    fireEvent.click(screen.getByRole('button', { name: t.confirmDelete }))

    expect(await screen.findByText(t.agentDeletedNotice)).toBeInTheDocument()
    expect(screen.getByText(t.selectAgentPrompt)).toBeInTheDocument()
  })

  it('navigates to the next addressable page without appending rows', async () => {
    const onPage = mock()
    await renderWithRouter(
      <AdminAgentsPage csrfToken="csrf" agents={[agent]} nextCursor="abc" onPage={onPage} />,
    )

    fireEvent.click(screen.getByRole('button', { name: tCommon.nextPage }))

    expect(onPage).toHaveBeenCalledWith('abc')
    expect(screen.getAllByText('invoice-bot').length).toBeGreaterThan(0)
  })
})
