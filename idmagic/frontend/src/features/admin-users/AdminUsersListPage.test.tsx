import type { AdminUserResponse } from '../../types'
import { afterEach, describe, it, expect, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { screen, fireEvent, within } from '@testing-library/react'
import { renderWithRouter } from '../../test/renderWithRouter'
import { AdminUsersPage } from './AdminUsersListPage'
import { adminUsersDictionary } from './AdminUsersPage.i18n'
import { commonDictionary } from '../../lib/i18n/common.i18n'

const t = adminUsersDictionary.en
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

const user: AdminUserResponse = {
  id: 'user-1',
  status: 'active',
  preferred_username: 'taro',
  name: 'Taro Yamada',
  email: 'taro@example.com',
  email_verified: true,
  mfa_enrolled: false,
  roles: ['support'],
  required_actions: ['verify_email'],
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

describe('locale', () => {
  afterEach(() => restoreGlobals())

  it('renders the user list in English by default', async () => {
    stubGlobal(
      'fetch',
      mock((url: string) => {
        if (url.includes('/groups')) {
          return Promise.resolve(
            response(200, { groups: [], group_roles: [], effective_roles: user.roles }),
          )
        }
        return Promise.resolve(response(200, { users: [] }))
      }),
    )
    await renderWithRouter(<AdminUsersPage csrfToken="csrf" users={[user]} nextCursor={null} />)
    expect(screen.getByRole('heading', { name: t.pageTitle })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: t.disableAccount })).toBeInTheDocument()
  })

  it('renders in Japanese when explicitly selected', async () => {
    stubGlobal(
      'fetch',
      mock((url: string) => {
        if (url.includes('/groups')) {
          return Promise.resolve(
            response(200, { groups: [], group_roles: [], effective_roles: user.roles }),
          )
        }
        return Promise.resolve(response(200, { users: [] }))
      }),
    )
    await renderWithRouter(<AdminUsersPage csrfToken="csrf" users={[user]} nextCursor={null} />, {
      locale: 'ja',
    })
    expect(
      screen.getByRole('heading', { name: adminUsersDictionary.ja.pageTitle }),
    ).toBeInTheDocument()
  })
})

