import { afterEach, describe, expect, it, mock } from 'bun:test'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter as renderWithRouterBase } from '../../test/renderWithRouter'
import type { AdminRolePolicy, AdminUserResponse, RoleDefinition } from '../../types'
import { AdminRolesPage } from './AdminRolesPage'
import { adminRolesDictionary } from './AdminRolesPage.i18n'

const t = adminRolesDictionary.en

const response = (status: number, body: unknown = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
})

const definition = (name: string, description: string, builtIn = false): RoleDefinition => ({
  id: builtIn ? `builtin:${name}` : `role-${name}`,
  name,
  description,
  built_in: builtIn,
  created_at: '2026-12-09T00:00:00Z',
  updated_at: '2026-12-09T00:00:00Z',
})

const definitions = [
  definition('admin', 'Tenant administrator', true),
  definition('billing', 'Reads invoices'),
]

const adminPolicy: AdminRolePolicy = {
  name: 'admin',
  description: 'Tenant administrator',
  aliases: [],
  permissions: [
    {
      name: 'ListAdminUsers',
      action: 'read',
      description: 'List users',
      interfaces: [{ method: 'GET', path: '/api/admin/v1/users', name: 'ListAdminUsers' }],
    },
  ],
}

const user: AdminUserResponse = {
  id: 'user-1',
  status: 'active',
  preferred_username: 'taro',
  name: 'Taro Yamada',
  email: 'taro@example.com',
  email_verified: true,
  mfa_enrolled: false,
  roles: ['admin'],
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

function renderPage() {
  return renderWithRouterBase(
    <AdminRolesPage
      csrfToken="csrf"
      definitions={definitions}
      policies={[adminPolicy]}
      users={[user]}
    />,
  )
}

function routeWriteFetch(write: (url: string, init?: RequestInit) => unknown) {
  return mock((url: string, init?: RequestInit) => {
    if (init && init.method !== 'GET') return Promise.resolve(write(url, init) as never)
    if (url.includes('/api/admin/v1/roles')) {
      return Promise.resolve(response(200, { roles: definitions }))
    }
    if (url.includes('/api/admin/v1/policy/roles')) {
      return Promise.resolve(response(200, { roles: [adminPolicy] }))
    }
    if (url.includes('/api/admin/v1/users')) {
      return Promise.resolve(response(200, { users: [user], total_users: 1 }))
    }
    throw new Error(`unexpected fetch ${url}`)
  })
}

describe('AdminRolesPage', () => {
  afterEach(() => restoreGlobals())

  it('renders definitions, built-in kinds, grant counts, and operations', async () => {
    await renderPage()

    expect(screen.getByRole('heading', { name: t.pageTitle })).toBeInTheDocument()
    const adminRow = screen.getAllByText('admin')[0]!.closest('tr') as HTMLElement
    expect(within(adminRow).getByText(t.builtInRole)).toBeInTheDocument()
    expect(within(adminRow).getAllByText('1')).toHaveLength(2)
    expect(within(adminRow).queryByRole('button', { name: t.edit })).toBeNull()
    expect(within(adminRow).queryByRole('button', { name: t.delete })).toBeNull()

    const customRow = screen.getByText('billing').closest('tr') as HTMLElement
    expect(within(customRow).getByText(t.tenantRole)).toBeInTheDocument()
    expect(within(customRow).getByRole('button', { name: t.edit })).toBeInTheDocument()
    expect(within(customRow).getByRole('button', { name: t.delete })).toBeInTheDocument()
    expect(screen.getAllByText('read').length).toBeGreaterThan(0)
  })

  //spec:covers WCAG22-KEYBOARD: 表のロールを名前のあるボタンから選択でき、選択状態と詳細が選んだ行に一致する。行の編集の操作を始めても選択は変わらない。
  it('selects a role through a named button and leaves the selection when a row action starts', async () => {
    await renderPage()
    const table = within(screen.getByRole('table'))
    const first = table.getByRole('button', { name: /admin/ })
    const second = table.getByRole('button', { name: /billing/ })
    expect(first).toHaveAttribute('aria-pressed', 'true')
    expect(second).toHaveAttribute('aria-pressed', 'false')

    fireEvent.click(table.getByRole('button', { name: t.edit }))
    expect(first).toHaveAttribute('aria-pressed', 'true')
    expect(second).toHaveAttribute('aria-pressed', 'false')
    fireEvent.click(within(screen.getByRole('dialog')).getByRole('button', { name: t.cancel }))

    fireEvent.click(second)
    expect(first).toHaveAttribute('aria-pressed', 'false')
    expect(second).toHaveAttribute('aria-pressed', 'true')
    expect(
      document.querySelector('a[href="/admin/roles/billing"], [href="/admin/roles/billing"]'),
    ).not.toBeNull()
    expect(document.querySelector('[href="/admin/roles/admin"]')).toBeNull()
  })

  //spec:covers REQ-IDMANAGEMENT-113: 作成ダイアログが名前と説明を API へ送る。
  it('creates a role definition from the dialog', async () => {
    const created = definition('receipts', 'Reads receipts')
    const fetcher = routeWriteFetch((_url, init) =>
      init?.method === 'POST' ? response(201, created) : response(500),
    )
    stubGlobal('fetch', fetcher)
    await renderPage()

    fireEvent.click(screen.getByRole('button', { name: t.createRole }))
    fireEvent.change(screen.getByLabelText(t.nameLabel), { target: { value: ' receipts ' } })
    fireEvent.change(screen.getByLabelText(t.descriptionLabel), {
      target: { value: 'Reads receipts' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.create }))

    await waitFor(() => {
      const post = fetcher.mock.calls.find(([, init]) => init?.method === 'POST')
      expect(JSON.parse(String(post?.[1]?.body))).toEqual({
        name: 'receipts',
        description: 'Reads receipts',
      })
    })
  })

  //spec:covers REQ-IDMANAGEMENT-114: 編集ダイアログは説明だけを API へ送る。
  // 導入前の値を取り込んだ定義は名前の規則に合わないことがあるので、その説明も保存できることを確かめる。
  for (const target of [definition('billing', 'Reads invoices'), definition('has space', '')]) {
    it(`updates only the description of the tenant role definition ${target.name}`, async () => {
      const fetcher = routeWriteFetch((_url, init) =>
        init?.method === 'PATCH' ? response(200, target) : response(500),
      )
      stubGlobal('fetch', fetcher)
      await renderWithRouterBase(
        <AdminRolesPage
          csrfToken="csrf"
          definitions={[definitions[0]!, target]}
          policies={[adminPolicy]}
          users={[user]}
        />,
      )

      const customRow = screen.getByText(target.name).closest('tr') as HTMLElement
      fireEvent.click(within(customRow).getByRole('button', { name: t.edit }))
      const description = screen.getByLabelText(t.descriptionLabel)
      fireEvent.change(description, { target: { value: 'Reads invoices and receipts' } })
      fireEvent.click(screen.getByRole('button', { name: t.save }))

      await waitFor(() => {
        const patch = fetcher.mock.calls.find(([, init]) => init?.method === 'PATCH')
        expect(String(patch?.[0])).toContain(`/api/admin/v1/roles/${encodeURIComponent(target.id)}`)
        expect(JSON.parse(String(patch?.[1]?.body))).toEqual({
          description: 'Reads invoices and receipts',
        })
      })
    })
  }

  //spec:covers REQ-IDMANAGEMENT-115: 削除を確認し、使用中の拒否には割り当てを先に外す案内を出す。
  it('confirms deletion and explains an in-use rejection', async () => {
    const fetcher = routeWriteFetch((_url, init) =>
      init?.method === 'DELETE'
        ? response(409, {
            type: 'urn:idmagic:error:role_definition_in_use',
            title: 'Role definition in use',
            detail: 'Remove the assignments first.',
          })
        : response(500),
    )
    stubGlobal('fetch', fetcher)
    await renderPage()

    const customRow = screen.getByText('billing').closest('tr') as HTMLElement
    fireEvent.click(within(customRow).getByRole('button', { name: t.delete }))
    expect(screen.getByText(t.deleteDescription)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: t.confirmDelete }))

    expect(await screen.findByText(t.deleteInUseGuidance)).toBeInTheDocument()
  })
})
