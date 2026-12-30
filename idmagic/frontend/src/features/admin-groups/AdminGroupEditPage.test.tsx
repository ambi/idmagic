import type {
  AdminUserResponse,
  GroupSummaryResponse,
  RoleDefinition,
  TenantGroupAttributeSchemaResponse,
  TenantUserAttributeSchemaResponse,
} from '../../types'
import { afterEach, describe, it, expect, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { screen, fireEvent, waitFor } from '@testing-library/react'
import { renderWithRouter } from '../../test/renderWithRouter'
import { AdminGroupEditPage } from './AdminGroupEditPage'
import { adminGroupsDictionary } from './AdminGroupsPage.i18n'
import { roleDefinitionPickerDictionary } from '../../components/RoleDefinitionPicker.i18n'

const t = adminGroupsDictionary.en
const rolePicker = roleDefinitionPickerDictionary.en

const roleDefinition = (name: string): RoleDefinition => ({
  id: `role-${name}`,
  name,
  description: `${name} description`,
  built_in: false,
  created_at: '2026-12-09T00:00:00Z',
  updated_at: '2026-12-09T00:00:00Z',
})

const schema: TenantUserAttributeSchemaResponse = {
  tenant_id: 'tenant-1',
  attributes: [],
  builtin: [],
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

const groupAttributeSchema: TenantGroupAttributeSchemaResponse = {
  tenant_id: 'tenant-1',
  attributes: [],
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

const response = (status: number, body: unknown = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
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

const user: AdminUserResponse = {
  id: 'user-1',
  status: 'active',
  preferred_username: 'taro',
  name: 'Taro Yamada',
  email: 'taro@example.com',
  email_verified: true,
  mfa_enrolled: false,
  roles: [],
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

describe('AdminGroupEditPage', () => {
  const originalLocation = window.location
  afterEach(() => restoreGlobals())

  it('shows an error and keeps the form when updating fails', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    stubGlobal(
      'fetch',
      mock((url: string, init?: RequestInit) => {
        if (init?.method === 'PATCH') {
          return Promise.resolve(response(400, { message: 'Could not update the group.' }))
        }
        if (url.includes('/api/admin/v1/groups/')) {
          return Promise.resolve(response(200, { group, members: [] }))
        }
        if (url.includes('/api/admin/v1/users')) {
          return Promise.resolve(response(200, { users: [] }))
        }
        throw new Error(`unexpected fetch ${url}`)
      }),
    )
    await renderWithRouter(
      <AdminGroupEditPage
        csrfToken="csrf"
        group={group}
        schema={schema}
        groupAttributeSchema={groupAttributeSchema}
      />,
    )

    fireEvent.change(screen.getByLabelText(t.groupNameLabel), { target: { value: 'Platform' } })
    fireEvent.click(screen.getByRole('button', { name: t.save }))

    expect(await screen.findByText('Could not update the group.')).toBeInTheDocument()
    expect(window.location.assign).not.toHaveBeenCalled()
  })

  //spec:covers REQ-IDMANAGEMENT-109: グループ編集では定義済みのロールだけを追加して保存する。
  it('saves a role chosen from the definitions', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const fetchMock = mock((url: string, init?: RequestInit) => {
      if (init?.method === 'PATCH') return Promise.resolve(response(200, group))
      if (url.includes('/api/admin/v1/groups/')) {
        return Promise.resolve(response(200, { group, members: [] }))
      }
      if (url.includes('/api/admin/v1/users')) {
        return Promise.resolve(response(200, { users: [] }))
      }
      throw new Error(`unexpected fetch ${url}`)
    })
    stubGlobal('fetch', fetchMock)
    await renderWithRouter(
      <AdminGroupEditPage
        csrfToken="csrf"
        group={group}
        schema={schema}
        groupAttributeSchema={groupAttributeSchema}
        roleDefinitions={[roleDefinition('support'), roleDefinition('billing')]}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: rolePicker.chooseRole }))
    fireEvent.click(await screen.findByRole('option', { name: /^billing / }))
    fireEvent.click(screen.getByRole('button', { name: t.save }))

    await waitFor(() => expect(window.location.assign).toHaveBeenCalled())
    const patch = fetchMock.mock.calls.find(([, init]) => init?.method === 'PATCH')
    expect(JSON.parse(String(patch?.[1]?.body)).roles).toEqual(['billing', 'support'])
  })

  it('shows a member add control on the edit screen (T011: moved from the detail screen)', async () => {
    stubGlobal(
      'fetch',
      mock((url: string) => {
        if (url.includes('/api/admin/v1/groups/')) {
          return Promise.resolve(response(200, { group, members: [] }))
        }
        if (url.includes('/api/admin/v1/users')) {
          return Promise.resolve(response(200, { users: [] }))
        }
        throw new Error(`unexpected fetch ${url}`)
      }),
    )
    await renderWithRouter(
      <AdminGroupEditPage
        csrfToken="csrf"
        group={group}
        schema={schema}
        groupAttributeSchema={groupAttributeSchema}
      />,
    )

    expect(await screen.findByLabelText(t.selectUserToAddAria)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: t.add })).toBeInTheDocument()
  })

  it('adds the selected user as a group member', async () => {
    stubGlobal(
      'fetch',
      mock((url: string, init?: RequestInit) => {
        if (init?.method === 'POST' && url.includes('/members/')) {
          return Promise.resolve(response(204))
        }
        if (url.includes('/api/admin/v1/groups/')) {
          return Promise.resolve(response(200, { group, members: [] }))
        }
        if (url.includes('/api/admin/v1/users')) {
          return Promise.resolve(response(200, { users: [user] }))
        }
        throw new Error(`unexpected fetch ${url}`)
      }),
    )
    await renderWithRouter(
      <AdminGroupEditPage
        csrfToken="csrf"
        group={group}
        schema={schema}
        groupAttributeSchema={groupAttributeSchema}
      />,
    )

    const input = await screen.findByRole('combobox', { name: t.selectUserToAddAria })
    fireEvent.mouseDown(input)
    const option = await screen.findByRole('option', { name: user.preferred_username })
    fireEvent.click(option)
    fireEvent.click(screen.getByRole('button', { name: t.add }))

    await waitFor(() =>
      expect(fetch).toHaveBeenCalledWith(
        expect.stringContaining(`/api/admin/v1/groups/group-1/members/${user.id}`),
        expect.objectContaining({ method: 'POST' }),
      ),
    )
  })
})

