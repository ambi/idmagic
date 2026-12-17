import { afterEach, describe, expect, it, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import {
  fireEvent,
  screen,
  waitFor,
  waitForElementToBeRemoved,
  within,
} from '@testing-library/react'
import { renderWithRouter } from '../../test/renderWithRouter'
import {
  AiApplicationAssignmentNotice,
  aiConnectionsOf,
  AssignmentList,
  AssignmentManager,
} from './AdminApplicationAssignments'
import { adminApplicationsDictionary } from './AdminApplicationsPage.i18n'
import type { AdminGroup, AdminUser, ApplicationAssignment, McpResourceServer } from '../../types'

const t = adminApplicationsDictionary.en

const response = (status: number, body: unknown = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
})

const user: AdminUser = {
  id: 'user-1',
  preferred_username: 'taro',
  name: 'Taro Yamada',
  email: 'taro@example.com',
  email_verified: true,
  mfa_enrolled: false,
  roles: [],
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

const group: AdminGroup = {
  id: 'group-1',
  tenant_id: 'tenant-1',
  name: 'Engineering',
  roles: [],
  member_count: 1,
  created_at: '2026-01-01T00:00:00Z',
}

const assignment: ApplicationAssignment = {
  subject_type: 'user',
  subject_id: 'user-1',
  visibility: 'visible',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

function stubFetch(
  handler: (url: string, init?: RequestInit) => ReturnType<typeof response> | undefined,
) {
  stubGlobal(
    'fetch',
    mock((url: string, init?: RequestInit) => {
      const result = handler(url, init)
      if (result) return Promise.resolve(result)
      throw new Error(`unexpected fetch ${url}`)
    }),
  )
}

// chooseOption は Select (Base UI Select ベース) をクリックで開き、指定ラベルの
// option を選ぶ。トリガーは role="combobox"、項目は role="option"(ARIA select パターン)。
// Base UI の SelectItem はマウスクリックの直前に pointerdown が無いと選択を確定しない
// (allowMouseSelectionRef の実装)。fireEvent.click 単独では発火しないため両方送る。
async function chooseOption(triggerName: string | RegExp, optionName: string) {
  fireEvent.click(screen.getByRole('combobox', { name: triggerName }))
  const option = await screen.findByRole('option', { name: optionName })
  fireEvent.pointerDown(option)
  fireEvent.click(option)
}

// chooseSearchOption はサーバー検索の選択部品を入力欄の mousedown で開き、指定ラベルの候補を選ぶ。
async function chooseSearchOption(inputName: string, optionName: string) {
  fireEvent.mouseDown(screen.getByRole('combobox', { name: inputName }))
  fireEvent.click(await screen.findByRole('option', { name: optionName }))
}

describe('AssignmentList', () => {
  afterEach(() => restoreGlobals())

  it('shows the empty state when there are no assignments', async () => {
    stubFetch((url) => {
      if (url.includes('/assignments')) return response(200, { assignments: [] })
      if (url.includes('/api/admin/v1/users')) return response(200, { users: [] })
      if (url.includes('/api/admin/v1/groups')) return response(200, { groups: [] })
      return undefined
    })
    await renderWithRouter(<AssignmentList appID="app-1" onError={() => {}} />)
    expect(await screen.findByText(t.noAssignmentsNotice)).toBeInTheDocument()
  })

  it('resolves the assigned user to a display name', async () => {
    stubFetch((url) => {
      if (url.includes('/assignments')) return response(200, { assignments: [assignment] })
      if (url.includes('/api/admin/v1/users')) return response(200, { users: [user] })
      if (url.includes('/api/admin/v1/groups')) return response(200, { groups: [] })
      return undefined
    })
    await renderWithRouter(<AssignmentList appID="app-1" onError={() => {}} />)
    expect(await screen.findByText('taro')).toBeInTheDocument()
    expect(screen.getByText(t.userTypeLabel)).toBeInTheDocument()
  })

  it('reports a fetch failure through onError', async () => {
    stubFetch((url) => {
      if (url.includes('/assignments'))
        return response(500, { message: 'Could not load assignments.' })
      if (url.includes('/api/admin/v1/users')) return response(200, { users: [] })
      if (url.includes('/api/admin/v1/groups')) return response(200, { groups: [] })
      return undefined
    })
    const onError = mock()
    await renderWithRouter(<AssignmentList appID="app-1" onError={onError} />)
    await waitFor(() => expect(onError).toHaveBeenCalledWith('Could not load assignments.'))
  })
})

describe('AssignmentManager', () => {
  afterEach(() => restoreGlobals())

  it('assigns the selected user and shows it in the list', async () => {
    stubFetch((url, init) => {
      if (url.includes('/assignments') && init?.method === 'POST') {
        return response(201, assignment)
      }
      if (url.includes('/assignments')) return response(200, { assignments: [] })
      if (url.includes('/api/admin/v1/users')) return response(200, { users: [user] })
      if (url.includes('/api/admin/v1/groups')) return response(200, { groups: [] })
      return undefined
    })
    await renderWithRouter(<AssignmentManager appID="app-1" csrfToken="csrf" onError={() => {}} />)

    await screen.findByText(t.noAssignmentsShortNotice)
    await chooseSearchOption(t.selectUserFieldLabel, 'taro')
    fireEvent.click(screen.getByRole('button', { name: t.assign }))

    await waitFor(() =>
      expect(screen.getAllByText('taro').some((node) => node.closest('li'))).toBe(true),
    )
  })

  it('unassigns a subject and removes it from the list', async () => {
    stubFetch((url, init) => {
      if (url.includes('/assignments') && init?.method === 'DELETE') {
        return response(204)
      }
      if (url.includes('/assignments')) return response(200, { assignments: [assignment] })
      if (url.includes('/api/admin/v1/users')) return response(200, { users: [user] })
      if (url.includes('/api/admin/v1/groups')) return response(200, { groups: [] })
      return undefined
    })
    await renderWithRouter(<AssignmentManager appID="app-1" csrfToken="csrf" onError={() => {}} />)

    const row = (await screen.findByText('taro')).closest('li') as HTMLElement
    fireEvent.click(within(row).getByRole('button', { name: t.unassign }))

    await waitForElementToBeRemoved(() => screen.queryByText('taro'))
  })

  it('reports an assignment failure through onError', async () => {
    stubFetch((url, init) => {
      if (url.includes('/assignments') && init?.method === 'POST') {
        return response(409, { message: 'This user is already assigned.' })
      }
      if (url.includes('/assignments')) return response(200, { assignments: [] })
      if (url.includes('/api/admin/v1/users')) return response(200, { users: [user] })
      if (url.includes('/api/admin/v1/groups')) return response(200, { groups: [] })
      return undefined
    })
    const onError = mock()
    await renderWithRouter(<AssignmentManager appID="app-1" csrfToken="csrf" onError={onError} />)

    await screen.findByText(t.noAssignmentsShortNotice)
    await chooseSearchOption(t.selectUserFieldLabel, 'taro')
    fireEvent.click(screen.getByRole('button', { name: t.assign }))

    await waitFor(() => expect(onError).toHaveBeenCalledWith('This user is already assigned.'))
  })

  it('offers the group target type and lists the group as an assignable target', async () => {
    stubFetch((url) => {
      if (url.includes('/assignments')) return response(200, { assignments: [] })
      if (url.includes('/api/admin/v1/users')) return response(200, { users: [] })
      if (url.includes('/api/admin/v1/groups')) return response(200, { groups: [group] })
      return undefined
    })
    await renderWithRouter(<AssignmentManager appID="app-1" csrfToken="csrf" onError={() => {}} />)

    await screen.findByText(t.noAssignmentsShortNotice)
    await chooseOption(t.userTypeLabel, t.groupTypeLabel)
    fireEvent.mouseDown(await screen.findByRole('combobox', { name: t.selectGroupFieldLabel }))
    expect(await screen.findByRole('option', { name: 'Engineering' })).toBeInTheDocument()
  })
})

//spec:covers REQ-OAUTH2-121: AI アプリとして許可したアプリケーションでは、割り当ての操作の代わりに、許可した接続先の画面へのリンクを示す。
describe('AiApplicationAssignmentNotice', () => {
  const server = (id: string, aiApplicationIDs: string[]): McpResourceServer => ({
    id,
    tenant_id: 't',
    name: `Connection ${id}`,
    resource: `https://${id}.example/mcp`,
    scopes: [],
    state: 'active',
    created_at: '',
    updated_at: '',
    ai_application_ids: aiApplicationIDs,
  })

  it('links to the connections that allow the application', async () => {
    const connections = aiConnectionsOf('app-1', [
      server('s1', ['app-1']),
      server('s2', ['app-2']),
      server('s3', []),
    ])
    expect(connections.map((connection) => connection.id)).toEqual(['s1'])
    await renderWithRouter(<AiApplicationAssignmentNotice connections={connections} />)
    expect(screen.getByText(t.aiAppAssignmentNotice)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Connection s1' })).toHaveAttribute(
      'href',
      '/admin/mcp-resource-servers/s1',
    )
    expect(screen.queryByRole('button')).toBeNull()
  })
})
