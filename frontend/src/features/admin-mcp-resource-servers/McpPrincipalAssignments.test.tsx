import { chooseSelectValue } from '../../test/select'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, mock } from 'bun:test'
import { renderWithRouter } from '../../test/renderWithRouter'
import type { WagProvider } from '../../api/wag'
import type { AdminGroup, AdminUser, McpResourceServer, RelationTuple } from '../../types'
import { McpPrincipalAssignments } from './McpPrincipalAssignments'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'

const originalFetch = globalThis.fetch
afterEach(() => {
  globalThis.fetch = originalFetch
})

const server: McpResourceServer = {
  id: 's1',
  tenant_id: 't',
  name: 'Documents',
  resource: 'https://docs.example',
  scopes: ['read'],
  state: 'active',
  created_at: '',
  updated_at: '',
  access_rules: [
    {
      resource_type: 'idmagic_mcp_operation',
      relation: 'invoke',
      scopes: ['read'],
      tool: {
        name: 'read_document',
        display_name: 'Read documents',
        assignment_resource_id: 'op-read',
      },
    },
    {
      resource_type: 'idmagic_mcp_operation',
      relation: 'invoke',
      scopes: ['read'],
      tool: {
        name: 'delete_document',
        display_name: 'Delete documents',
        assignment_resource_id: 'op-delete',
        resource_id_argument: 'document_id',
      },
    },
  ],
}
const user = (id: string, name: string, status = 'active') =>
  ({ id, preferred_username: name, status }) as AdminUser
const group = (id: string, name: string) => ({ id, name }) as AdminGroup
const users = [user('u1', 'alice'), user('u2', 'bob'), user('u3', 'carol', 'disabled')]
const groups = [group('g1', 'Readers'), group('g2', 'Approvers')]
const operation = (resourceID: string, relation = 'invoke') => ({
  resource_type: 'idmagic_mcp_operation',
  resource_id: resourceID,
  relation,
})
const saved: RelationTuple[] = [
  { ...operation('op-read'), subject_type: 'user', subject_id: 'u1' },
  {
    ...operation('op-delete'),
    subject_type: 'group',
    subject_id: 'g1',
    subject_relation: 'member',
  },
  {
    ...operation('op-delete', 'invoke_any_target'),
    subject_type: 'group',
    subject_id: 'g1',
    subject_relation: 'member',
  },
  // 別の接続先と Agent の割当は、この一覧に出さない。
  { ...operation('other-op'), subject_type: 'user', subject_id: 'u2' },
  { ...operation('op-read'), subject_type: 'agent', subject_id: 'a1' },
]

// answerSearch は選択部品の一覧 API の検索に答える。status=active のときだけ無効な利用者を除く。
function answerSearch(url: string): Response | undefined {
  if (url.includes('/api/admin/v1/users')) {
    const activeOnly = url.includes('status=active')
    return Response.json({
      users: users.filter((candidate) => !activeOnly || candidate.status === 'active'),
    })
  }
  if (url.includes('/api/admin/v1/groups')) return Response.json({ groups })
  return undefined
}

function recordRequests(
  answer = () => Response.json({ written_count: 1, deleted_count: 0, consistency: 'c' }),
) {
  const bodies: Array<{ writes?: RelationTuple[]; deletes?: RelationTuple[] }> = []
  globalThis.fetch = mock(async (input: RequestInfo | URL, init?: RequestInit) => {
    const searched = answerSearch(String(input))
    if (searched) return searched
    bodies.push(JSON.parse(String(init?.body)))
    return answer()
  }) as unknown as typeof fetch
  return bodies
}

async function searchOptionNames(label: string) {
  fireEvent.mouseDown(screen.getByLabelText(label))
  await screen.findAllByRole('option')
  return screen.getAllByRole('option').map((option) => option.textContent)
}

async function chooseSearchOption(label: string, name: string) {
  fireEvent.mouseDown(screen.getByLabelText(label))
  fireEvent.click(await screen.findByRole('option', { name }))
}

async function renderAssignments(tuples = saved, truncated = false) {
  await renderWithRouter(
    <McpPrincipalAssignments
      csrfToken="csrf"
      server={server}
      tuples={tuples}
      truncated={truncated}
      users={users}
      groups={groups}
    />,
  )
}

