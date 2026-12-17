import { screen } from '@testing-library/react'
import { expect, it } from 'bun:test'
import { renderWithRouter } from '../../test/renderWithRouter'
import type { AdminAgent, McpResourceServer } from '../../types'
import { AdminAgentResourcesPage } from './AdminAgentResourcesPage'

const agent: AdminAgent = {
  id: 'a1',
  tenant_id: 't',
  name: 'Assistant',
  owner_user_id: 'u1',
  kind: 'autonomous',
  status: 'active',
  client_ids: ['auth-client'],
  created_at: '',
}
const server: McpResourceServer = {
  id: 's1',
  tenant_id: 't',
  name: 'Documents',
  resource: 'https://docs.example',
  scopes: ['read', 'write'],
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
        impact: { changes: 'none', personal_data: false },
      },
    },
    {
      resource_type: 'idmagic_mcp_operation',
      relation: 'invoke',
      scopes: ['write'],
      tool: { name: 'delete_document', display_name: 'Delete documents' },
    },
  ],
}
const stageTuple = (relation: string, subjectID = 'a1') => ({
  resource_type: 'idmagic_mcp_operation',
  resource_id: 's1',
  relation,
  subject_type: 'agent',
  subject_id: subjectID,
})

//spec:covers REQ-IDMANAGEMENT-106: Agent に直接付けた段階と含むツールを示し、割当を変える操作を置かず接続先の画面へ案内する
it('shows the direct stage per connection and links to the connection page without editing', async () => {
  await renderWithRouter(
    <AdminAgentResourcesPage
      agent={agent}
      resourceServers={[server]}
      tuples={[stageTuple('use_read'), stageTuple('use_all', 'other-agent')]}
    />,
  )
  const row = screen.getByRole('row', { name: /Documents/ })
  expect(row.textContent).toContain('Read only')
  expect(row.textContent).toContain('Read documents')
  // 変更度のないツールは「すべて」にだけ含まれるので、読み取りの段階には出ない。
  expect(row.textContent).not.toContain('Delete documents')
  expect(
    screen.getByRole('link', { name: 'Open the connection page' }).getAttribute('href'),
  ).toEndWith('/admin/mcp-resource-servers/s1')
  expect(screen.queryByRole('checkbox')).toBeNull()
  expect(screen.queryByRole('button', { name: /Save|Edit/ })).toBeNull()
})

it('says there is no direct assignment when only other agents are assigned', async () => {
  await renderWithRouter(
    <AdminAgentResourcesPage
      agent={agent}
      resourceServers={[server]}
      tuples={[stageTuple('use_all', 'other-agent')]}
    />,
  )
  expect(screen.getByText('No assignments are made directly to this agent.')).toBeTruthy()
})