//spec:covers REQ-IDMANAGEMENT-117: エージェントの Group では Agent の成員を示し、停止済みとすでに成員の Agent を除いて追加する。ロールの欄は出さない。
it('lists and adds agent members of an agent group', async () => {
  const agentGroup: GroupSummaryResponse = { ...group, roles: [], member_type: 'agent' }
  const agents = [
    { id: 'agent-1', name: 'Writer', status: 'active' },
    { id: 'agent-2', name: 'Reviewer', status: 'active' },
    { id: 'agent-3', name: 'Retired', status: 'killed' },
  ]
  stubGlobal(
    'fetch',
    mock((url: string, init?: RequestInit) => {
      if (init?.method === 'POST' && url.includes('/agent-members/')) {
        return Promise.resolve(response(204))
      }
      if (url.includes('/api/admin/v1/groups/')) {
        return Promise.resolve(
          response(200, {
            group: agentGroup,
            members: [],
            agent_members: [
              { agent_id: 'agent-1', name: 'Writer', status: 'active', created_at: '' },
            ],
          }),
        )
      }
      if (url.includes('/api/admin/v1/agents')) return Promise.resolve(response(200, { agents }))
      throw new Error(`unexpected fetch ${url}`)
    }),
  )
  try {
    await renderWithRouter(
      <AdminGroupEditPage
        csrfToken="csrf"
        group={agentGroup}
        schema={schema}
        groupAttributeSchema={groupAttributeSchema}
      />,
    )
    expect(await screen.findByRole('link', { name: 'Writer' })).toHaveAttribute(
      'href',
      '/admin/agents/agent-1',
    )
    expect(screen.queryByLabelText(t.selectUserToAddAria)).toBeNull()
    expect(screen.getByText(t.rolesLabel, { selector: 'h3' }).closest('[hidden]')).not.toBeNull()

    fireEvent.mouseDown(screen.getByRole('combobox', { name: t.selectAgentToAddAria }))
    await screen.findByRole('option', { name: 'Reviewer' })
    expect(screen.getAllByRole('option').map((option) => option.textContent)).toEqual(['Reviewer'])
    fireEvent.click(screen.getByRole('option', { name: 'Reviewer' }))
    fireEvent.click(screen.getByRole('button', { name: t.add }))
    await waitFor(() =>
      expect(fetch).toHaveBeenCalledWith(
        expect.stringContaining('/api/admin/v1/groups/group-1/agent-members/agent-2'),
        expect.objectContaining({ method: 'POST' }),
      ),
    )
  } finally {
    restoreGlobals()
  }
})
