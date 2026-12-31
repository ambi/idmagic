import type { AdminAuditEventResponse } from '../../types'
import { chooseSelectValue } from '../../test/select'
import { useState } from 'react'
import { afterEach, describe, it, expect, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { screen, fireEvent, within } from '@testing-library/react'
import { renderWithRouter } from '../../test/renderWithRouter'
import { AdminAuditEventsPage } from './AdminAuditEventsPage'
import { adminAuditEventsDictionary } from './AdminAuditEventsPage.i18n'
import { commonDictionary } from '../../lib/i18n/common.i18n'
import { friendlyEventName } from './eventNames'
import { SystemAuditEventsPage } from './SystemAuditEventsPage'
import type { AdminAuditEventsSearchParams } from '../../api'

const t = adminAuditEventsDictionary.en
const tCommon = commonDictionary.en

const response = (status: number, body: unknown = {}, headers: Record<string, string> = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
  headers: new Headers({
    'Pagination-Total-Items': '0',
    'Pagination-Total-Pages': '0',
    'Pagination-Current-Page': '0',
    'Pagination-Page-Size': '100',
    ...headers,
  }),
})

const event: AdminAuditEventResponse = {
  id: 'evt-1',
  tenant_id: 'tenant-1',
  type: 'UserAuthenticated',
  occurred_at: '2026-01-01T00:00:00Z',
  payload: { foo: 'bar' },
}

const previousEvent: AdminAuditEventResponse = {
  ...event,
  id: 'evt-previous',
  type: 'AuthenticationFailed',
}

function BrowserHistoryHarness() {
  const [routeData, setRouteData] = useState({
    events: [event],
    search: { sub: 'usr_current' } as AdminAuditEventsSearchParams,
  })
  return (
    <>
      <button
        type="button"
        onClick={() => setRouteData({ events: [previousEvent], search: { sub: 'usr_previous' } })}
      >
        Simulate browser back
      </button>
      <AdminAuditEventsPage
        key={JSON.stringify(routeData.search)}
        actorUsername="admin"
        events={routeData.events}
        nextCursor={null}
        search={routeData.search}
      />
    </>
  )
}

function ExportSearchHarness() {
  const [sub, setSub] = useState('alice')
  return (
    <>
      <button type="button" onClick={() => setSub('bob')}>
        Finish search loader
      </button>
      <AdminAuditEventsPage csrfToken="csrf" events={[event]} nextCursor={null} search={{ sub }} />
    </>
  )
}

function PaginationLoaderHarness() {
  const [currentPage, setCurrentPage] = useState(1)
  return (
    <>
      <button type="button" onClick={() => setCurrentPage((page) => (page === 1 ? 2 : 1))}>
        Finish page loader
      </button>
      <AdminAuditEventsPage
        events={currentPage === 1 ? [event] : [previousEvent]}
        pagination={{
          currentPage,
          totalItems: 2,
          totalPages: 2,
          hasFirst: currentPage > 1,
          lastCursor: currentPage === 1 ? 'last' : null,
        }}
        previousCursor={currentPage > 1 ? 'previous' : null}
        nextCursor={currentPage === 1 ? 'next' : null}
        onPage={() => {}}
      />
    </>
  )
}

//spec:covers REQ-AUTHENTICATION-058: 監査イベントのページは、テナントでもシステムでも、IP のデータの提供元へのリンクを示す。
it.each([
  ['tenant', AdminAuditEventsPage],
  ['system', SystemAuditEventsPage],
] as const)('links the provider of the IP data on the %s page', async (_scope, Page) => {
  await renderWithRouter(
    <Page
      events={[event]}
      nextCursor={null}
      ipDataSources={[{ name: 'DB-IP', url: 'https://db-ip.com' }]}
    />,
  )
  expect(screen.getByRole('link', { name: 'DB-IP' })).toHaveAttribute('href', 'https://db-ip.com')
})

//spec:covers WCAG22-KEYBOARD: テナントでもシステムでも、監査イベントを日時と種類を名前に持つボタンから選択でき、選択状態と詳細が選んだ行に一致する。
it.each([
  ['tenant', AdminAuditEventsPage],
  ['system', SystemAuditEventsPage],
] as const)('selects an event through a named button on the %s page', async (_scope, Page) => {
  await renderWithRouter(<Page events={[event, previousEvent]} nextCursor={null} />)
  const table = within(screen.getByRole('table'))
  const nameOf = (type: string) => new RegExp(`2026.*${friendlyEventName(type, 'en')}`)
  const first = table.getByRole('button', { name: nameOf(event.type) })
  const second = table.getByRole('button', { name: nameOf(previousEvent.type) })
  expect(first).toHaveAttribute('aria-pressed', 'true')
  expect(second).toHaveAttribute('aria-pressed', 'false')

  fireEvent.click(second)

  expect(first).toHaveAttribute('aria-pressed', 'false')
  expect(second).toHaveAttribute('aria-pressed', 'true')
  expect(screen.getByText(previousEvent.id)).toBeInTheDocument()
  expect(screen.queryByText(event.id)).not.toBeInTheDocument()
})

