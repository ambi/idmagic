import type {
  AdminUserResponse,
  GroupSummaryResponse,
  TenantUserAttributeSchemaResponse,
} from '../../types'
import { afterEach, describe, it, expect, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { fireEvent, screen, within } from '@testing-library/react'
import { renderWithRouter } from '../../test/renderWithRouter'
import { AdminUserDetailPage } from './AdminUserDetailPage'
import { adminUsersDictionary } from './AdminUsersPage.i18n'

const t = adminUsersDictionary.en

const response = (status: number, body: unknown = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
})

const emptySchema: TenantUserAttributeSchemaResponse = {
  tenant_id: 'tenant-1',
  builtin: [],
  attributes: [],
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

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

describe('AdminUserDetailPage', () => {
  afterEach(() => restoreGlobals())

  //spec:covers REQ-AUTHENTICATION-022: リセットで既存のトークンが失効しても成功結果を表示すること
  it('リセット成功後は失効したトークンで再取得せず応答から状態を更新する', async () => {
    const fetcher = mock((url: string) => {
      if (url.endsWith('/authenticator-reset')) {
        return Promise.resolve(response(200, { mfa_enrolled: false, reenrollment_required: true }))
      }
      if (url.includes('/groups')) {
        return Promise.resolve(
          response(200, { groups: [], group_roles: [], effective_roles: user.roles }),
        )
      }
      if (url.includes('/sessions')) return Promise.resolve(response(200, { sessions: [] }))
      if (url.endsWith('/provisioning')) return Promise.resolve(response(200, { connections: [] }))
      return Promise.resolve(response(401, { error: 'invalid_token' }))
    })
    stubGlobal('fetch', fetcher)
    await renderWithRouter(
      <AdminUserDetailPage
        csrfToken="csrf"
        user={{ ...user, mfa_enrolled: true }}
        risk={{ level: 'none', reasons: [] }}
        schema={emptySchema}
      />,
    )
    fireEvent.click(screen.getByRole('button', { name: t.userActionsAriaLabel }))
    fireEvent.click(await screen.findByRole('menuitem', { name: t.resetAuthenticators }))
    fireEvent.click(screen.getByRole('checkbox', { name: t.resetTargetTotp }))
    fireEvent.click(screen.getByRole('button', { name: t.resetConfirm }))
    expect(await screen.findByText(t.authenticatorResetReenrollmentNotice)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: t.userActionsAriaLabel }))
    expect(
      await screen.findByRole('menuitem', { name: t.issueMfaEnrollmentBypass }),
    ).toBeInTheDocument()
    expect(fetcher.mock.calls.some(([url]) => url.endsWith('/users/user-1'))).toBe(false)
  })

  //spec:covers REQ-IDMANAGEMENT-108: ロールを一つの一覧で出どころとともに示し、グループに所属の種類を添える
  it('shows each role once with its sources and each group with its membership kind', async () => {
    const group = (
      id: string,
      name: string,
      extra: Partial<GroupSummaryResponse> = {},
    ): GroupSummaryResponse => ({
      id,
      tenant_id: 'tenant-1',
      name,
      member_type: 'user',
      membership_type: 'manual',
      roles: [],
      member_count: 1,
      created_at: '2026-01-01T00:00:00Z',
      ...extra,
    })
    stubGlobal(
      'fetch',
      mock((url: string) => {
        if (url.includes('/groups')) {
          return Promise.resolve(
            response(200, {
              groups: [
                group('group-eng', 'Engineering', { roles: ['admin', 'eng'] }),
                group('group-dyn', 'Contractors', { membership_type: 'dynamic' }),
                group('group-ext', 'Sales', { scim_source: 'okta', membership_type: 'dynamic' }),
              ],
              direct_roles: ['admin', 'support'],
              group_roles: ['admin', 'eng'],
              effective_roles: ['admin', 'eng', 'support'],
              role_sources: [
                {
                  role: 'admin',
                  direct: true,
                  groups: [{ id: 'group-eng', name: 'Engineering' }],
                  additional_group_count: 0,
                },
                {
                  role: 'eng',
                  direct: false,
                  groups: [{ id: 'group-eng', name: 'Engineering' }],
                  additional_group_count: 0,
                },
                { role: 'support', direct: true, groups: [], additional_group_count: 0 },
              ],
            }),
          )
        }
        if (url.includes('/sessions')) return Promise.resolve(response(200, { sessions: [] }))
        if (url.endsWith('/provisioning'))
          return Promise.resolve(response(200, { connections: [] }))
        return Promise.resolve(response(200, user))
      }),
    )
    await renderWithRouter(
      <AdminUserDetailPage
        csrfToken="csrf"
        user={{ ...user, roles: ['admin', 'support'] }}
        risk={{ level: 'none', reasons: [] }}
        schema={emptySchema}
      />,
    )

    const roles = screen.getByRole('region', { name: t.rolesHeading })
    await within(roles).findAllByRole('link', { name: 'Engineering' })
    const roleRows = within(roles).getAllByRole('listitem')
    expect(roleRows.map((row) => row.textContent)).toEqual([
      `admin${t.directRoleSource}Engineering`,
      'engEngineering',
      `support${t.directRoleSource}`,
    ])
    expect(within(roleRows[1]).getByRole('link', { name: 'Engineering' })).toHaveAttribute(
      'href',
      '/admin/groups?group=group-eng',
    )

    const groups = screen.getByRole('region', { name: t.groupsHeading })
    const kindOf = (name: string) =>
      within(groups).getByRole('link', { name }).closest('li')?.textContent
    expect(kindOf('Engineering')).toContain(t.membershipManual)
    expect(kindOf('Contractors')).toContain(t.membershipDynamic)
    expect(kindOf('Sales')).toContain(t.membershipExternal.replace('{source}', 'okta'))
    expect(kindOf('Sales')).not.toContain(t.membershipDynamic)
  })

  it('is fully read-only: no group/required-action/session edit controls (policy)', async () => {
    stubGlobal(
      'fetch',
      mock((url: string) => {
        if (url.includes('/groups')) {
          return Promise.resolve(
            response(200, { groups: [], group_roles: [], effective_roles: user.roles }),
          )
        }
        if (url.includes('/sessions')) {
          return Promise.resolve(response(200, { sessions: [] }))
        }
        if (url.endsWith('/provisioning')) {
          return Promise.resolve(response(200, { connections: [] }))
        }
        return Promise.resolve(response(200, user))
      }),
    )
    await renderWithRouter(
      <AdminUserDetailPage
        csrfToken="csrf"
        user={user}
        risk={{ level: 'none', reasons: [] }}
        schema={emptySchema}
      />,
    )

    // Required action is shown as an informational badge, not a toggle button.
    expect(await screen.findByText('Verify email address')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Verify email address/i })).not.toBeInTheDocument()

    // No group-leave or session-revoke controls on the read-only detail screen.
    expect(screen.queryByRole('button', { name: t.leaveGroup })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: t.endSession })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: t.revokeAllSessions })).not.toBeInTheDocument()
  })
})