//spec:covers REQ-AUTHORIZATION-019: 操作ごとの利用者と Group の割当を示し、Group を group#member で追加し、取消で範囲もまとめて削除する。
it('REQ-AUTHORIZATION-019 adds and revokes user and group assignments', async () => {
  const bodies = recordRequests()
  await renderAssignments()
  const table = screen.getByRole('table')
  expect(within(table).getByText('alice')).toBeTruthy()
  expect(within(table).getByText('Readers')).toBeTruthy()
  expect(within(table).queryByText('bob')).toBeNull()
  expect(screen.getByText(/the agent needs one too/)).toBeTruthy()

  await chooseSelectValue(screen.getByLabelText('Operation'), 'op-read')
  await chooseSelectValue(screen.getByLabelText('Kind'), 'group')
  expect(await searchOptionNames('Assign to')).toEqual(['Readers', 'Approvers'])
  fireEvent.click(screen.getByRole('option', { name: 'Approvers' }))
  fireEvent.click(screen.getByRole('button', { name: 'Assign' }))
  await waitFor(() => expect(bodies).toHaveLength(1))
  expect(bodies[0]).toEqual({
    writes: [
      {
        ...operation('op-read'),
        subject_type: 'group',
        subject_id: 'g2',
        subject_relation: 'member',
      },
    ],
  })
  expect(await screen.findByRole('status')).toBeTruthy()
  expect(within(screen.getByRole('table')).getByText('Approvers')).toBeTruthy()

  const row = within(screen.getByRole('table')).getByText('Readers').closest('tr')!
  fireEvent.click(within(row).getByRole('button', { name: 'Revoke' }))
  fireEvent.click(
    await screen.findByRole('button', {
      name: adminMcpResourceServersDictionary.en.principalRevokeConfirm,
    }),
  )
  await waitFor(() => expect(bodies).toHaveLength(2))
  expect(bodies[1].deletes).toEqual([
    {
      ...operation('op-delete'),
      subject_type: 'group',
      subject_id: 'g1',
      subject_relation: 'member',
    },
    {
      ...operation('op-delete', 'invoke_any_target'),
      subject_type: 'group',
      subject_id: 'g1',
      subject_relation: 'member',
    },
  ])
  await waitFor(() => expect(within(screen.getByRole('table')).queryByText('Readers')).toBeNull())
})

//spec:covers REQ-AUTHORIZATION-019: 対象ごとの操作は範囲を選ぶまで追加できず、選んだ対象だけを書く。選択肢は有効な利用者だけである。
it('requires a target range before assigning a target-scoped operation', async () => {
  const bodies = recordRequests()
  await renderAssignments()
  await chooseSelectValue(screen.getByLabelText('Operation'), 'op-delete')
  expect(await searchOptionNames('Assign to')).toEqual(['alice', 'bob'])
  fireEvent.click(screen.getByRole('option', { name: 'bob' }))
  const assign = screen.getByRole('button', { name: 'Assign' }) as HTMLButtonElement
  expect(assign.disabled).toBe(true)
  fireEvent.click(screen.getByLabelText('Only these targets'))
  fireEvent.change(screen.getByLabelText('Target IDs'), { target: { value: 'd1\nd2' } })
  fireEvent.click(assign)
  await waitFor(() => expect(bodies).toHaveLength(1))
  expect(bodies[0].writes).toEqual([
    { ...operation('op-delete'), subject_type: 'user', subject_id: 'u2' },
    { ...operation('op-delete/d1'), subject_type: 'user', subject_id: 'u2' },
    { ...operation('op-delete/d2'), subject_type: 'user', subject_id: 'u2' },
  ])
})