describe('locale', () => {
  afterEach(() => restoreGlobals())

  it('keeps the export visible when a search loader finishes after creation', async () => {
    const job = {
      id: 'export-1',
      status: 'queued',
      scope: 'tenant',
      format: 'json',
      requested_by: 'owner',
      created_at: '2026-10-25T00:00:00Z',
      downloadable: false,
    }
    stubGlobal(
      'fetch',
      mock(async () => response(202, job)),
    )
    await renderWithRouter(<ExportSearchHarness />)
    fireEvent.click(screen.getByRole('button', { name: /^Export$/ }))
    await screen.findByText('Queued')
    fireEvent.click(screen.getByRole('button', { name: 'Finish search loader' }))
    expect(screen.getByText('Queued')).toBeTruthy()
    expect(screen.getByDisplayValue('bob')).toBeTruthy()
  })

  it('renders the audit events page in English by default', async () => {
    await renderWithRouter(
      <AdminAuditEventsPage actorUsername="admin" events={[]} nextCursor={null} />,
    )
    expect(
      screen.getByRole('heading', { name: adminAuditEventsDictionary.en.pageTitle }),
    ).toBeInTheDocument()
    expect(
      screen.getByText(adminAuditEventsDictionary.en.noMatchingEventsNotice),
    ).toBeInTheDocument()
  })

  it('renders the audit events page in Japanese when explicitly selected', async () => {
    await renderWithRouter(
      <AdminAuditEventsPage actorUsername="admin" events={[]} nextCursor={null} />,
      { locale: 'ja' },
    )
    expect(
      screen.getByRole('heading', { name: adminAuditEventsDictionary.ja.pageTitle }),
    ).toBeInTheDocument()
  })
})

