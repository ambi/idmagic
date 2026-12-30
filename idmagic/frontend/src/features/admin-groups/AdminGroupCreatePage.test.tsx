import type {
  GroupSummaryResponse,
  RoleDefinition,
  TenantGroupAttributeSchemaResponse,
} from '../../types'
import { afterEach, describe, it, expect, mock } from 'bun:test'
import { screen, fireEvent, waitFor } from '@testing-library/react'
import { chooseSelectValue } from '../../test/select'
import { renderWithRouter } from '../../test/renderWithRouter'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { AdminGroupCreatePage } from './AdminGroupCreatePage'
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

const groupAttributeSchema: TenantGroupAttributeSchemaResponse = {
  tenant_id: 'tenant-1',
  attributes: [],
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

describe('AdminGroupCreatePage', () => {
  const originalLocation = window.location
  afterEach(() => restoreGlobals())

  it('creates a group and redirects to its detail page', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(201, { ...group, id: 'group-2' }))),
    )
    await renderWithRouter(
      <AdminGroupCreatePage csrfToken="csrf" groupAttributeSchema={groupAttributeSchema} />,
    )

    fireEvent.change(screen.getByLabelText(new RegExp(t.groupNameLabel)), {
      target: { value: 'Support' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.create }))

    await waitFor(() =>
      expect(window.location.assign).toHaveBeenCalledWith('/admin/groups/group-2'),
    )
  })

  //spec:covers REQ-IDMANAGEMENT-109: グループ作成では定義済みのロールだけを選んで送る。
  it('sends roles chosen from the definitions', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const fetchMock = mock((_url: string, _init?: RequestInit) =>
      Promise.resolve(response(201, { ...group, id: 'group-2' })),
    )
    stubGlobal('fetch', fetchMock)
    await renderWithRouter(
      <AdminGroupCreatePage
        csrfToken="csrf"
        groupAttributeSchema={groupAttributeSchema}
        roleDefinitions={[roleDefinition('support')]}
      />,
    )

    fireEvent.change(screen.getByLabelText(new RegExp(t.groupNameLabel)), {
      target: { value: 'Support' },
    })
    fireEvent.click(screen.getByRole('button', { name: rolePicker.chooseRole }))
    fireEvent.click(await screen.findByRole('option', { name: /^support / }))
    fireEvent.click(screen.getByRole('button', { name: t.create }))

    await waitFor(() => expect(window.location.assign).toHaveBeenCalled())
    const body = JSON.parse(String(fetchMock.mock.calls[0]?.[1]?.body))
    expect(body.roles).toEqual(['support'])
  })

  it('shows an error and keeps the form when creation fails', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(409, { message: 'This group name is already in use.' }))),
    )
    await renderWithRouter(
      <AdminGroupCreatePage csrfToken="csrf" groupAttributeSchema={groupAttributeSchema} />,
    )

    fireEvent.change(screen.getByLabelText(new RegExp(t.groupNameLabel)), {
      target: { value: 'Support' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.create }))

    expect(await screen.findByText('This group name is already in use.')).toBeInTheDocument()
    expect(window.location.assign).not.toHaveBeenCalled()
  })

  //spec:covers WCAG22-LABELS-ERRORS: 空白だけの名前と、上限を超える説明を欄のエラー文と aria-invalid で示し、作成ボタンを無効にすること
  it('marks a blank name and a description over 500 code points invalid', async () => {
    await renderWithRouter(
      <AdminGroupCreatePage csrfToken="csrf" groupAttributeSchema={groupAttributeSchema} />,
    )

    const name = screen.getByLabelText(new RegExp(t.groupNameLabel))
    fireEvent.change(name, { target: { value: '   ' } })
    expect(name.getAttribute('aria-invalid')).toBe('true')
    expect(name).toHaveAccessibleDescription('Enter a value for this field.')

    fireEvent.change(name, { target: { value: 'engineering' } })
    const description = screen.getByLabelText(new RegExp(t.descriptionOptionalLabel))
    fireEvent.change(description, { target: { value: '漢'.repeat(501) } })
    expect(description.getAttribute('aria-invalid')).toBe('true')
    expect(description).toHaveAccessibleDescription('Enter 500 characters or fewer.')
    expect(screen.getByRole('button', { name: t.create })).toBeDisabled()

    fireEvent.change(description, { target: { value: '漢'.repeat(500) } })
    expect(screen.getByRole('button', { name: t.create })).toBeEnabled()
  })
})

//spec:covers REQ-IDMANAGEMENT-117: エージェントの Group は手動の所属で作り、所属の種類とロールの欄を出さずに送らない。
it('creates an agent group with manual membership and no roles', async () => {
  stubGlobal('location', { ...window.location, assign: mock() })
  const fetchMock = mock((_url: string, _init?: RequestInit) =>
    Promise.resolve(response(201, { ...group, id: 'group-3', member_type: 'agent' })),
  )
  stubGlobal('fetch', fetchMock)
  try {
    await renderWithRouter(
      <AdminGroupCreatePage
        csrfToken="csrf"
        groupAttributeSchema={groupAttributeSchema}
        roleDefinitions={[roleDefinition('support')]}
      />,
    )
    fireEvent.change(screen.getByLabelText(new RegExp(t.groupNameLabel)), {
      target: { value: 'Writers' },
    })
    await chooseSelectValue(screen.getByLabelText(t.memberType), 'agent')
    expect(screen.getByLabelText(t.membershipType).closest('[hidden]')).not.toBeNull()
    expect(screen.getByText(t.rolesLabel).closest('[hidden]')).not.toBeNull()
    fireEvent.click(screen.getByRole('button', { name: t.create }))

    await waitFor(() => expect(fetchMock).toHaveBeenCalled())
    expect(JSON.parse(String(fetchMock.mock.calls[0]?.[1]?.body))).toMatchObject({
      name: 'Writers',
      member_type: 'agent',
      membership_type: 'manual',
      roles: [],
    })
  } finally {
    restoreGlobals()
  }
})