//spec:covers REQ-AUTHORIZATION-019: 打ち切った一覧からは取り消させず、失敗は選択を保ったまま示す。
it('blocks revocation from a truncated list and keeps the selection on failure', async () => {
  recordRequests(() => Response.json({ error: 'server_error' }, { status: 500 }))
  await renderAssignments(saved, true)
  expect(screen.getByText(/other assignments may exist/)).toBeTruthy()
  for (const button of screen.getAllByRole('button', { name: 'Revoke' })) {
    expect((button as HTMLButtonElement).disabled).toBe(true)
  }
  await chooseSelectValue(screen.getByLabelText('Operation'), 'op-read')
  await chooseSearchOption('Assign to', 'bob')
  fireEvent.click(screen.getByRole('button', { name: 'Assign' }))
  expect(await screen.findByRole('alert')).toBeTruthy()
  expect(screen.getByLabelText('Assign to')).toHaveValue('bob')
})

const wagProviders: WagProvider[] = [
  {
    id: 'p1',
    name: 'Claude workloads',
    issuer: 'https://issuer.example',
    profile: 'wag',
    enabled: true,
    policies: [
      {
        id: 'pol-eng',
        resource: server.resource,
        scopes: ['read'],
        claims: [{ name: 'workspace', value: 'engineering' }],
      },
      { id: 'pol-any', resource: server.resource, scopes: ['read'] },
      // 別の宛先のポリシーは、この接続先の選択肢に出さない。
      { id: 'pol-other', resource: 'https://other.example', scopes: ['read'] },
    ],
  },
]

//spec:covers REQ-AUTHORIZATION-019: 接続先を宛先とする発行ポリシーを発行元の名前と条件で示し、wag_policy の主体で追加し、Agent の割り当てが要らないことを示す。
it('assigns an operation to a WAG issuance policy of this resource', async () => {
  const t = adminMcpResourceServersDictionary.en
  const bodies = recordRequests()
  const tuples: RelationTuple[] = [
    ...saved,
    { ...operation('op-delete'), subject_type: 'wag_policy', subject_id: 'p1/pol-any' },
  ]
  await renderWithRouter(
    <McpPrincipalAssignments
      csrfToken="csrf"
      server={server}
      tuples={tuples}
      truncated={false}
      users={users}
      groups={groups}
      wagProviders={wagProviders}
    />,
  )
  const row = within(screen.getByRole('table'))
    .getByText('Claude workloads: No conditions')
    .closest('tr')!
  expect(within(row).getByText(t.principalWagPolicy)).toBeTruthy()
  expect(screen.getByText(t.principalWagPolicyHelp)).toBeTruthy()

  await chooseSelectValue(screen.getByLabelText('Operation'), 'op-read')
  await chooseSelectValue(screen.getByLabelText('Kind'), 'wag_policy')
  expect(await searchOptionNames('Assign to')).toEqual([
    'Claude workloads: workspace=engineering',
    'Claude workloads: No conditions',
  ])
  fireEvent.click(screen.getByRole('option', { name: 'Claude workloads: workspace=engineering' }))
  fireEvent.click(screen.getByRole('button', { name: 'Assign' }))
  await waitFor(() => expect(bodies).toHaveLength(1))
  expect(bodies[0]).toEqual({
    writes: [{ ...operation('op-read'), subject_type: 'wag_policy', subject_id: 'p1/pol-eng' }],
  })
})

//spec:covers REQ-AUTHORIZATION-019: 発行ポリシーを取得できないときは示せないことを伝え、利用者と Group の割り当ては続けられる。
it('keeps user and group assignment available when WAG policies cannot be loaded', async () => {
  const t = adminMcpResourceServersDictionary.en
  const bodies = recordRequests()
  await renderWithRouter(
    <McpPrincipalAssignments
      csrfToken="csrf"
      server={server}
      tuples={saved}
      truncated={false}
      users={users}
      groups={groups}
      wagProviders={null}
    />,
  )
  expect(screen.getByText(t.principalWagPoliciesUnavailable)).toBeTruthy()
  await chooseSelectValue(screen.getByLabelText('Operation'), 'op-read')
  await chooseSearchOption('Assign to', 'bob')
  fireEvent.click(screen.getByRole('button', { name: 'Assign' }))
  await waitFor(() => expect(bodies).toHaveLength(1))
  expect(bodies[0].writes?.[0]).toEqual({
    ...operation('op-read'),
    subject_type: 'user',
    subject_id: 'u2',
  })
})
