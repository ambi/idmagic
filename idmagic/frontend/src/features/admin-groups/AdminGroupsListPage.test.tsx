import type { GroupSummaryResponse } from '../../types'
import { afterEach, describe, it, expect, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { screen, fireEvent, within } from '@testing-library/react'
import { renderWithRouter } from '../../test/renderWithRouter'
import { AdminGroupsPage } from './AdminGroupsListPage'
import { adminGroupsDictionary } from './AdminGroupsPage.i18n'
import { commonDictionary } from '../../lib/i18n/common.i18n'

const t = adminGroupsDictionary.en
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

const group: GroupSummaryResponse = {
  id: 'group-1',
  member_type: 'user',
  membership_type: 'manual',
  tenant_id: 'tenant-1',
  name: 'Engineering',
  description: 'Engineering team',
  roles: ['support'],
  member_count: 0,
  created_at: '2026-01-01T00:00:00Z',
}

describe('locale', () => {
  afterEach(() => restoreGlobals())

  it('renders the group list in English by default', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, { groups: [] }))),
    )
    await renderWithRouter(<AdminGroupsPage csrfToken="csrf" groups={[]} nextCursor={null} />)
    expect(
      screen.getByRole('heading', { name: adminGroupsDictionary.en.pageTitle }),
    ).toBeInTheDocument()
    expect(screen.getByText(adminGroupsDictionary.en.selectGroupPrompt)).toBeInTheDocument()
  })

  it('renders the group list in Japanese when explicitly selected', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, { groups: [] }))),
    )
    await renderWithRouter(<AdminGroupsPage csrfToken="csrf" groups={[]} nextCursor={null} />, {
      locale: 'ja',
    })
    expect(
      screen.getByRole('heading', { name: adminGroupsDictionary.ja.pageTitle }),
    ).toBeInTheDocument()
  })
})

describe('AdminGroupsPage', () => {
  afterEach(() => restoreGlobals())

  //spec:covers WCAG22-KEYBOARD: 表のグループを名前のあるボタンから選択でき、選択状態と詳細が選んだ行に一致する。
  it('selects a group through a named button in the table', async () => {
    const other = { ...group, id: 'group-2', name: 'Support', description: 'Support team' }
    stubGlobal(
      'fetch',
      mock((url: string) => {
        if (url.includes('/members')) return Promise.resolve(response(200, { members: [] }))
        if (url.includes('/api/admin/v1/groups/group-2')) {
          return Promise.resolve(response(200, { group: other, members: [] }))
        }
        if (url.includes('/api/admin/v1/groups/group-1')) {
          return Promise.resolve(response(200, { group, members: [] }))
        }
        return Promise.resolve(response(200, { users: [] }))
      }),
    )
    await renderWithRouter(
      <AdminGroupsPage csrfToken="csrf" groups={[group, other]} nextCursor={null} />,
    )
    const table = within(screen.getByRole('table'))
    const first = table.getByRole('button', { name: /Engineering/ })
    const second = table.getByRole('button', { name: /Support/ })
    expect(first).toHaveAttribute('aria-pressed', 'true')
    expect(second).toHaveAttribute('aria-pressed', 'false')

    fireEvent.click(second)

    expect(first).toHaveAttribute('aria-pressed', 'false')
    expect(second).toHaveAttribute('aria-pressed', 'true')
    expect(await screen.findByRole('heading', { name: 'Support' })).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Engineering' })).not.toBeInTheDocument()
  })

  it('deletes a group and refreshes the list on success', async () => {
    stubGlobal(
      'fetch',
      mock((url: string, init?: RequestInit) => {
        if (url.includes('/api/admin/v1/groups/group-1/members')) {
          return Promise.resolve(response(200, { members: [] }))
        }
        if (url.includes('/api/admin/v1/groups/group-1') && init?.method === 'DELETE') {
          return Promise.resolve(response(204))
        }
        if (url.includes('/api/admin/v1/groups/group-1')) {
          return Promise.resolve(response(200, { group, members: [] }))
        }
        if (url.includes('/api/admin/v1/users')) {
          return Promise.resolve(response(200, { users: [] }))
        }
        if (url.includes('/api/admin/v1/groups')) {
          return Promise.resolve(response(200, { groups: [] }))
        }
        throw new Error(`unexpected fetch ${url}`)
      }),
    )
    await renderWithRouter(<AdminGroupsPage csrfToken="csrf" groups={[group]} nextCursor={null} />)

    fireEvent.click(await screen.findByRole('button', { name: t.deleteGroup }))
    fireEvent.click(screen.getByRole('button', { name: t.confirmDelete }))

    expect(await screen.findByText(t.groupDeletedNotice)).toBeInTheDocument()
    expect(screen.getByText(t.selectGroupPrompt)).toBeInTheDocument()
  })

  it('shows an error when deleting a group fails', async () => {
    stubGlobal(
      'fetch',
      mock((url: string, init?: RequestInit) => {
        if (url.includes('/api/admin/v1/groups/group-1') && init?.method === 'DELETE') {
          return Promise.resolve(response(409, { message: 'Could not delete the group.' }))
        }
        if (url.includes('/api/admin/v1/groups/group-1')) {
          return Promise.resolve(response(200, { group, members: [] }))
        }
        if (url.includes('/api/admin/v1/users')) {
          return Promise.resolve(response(200, { users: [] }))
        }
        throw new Error(`unexpected fetch ${url}`)
      }),
    )
    await renderWithRouter(<AdminGroupsPage csrfToken="csrf" groups={[group]} nextCursor={null} />)

    fireEvent.click(await screen.findByRole('button', { name: t.deleteGroup }))
    fireEvent.click(screen.getByRole('button', { name: t.confirmDelete }))

    expect(await screen.findByText('Could not delete the group.')).toBeInTheDocument()
  })

  it('navigates to the next addressable page without appending rows', async () => {
    const onPage = mock()
    stubGlobal(
      'fetch',
      mock((url: string) => {
        if (url.includes('/api/admin/v1/groups/group-1')) {
          return Promise.resolve(response(200, { group, members: [] }))
        }
        if (url.includes('/api/admin/v1/users')) {
          return Promise.resolve(response(200, { users: [] }))
        }
        throw new Error(`unexpected fetch ${url}`)
      }),
    )
    await renderWithRouter(
      <AdminGroupsPage csrfToken="csrf" groups={[group]} nextCursor="abc" onPage={onPage} />,
    )

    fireEvent.click(screen.getByRole('button', { name: tCommon.nextPage }))

    expect(onPage).toHaveBeenCalledWith('abc')
    expect(screen.getAllByText('Engineering').length).toBeGreaterThan(0)
  })
})
