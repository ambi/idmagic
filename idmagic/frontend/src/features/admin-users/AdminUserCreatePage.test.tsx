import type { AdminUserResponse, RoleDefinition } from '../../types'
import { afterEach, describe, it, expect, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { screen, fireEvent, waitFor } from '@testing-library/react'
import { commonDictionary } from '../../lib/i18n/common.i18n'
import { renderWithRouter } from '../../test/renderWithRouter'
import { AdminUserCreatePage } from './AdminUserCreatePage'
import { adminUsersDictionary } from './AdminUsersPage.i18n'
import { roleDefinitionPickerDictionary } from '../../components/RoleDefinitionPicker.i18n'

const t = adminUsersDictionary.en
const rolePicker = roleDefinitionPickerDictionary.en

const roleDefinition = (name: string, builtIn = false): RoleDefinition => ({
  id: builtIn ? `builtin:${name}` : `role-${name}`,
  name,
  description: `${name} description`,
  built_in: builtIn,
  created_at: '2026-12-09T00:00:00Z',
  updated_at: '2026-12-09T00:00:00Z',
})

const response = (status: number, body: unknown = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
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
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

describe('AdminUserCreatePage', () => {
  const originalLocation = window.location
  afterEach(() => restoreGlobals())

  it('creates a user and redirects to the detail page', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(201, { ...user, id: 'user-2' }))),
    )
    await renderWithRouter(<AdminUserCreatePage csrfToken="csrf" />)

    fireEvent.change(screen.getByLabelText(t.username), { target: { value: 'jiro' } })
    fireEvent.change(screen.getByLabelText(t.initialPasswordLabel), {
      target: { value: 'correct horse battery staple' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.create }))

    await waitFor(() => expect(window.location.assign).toHaveBeenCalledWith('/admin/users/user-2'))
  })

  //spec:covers REQ-IDMANAGEMENT-109: ユーザー作成では定義済みのロールだけを選んで送る。
  it('sends roles chosen from the definitions', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const fetchMock = mock((_url: string, _init?: RequestInit) =>
      Promise.resolve(response(201, { ...user, id: 'user-2' })),
    )
    stubGlobal('fetch', fetchMock)
    await renderWithRouter(
      <AdminUserCreatePage csrfToken="csrf" roleDefinitions={[roleDefinition('support')]} />,
    )

    fireEvent.change(screen.getByLabelText(t.username), { target: { value: 'jiro' } })
    fireEvent.change(screen.getByLabelText(t.initialPasswordLabel), {
      target: { value: 'correct horse battery staple' },
    })
    fireEvent.click(screen.getByRole('button', { name: rolePicker.chooseRole }))
    fireEvent.click(await screen.findByRole('option', { name: /^support / }))
    fireEvent.click(screen.getByRole('button', { name: t.create }))

    await waitFor(() => expect(window.location.assign).toHaveBeenCalled())
    const body = JSON.parse(String(fetchMock.mock.calls[0]?.[1]?.body))
    expect(body.roles).toEqual(['support'])
    expect(screen.queryByRole('textbox', { name: /new role/i })).toBeNull()
  })

  it('shows an error and keeps the form when creation fails', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(409, { message: 'This username is already in use.' }))),
    )
    await renderWithRouter(<AdminUserCreatePage csrfToken="csrf" />)

    fireEvent.change(screen.getByLabelText(t.username), { target: { value: 'jiro' } })
    fireEvent.change(screen.getByLabelText(t.initialPasswordLabel), {
      target: { value: 'correct horse battery staple' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.create }))

    expect(await screen.findByText('This username is already in use.')).toBeInTheDocument()
    expect(window.location.assign).not.toHaveBeenCalled()
  })

  // REQ-IDMANAGEMENT-042
  it('shows the localized password policy message for a problem details rejection', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    stubGlobal(
      'fetch',
      mock(() =>
        Promise.resolve(
          response(422, {
            type: 'urn:idmagic:error:password_policy',
            title: 'Password policy',
            status: 422,
            detail: 'The password does not meet the security requirements.',
            violations: ['too_short'],
          }),
        ),
      ),
    )
    await renderWithRouter(<AdminUserCreatePage csrfToken="csrf" />)

    // テナントの上書きはクライアントの最小長より長い長さを求められる。
    fireEvent.change(screen.getByLabelText(t.username), { target: { value: 'jiro' } })
    fireEvent.change(screen.getByLabelText(t.initialPasswordLabel), {
      target: { value: 'twelve chars' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.create }))

    expect(await screen.findByText(commonDictionary.en.passwordPolicy)).toBeInTheDocument()
    expect(window.location.assign).not.toHaveBeenCalled()
  })

  //spec:covers WCAG22-LABELS-ERRORS: 空白だけのユーザー名を欄のエラー文と aria-invalid で示し、作成ボタンを無効にして要求を送らないこと
  it('rejects a username of only spaces with a field error and sends nothing', async () => {
    const fetchMock = mock(() => Promise.resolve(response(201, user)))
    stubGlobal('fetch', fetchMock)
    await renderWithRouter(<AdminUserCreatePage csrfToken="csrf" />)

    const username = screen.getByLabelText(t.username)
    fireEvent.change(username, { target: { value: '   ' } })
    fireEvent.change(screen.getByLabelText(t.initialPasswordLabel), {
      target: { value: 'correct horse battery staple' },
    })

    expect(username.getAttribute('aria-invalid')).toBe('true')
    expect(username).toHaveAccessibleDescription('Enter a value for this field.')
    const create = screen.getByRole('button', { name: t.create })
    expect(create).toBeDisabled()
    fireEvent.submit(create.closest('form') as HTMLFormElement)
    expect(fetchMock).not.toHaveBeenCalled()
  })

  //spec:covers REQ-SYSTEM-028: 表示名の長さを UTF-16 の単位ではなくコードポイントで数え、上限ちょうどを送り、超過を欄のエラー文で示すこと
  it('counts the display name length in code points', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const fetchMock = mock((_url: string, _init?: RequestInit) =>
      Promise.resolve(response(201, { ...user, id: 'user-2' })),
    )
    stubGlobal('fetch', fetchMock)
    await renderWithRouter(<AdminUserCreatePage csrfToken="csrf" />)

    fireEvent.change(screen.getByLabelText(t.username), { target: { value: 'jiro' } })
    fireEvent.change(screen.getByLabelText(t.initialPasswordLabel), {
      target: { value: 'correct horse battery staple' },
    })
    const displayName = screen.getByLabelText(t.displayName)
    // 表示名の上限は 200 コードポイントで、基本多言語面の外の絵文字は UTF-16 で 2 単位になる。
    expect(displayName.getAttribute('maxlength')).toBeNull()
    const create = screen.getByRole('button', { name: t.create })

    fireEvent.change(displayName, { target: { value: '😀'.repeat(201) } })
    expect(displayName.getAttribute('aria-invalid')).toBe('true')
    expect(displayName).toHaveAccessibleDescription('Enter 200 characters or fewer.')
    expect(create).toBeDisabled()

    fireEvent.change(displayName, { target: { value: '😀'.repeat(200) } })
    expect(displayName.getAttribute('aria-invalid')).toBeNull()
    fireEvent.click(create)

    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1))
    const body = JSON.parse(String(fetchMock.mock.calls[0]?.[1]?.body))
    expect(body.name).toBe('😀'.repeat(200))
  })
})