describe('AdminAuditEventsPage', () => {
  afterEach(() => restoreGlobals())

  //spec:covers REQ-SYSTEM-010: 種別には利用者向けの名前を出し、検索には同じ種別の識別子を渡す。
  it('uses the Japanese audit event name in the results and filter', async () => {
    const onSearch = mock()
    const type = 'WorkloadAttestationRejected'
    const name = 'ワークロードの証明の拒否'
    await renderWithRouter(
      <AdminAuditEventsPage
        events={[{ ...event, type }]}
        nextCursor={null}
        search={{ filter: [`event.type:eq:${type}`] }}
        searchOptions={{ event_types: [type], outcomes: [], actor_types: [], delegation_modes: [] }}
        onSearch={onSearch}
      />,
      { locale: 'ja' },
    )
    const filterValue = screen.getAllByRole('combobox')[1]!
    expect(filterValue).toHaveTextContent(name)
    fireEvent.click(filterValue)
    const option = await screen.findByRole('option', { name })
    fireEvent.pointerDown(option)
    fireEvent.click(option)
    fireEvent.click(screen.getByRole('cell', { name }))
    expect(screen.getByText(name, { selector: 'dd' })).toBeInTheDocument()
    fireEvent.click(
      screen.getByRole('button', { name: adminAuditEventsDictionary.ja.filterAction }),
    )
    expect(onSearch).toHaveBeenCalledWith(
      expect.objectContaining({ filter: [`event.type:eq:${type}`] }),
    )
  })

  //spec:covers REQ-AUDIT-004, REQ-FRONTEND-001: loader の更新後も一覧とページ位置を一致させる。
  it('synchronizes pagination when a route loader finishes without remounting', async () => {
    await renderWithRouter(<PaginationLoaderHarness />)
    expect(screen.getByText('1 / 2')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: tCommon.firstPage })).toBeDisabled()
    expect(screen.getByRole('button', { name: tCommon.lastPage })).toBeEnabled()

    fireEvent.click(screen.getByRole('button', { name: 'Finish page loader' }))
    expect(screen.getAllByText(friendlyEventName(previousEvent.type, 'en')).length).toBeGreaterThan(
      0,
    )
    expect(screen.getByText('2 / 2')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: tCommon.firstPage })).toBeEnabled()
    expect(screen.getByRole('button', { name: tCommon.previousPage })).toBeEnabled()
    expect(screen.getByRole('button', { name: tCommon.nextPage })).toBeDisabled()
    expect(screen.getByRole('button', { name: tCommon.lastPage })).toBeDisabled()

    fireEvent.click(screen.getByRole('button', { name: 'Finish page loader' }))
    expect(screen.getByText('1 / 2')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: tCommon.firstPage })).toBeDisabled()
    expect(screen.getByRole('button', { name: tCommon.previousPage })).toBeDisabled()
    expect(screen.getByRole('button', { name: tCommon.nextPage })).toBeEnabled()
    expect(screen.getByRole('button', { name: tCommon.lastPage })).toBeEnabled()
  })

  it('shows an empty state when a filtered query returns no events', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, { events: [] }))),
    )
    await renderWithRouter(
      <AdminAuditEventsPage actorUsername="admin" events={[event]} nextCursor={null} />,
    )

    fireEvent.click(screen.getByRole('button', { name: t.filterAction }))

    expect(await screen.findByText(t.noMatchingEventsNotice)).toBeInTheDocument()
    expect(screen.getByText(t.selectEventPrompt)).toBeInTheDocument()
  })

  // 壊れた本文を空のオブジェクトに置き換える実装では、絞り込みは「該当なし」と表示し、
  // 取得に失敗したことを隠す。該当なしの表示が出ないことと直前の一覧が残ることを両方見る。
  //
  //spec:covers REQ-SYSTEM-031: JSON として読めない本文の成功応答を、取得の失敗として表示し、空の結果として描画しない。
  it('shows a failure instead of an empty result when a successful response body is not JSON', async () => {
    stubGlobal(
      'fetch',
      mock(() =>
        Promise.resolve({
          ...response(200),
          json: mock().mockRejectedValue(new SyntaxError('Unexpected token < in JSON')),
        }),
      ),
    )
    await renderWithRouter(
      <AdminAuditEventsPage actorUsername="admin" events={[event]} nextCursor={null} />,
    )

    fireEvent.click(screen.getByRole('button', { name: t.filterAction }))

    expect(await screen.findByText(tCommon.networkError)).toBeInTheDocument()
    expect(screen.queryByText(t.noMatchingEventsNotice)).not.toBeInTheDocument()
    expect(screen.getAllByText(friendlyEventName(event.type, 'en')).length).toBeGreaterThan(0)
  })

  it('shows an error when querying audit events fails', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(500, { message: 'Could not fetch audit events.' }))),
    )
    await renderWithRouter(
      <AdminAuditEventsPage actorUsername="admin" events={[event]} nextCursor={null} />,
    )

    fireEvent.click(screen.getByRole('button', { name: t.filterAction }))

    expect(await screen.findByText('Could not fetch audit events.')).toBeInTheDocument()
    expect(screen.getAllByText(friendlyEventName(event.type, 'en')).length).toBeGreaterThan(0)
  })

  it('initializes the search conditions from the search prop (URL query init)', async () => {
    await renderWithRouter(
      <AdminAuditEventsPage
        actorUsername="admin"
        events={[event]}
        nextCursor={null}
        search={{ category: 'authentication', sub: 'usr_from_url' }}
      />,
    )

    // category / sub は他の条件と同じ1つの検索条件一覧の行として表示される。
    expect(screen.getByDisplayValue('usr_from_url')).toBeInTheDocument()
    expect(screen.getAllByRole('combobox')[1]).toHaveTextContent(t.authenticationAllOption)
  })

  it('restores search conditions and loader results when browser history changes the URL', async () => {
    await renderWithRouter(<BrowserHistoryHarness />)

    expect(screen.getByDisplayValue('usr_current')).toBeInTheDocument()
    expect(screen.getAllByText(friendlyEventName(event.type, 'en')).length).toBeGreaterThan(0)

    fireEvent.click(screen.getByRole('button', { name: 'Simulate browser back' }))

    expect(await screen.findByDisplayValue('usr_previous')).toBeInTheDocument()
    expect(screen.queryByDisplayValue('usr_current')).not.toBeInTheDocument()
    expect(screen.getAllByText(friendlyEventName(previousEvent.type, 'en')).length).toBeGreaterThan(
      0,
    )
    expect(screen.queryByText(event.type)).not.toBeInTheDocument()
  })

  it('calls onSearch with the built query on submit (URL update on search execution)', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, { events: [] }))),
    )
    const onSearch = mock()
    await renderWithRouter(
      <AdminAuditEventsPage
        actorUsername="admin"
        events={[event]}
        nextCursor={null}
        onSearch={onSearch}
      />,
    )

    // 既定行の種類を「ユーザー ID (操作者)」に切り替えてから値を入力する。
    const fieldTypeSelect = screen.getAllByRole('combobox')[0] as HTMLSelectElement
    await chooseSelectValue(fieldTypeSelect, 'quick.actor_id')
    fireEvent.change(screen.getByPlaceholderText(t.actorUserIdFieldPlaceholder), {
      target: { value: 'usr_submitted' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.filterAction }))

    expect(onSearch).toHaveBeenCalledWith(expect.objectContaining({ sub: 'usr_submitted' }))
    await screen.findByText(t.noMatchingEventsNotice)
  })

  it('resolves username via the actor username condition (username query param)', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, { events: [] }))),
    )
    const onSearch = mock()
    await renderWithRouter(
      <AdminAuditEventsPage
        actorUsername="admin"
        events={[event]}
        nextCursor={null}
        onSearch={onSearch}
      />,
    )

    const fieldTypeSelect = screen.getAllByRole('combobox')[0] as HTMLSelectElement
    await chooseSelectValue(fieldTypeSelect, 'quick.username')
    fireEvent.change(screen.getByPlaceholderText(t.actorUsernameFieldPlaceholder), {
      target: { value: 'alice' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.filterAction }))

    expect(onSearch).toHaveBeenCalledWith(expect.objectContaining({ username: 'alice' }))
    await screen.findByText(t.noMatchingEventsNotice)
  })

  it('builds a delegation filter from the agent axes (REQ-AUDIT-005)', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, { events: [] }))),
    )
    const onSearch = mock()
    await renderWithRouter(
      <AdminAuditEventsPage
        actorUsername="admin"
        events={[event]}
        nextCursor={null}
        onSearch={onSearch}
      />,
    )

    const fieldTypeSelect = screen.getAllByRole('combobox')[0] as HTMLSelectElement
    await chooseSelectValue(fieldTypeSelect, 'agent.id')
    fireEvent.change(screen.getByPlaceholderText(t.filterFieldAgentIdPlaceholder), {
      target: { value: 'agt_1' },
    })
    // 委譲の軸を選ぶと、過去のイベントには付かないことを注記する。
    expect(screen.getByText(t.delegationAxesHint)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: t.filterAction }))

    expect(onSearch).toHaveBeenCalledWith(
      expect.objectContaining({ filter: ['agent.id:eq:agt_1'] }),
    )
    await screen.findByText(t.noMatchingEventsNotice)
  })

  it('expands the delegation chain and filters by a participant (REQ-AUDIT-006)', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, { events: [] }))),
    )
    const onSearch = mock()
    const exchanged: AdminAuditEventResponse = {
      id: 'evt-exchanged',
      tenant_id: 'tenant-1',
      type: 'TokenExchanged',
      occurred_at: '2026-01-01T00:00:00Z',
      payload: {
        actorChain: ['app-b', 'app-a', 'usr_alice'],
        delegationDepth: 2,
        delegationMode: 'on_behalf_of',
        agentId: 'agt_1',
      },
    }
    await renderWithRouter(
      <AdminAuditEventsPage
        actorUsername="admin"
        events={[exchanged]}
        nextCursor={null}
        onSearch={onSearch}
      />,
    )

    expect(screen.getByText(t.delegationChainHeading)).toBeInTheDocument()
    expect(screen.getByText(t.delegationModeOnBehalfOfOption)).toBeInTheDocument()
    // チェーンの中間にいる参加者から、その参加者を含むイベントを引き直せる。
    fireEvent.click(screen.getByRole('button', { name: `${t.delegationChainSearchAria}: app-a` }))
    fireEvent.click(screen.getByRole('button', { name: t.filterAction }))

    expect(onSearch).toHaveBeenCalledWith(
      expect.objectContaining({ filter: ['delegation.actor:eq:app-a'] }),
    )
    await screen.findByText(t.noMatchingEventsNotice)
  })

  it('shows no delegation chain for an event that has none', async () => {
    await renderWithRouter(
      <AdminAuditEventsPage actorUsername="admin" events={[event]} nextCursor={null} />,
    )

    expect(screen.queryByText(t.delegationChainHeading)).not.toBeInTheDocument()
  })

  it('navigates to the next addressable page without appending rows', async () => {
    const onPage = mock()
    await renderWithRouter(
      <AdminAuditEventsPage
        actorUsername="admin"
        events={[event]}
        nextCursor="abc"
        search={{ sub: 'usr_current' }}
        onPage={onPage}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: tCommon.nextPage }))

    expect(onPage).toHaveBeenCalledWith('abc')
    expect(await screen.findAllByText(friendlyEventName(event.type, 'en'))).not.toHaveLength(0)
  })
})