describe('AdminUsersPage', () => {
  afterEach(() => restoreGlobals())

  //spec:covers WCAG22-KEYBOARD: 表の利用者を名前のあるボタンから選択できる。
  it('selects a user through a named button in the table', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, { groups: [], group_roles: [] }))),
    )
    const other = { ...user, id: 'user-2', name: 'Jiro Yamada', preferred_username: 'jiro' }
    await renderWithRouter(
      <AdminUsersPage csrfToken="csrf" users={[user, other]} nextCursor={null} />,
    )
    const table = screen.getByRole('table')
    const first = within(table).getByRole('button', { name: /Taro Yamada/ })
    const second = within(table).getByRole('button', { name: /Jiro Yamada/ })
    expect(first).toHaveAttribute('aria-pressed', 'true')
    fireEvent.click(second)
    expect(first).toHaveAttribute('aria-pressed', 'false')
    expect(second).toHaveAttribute('aria-pressed', 'true')
  })

  it('distinguishes the exact non-deleted total from the displayed count', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, { groups: [], group_roles: [] }))),
    )
    await renderWithRouter(
      <AdminUsersPage
        csrfToken="csrf"
        users={[user]}
        nextCursor={null}
        totalUsers={73}
        onFilter={() => {}}
      />,
    )

    expect(screen.getByText(tCommon.totalCount.replace('{count}', '73'))).toBeInTheDocument()
    expect(screen.getByText(tCommon.displayedCount.replace('{count}', '1'))).toBeInTheDocument()
  })

  it('always renders the exact total metric', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, { groups: [], group_roles: [] }))),
    )
    await renderWithRouter(
      <AdminUsersPage csrfToken="csrf" users={[user]} nextCursor={null} onFilter={() => {}} />,
    )

    expect(screen.getByText(tCommon.totalCount.replace('{count}', '1'))).toBeInTheDocument()
    expect(screen.getByText(tCommon.displayedCount.replace('{count}', '1'))).toBeInTheDocument()
  })

  it('resets addressable paging when a server-side filter changes', async () => {
    const onFilter = mock()
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, { groups: [], group_roles: [] }))),
    )
    await renderWithRouter(
      <AdminUsersPage
        csrfToken="csrf"
        users={[user]}
        previousCursor="before"
        nextCursor="after"
        query="old"
        status="active"
        onFilter={onFilter}
        onPage={() => {}}
      />,
    )

    fireEvent.change(screen.getByRole('textbox', { name: t.searchAriaLabel }), {
      target: { value: 'Alice' },
    })
    fireEvent.blur(screen.getByRole('textbox', { name: t.searchAriaLabel }))
    expect(onFilter).toHaveBeenLastCalledWith({ query: 'Alice', status: undefined })
    expect(onFilter.mock.calls.at(-1)?.[0]).not.toHaveProperty('cursor')
  })

  it('deletes a user and refreshes the list on success', async () => {
    stubGlobal(
      'fetch',
      mock((url: string, init?: RequestInit) => {
        if (url.includes('/api/admin/v1/users') && init?.method === 'DELETE') {
          return Promise.resolve(response(204))
        }
        if (url.endsWith('/groups')) {
          return Promise.resolve(response(200, { groups: [], effective_roles: [] }))
        }
        if (url.includes('/api/admin/v1/users')) {
          return Promise.resolve(response(200, { users: [] }))
        }
        throw new Error(`unexpected fetch ${url}`)
      }),
    )
    await renderWithRouter(<AdminUsersPage csrfToken="csrf" users={[user]} nextCursor={null} />)

    fireEvent.click(screen.getByRole('button', { name: t.deleteAccount }))
    const dialog = await screen.findByRole('dialog')
    fireEvent.click(within(dialog).getByRole('button', { name: t.confirmDelete }))

    expect(await screen.findByText(t.userDeleteScheduledNotice)).toBeInTheDocument()
    expect(screen.getByText(t.selectUserPrompt)).toBeInTheDocument()
  })

  it('shows an error and keeps the dialog open when deletion fails', async () => {
    stubGlobal(
      'fetch',
      mock((url: string, init?: RequestInit) => {
        if (url.includes('/api/admin/v1/users') && init?.method === 'DELETE') {
          return Promise.resolve(response(409, { message: 'Could not delete the user.' }))
        }
        if (url.endsWith(`/users/${user.id}`) && !init?.method)
          return Promise.resolve(response(200, user))
        throw new Error(`unexpected fetch ${url}`)
      }),
    )
    await renderWithRouter(<AdminUsersPage csrfToken="csrf" users={[user]} nextCursor={null} />)

    fireEvent.click(screen.getByRole('button', { name: t.deleteAccount }))
    const dialog = await screen.findByRole('dialog')
    fireEvent.click(within(dialog).getByRole('button', { name: t.confirmDelete }))

    expect(await screen.findByText('Could not delete the user.')).toBeInTheDocument()
  })

  it('shows an error when disabling a user fails', async () => {
    stubGlobal(
      'fetch',
      mock((url: string) => {
        if (url.includes('/disable')) {
          return Promise.resolve(response(403, { message: 'You are not allowed to disable this.' }))
        }
        throw new Error(`unexpected fetch ${url}`)
      }),
    )
    await renderWithRouter(<AdminUsersPage csrfToken="csrf" users={[user]} nextCursor={null} />)

    fireEvent.click(screen.getByRole('button', { name: t.disableAccount }))
    const dialog = await screen.findByRole('dialog')
    fireEvent.click(within(dialog).getByRole('button', { name: t.disableConfirm }))

    expect(await screen.findByText('You are not allowed to disable this.')).toBeInTheDocument()
  })

  it('shows an error when reloading the list fails', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(500, { message: 'Could not fetch the list.' }))),
    )
    await renderWithRouter(<AdminUsersPage csrfToken="csrf" users={[user]} nextCursor={null} />)

    fireEvent.click(screen.getByRole('button', { name: tCommon.refresh }))

    expect(await screen.findByText(tCommon.refreshFailed)).toHaveAttribute('role', 'alert')
  })

  it('shows required actions as read-only badges, not toggle buttons (T009)', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, { groups: [], group_roles: [] }))),
    )
    await renderWithRouter(<AdminUsersPage csrfToken="csrf" users={[user]} nextCursor={null} />)

    expect(screen.getByText('Verify email address')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Verify email address/i })).not.toBeInTheDocument()
  })

  it('shows disabled page navigation on the only page', async () => {
    stubGlobal(
      'fetch',
      mock((url: string) => {
        if (url.includes('/groups')) {
          return Promise.resolve(
            response(200, { groups: [], group_roles: [], effective_roles: user.roles }),
          )
        }
        throw new Error(`unexpected fetch ${url}`)
      }),
    )
    await renderWithRouter(
      <AdminUsersPage csrfToken="csrf" users={[user]} nextCursor={null} onPage={() => {}} />,
    )
    expect(screen.getByRole('button', { name: tCommon.previousPage })).toBeDisabled()
    expect(screen.getByRole('button', { name: tCommon.nextPage })).toBeDisabled()
  })

  it('navigates in both addressable directions without appending rows', async () => {
    const onPage = mock()
    stubGlobal(
      'fetch',
      mock((url: string) => {
        if (url.includes('/groups')) {
          return Promise.resolve(
            response(200, { groups: [], group_roles: [], effective_roles: user.roles }),
          )
        }
        throw new Error(`unexpected fetch ${url}`)
      }),
    )
    await renderWithRouter(
      <AdminUsersPage
        csrfToken="csrf"
        users={[user]}
        previousCursor="before"
        nextCursor="after"
        onPage={onPage}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: tCommon.previousPage }))
    fireEvent.click(screen.getByRole('button', { name: tCommon.nextPage }))

    expect(onPage).toHaveBeenNthCalledWith(1, 'before')
    expect(onPage).toHaveBeenNthCalledWith(2, 'after')
    expect(screen.getAllByText('Taro Yamada').length).toBeGreaterThan(0)
  })
})
