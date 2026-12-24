import { fireEvent, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import { chooseSelectValue } from '../../test/select'
import type { McpResourceServer } from '../../types'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import { AdminMcpResourceServerEditPage } from './AdminMcpResourceServerEditPage'

const t = adminMcpResourceServersDictionary.en
const resourceServer: McpResourceServer = {
  tenant_id: 'tenant-1',
  id: 'resource-server-1',
  resource: 'https://mcp.example.com',
  name: 'Example MCP',
  access_token_ttl_seconds: 60,
  dpop_bound_access_tokens_required: false,
  scopes: ['files:read', 'files:write'],
  state: 'active',
  created_at: '2026-07-20T00:00:00Z',
  updated_at: '2026-07-20T00:00:00Z',
}

describe('AdminMcpResourceServerEditPage', () => {
  const originalLocation = window.location
  afterEach(() => restoreGlobals())

  //spec:covers REQ-OAUTH2-140, REQ-OAUTH2-064: ツール以外の操作の規則は編集画面の行で編集し、JSON の欄と折りたたみの入れ子を持たない。サーバーが拒む行は保存する前に示す。
  it('locks the resource URL, edits operation rules as rows and updates the resource server', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const saved: unknown[] = []
    stubGlobal(
      'fetch',
      mock((_url: string, init?: RequestInit) => {
        saved.push(JSON.parse(String(init?.body)))
        return Promise.resolve(Response.json(resourceServer))
      }),
    )
    await renderWithRouter(
      <AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={resourceServer} />,
    )
    expect(screen.getByLabelText(t.resourceLabel)).toBeDisabled()
    expect(screen.getByLabelText(t.dpopRequiredLabel)).toHaveTextContent(t.dpopNotRequired)
    await chooseSelectValue(screen.getByLabelText(t.dpopRequiredLabel), 'true')
    expect(screen.getByLabelText(t.accessTokenTTLLabel)).toHaveValue('60')
    fireEvent.change(screen.getByLabelText(t.accessTokenTTLLabel), { target: { value: '120' } })
    for (const label of [
      t.gatewayClientLabel,
      t.connectionMethod,
      t.hostingMode,
      t.downstreamResource,
      t.upstreamURL,
      t.toolName,
    ]) {
      expect(screen.queryByLabelText(label)).toBeNull()
    }
    fireEvent.change(screen.getByLabelText(t.nameLabel), { target: { value: 'Renamed MCP' } })
    expect(document.querySelector('textarea, details details')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: t.relationRuleAdd }))
    const update = screen.getByRole('button', { name: t.update })
    expect(update).toBeDisabled()
    const type = screen.getByLabelText(t.ruleResourceType)
    fireEvent.change(screen.getByLabelText(t.ruleRelation), { target: { value: 'viewer' } })
    fireEvent.change(type, { target: { value: 'Document' } })
    expect(type).toHaveAccessibleDescription(t.ruleNameInvalid)
    fireEvent.change(type, { target: { value: 'idmagic_mcp_method' } })
    expect(type).toHaveAccessibleDescription(t.ruleNameReserved)
    fireEvent.change(type, { target: { value: 'document' } })
    expect(type).not.toHaveAttribute('aria-invalid')
    fireEvent.click(screen.getByRole('checkbox', { name: 'files:read' }))
    fireEvent.click(screen.getByRole('checkbox', { name: 'files:write' }))
    expect(screen.getByText(t.ruleScopesRequired)).toBeInTheDocument()
    expect(update).toBeDisabled()
    fireEvent.click(screen.getByRole('checkbox', { name: 'files:read' }))
    const rules = [{ resource_type: 'document', relation: 'viewer', scopes: ['files:read'] }]
    fireEvent.click(update)
    await waitFor(() =>
      expect(saved).toEqual([
        {
          name: 'Renamed MCP',
          access_token_ttl_seconds: 120,
          dpop_bound_access_tokens_required: true,
          scopes: resourceServer.scopes,
          scope_hints: {},
          access_rules: rules,
          state: 'active',
        },
      ]),
    )
    expect(window.location.assign).toHaveBeenCalledWith('/admin/mcp-resource-servers')
  })

  //spec:covers REQ-OAUTH2-064: 同じ対象の種類と関係の組、登録から外したスコープを持つ規則を保存させない。
  it('refuses duplicate rules and scopes that are no longer registered', async () => {
    const rule = { resource_type: 'document', relation: 'viewer', scopes: ['files:write'] }
    await renderWithRouter(
      <AdminMcpResourceServerEditPage
        csrfToken="csrf"
        resourceServer={{ ...resourceServer, access_rules: [rule, rule] }}
      />,
    )
    const update = screen.getByRole('button', { name: t.update })
    expect(screen.getByText(t.ruleDuplicate)).toBeInTheDocument()
    expect(update).toBeDisabled()
    fireEvent.click(screen.getAllByRole('button', { name: t.ruleRemove })[1]!)
    expect(update).toBeEnabled()
    fireEvent.change(screen.getByLabelText(t.scopesLabel), { target: { value: 'files:read' } })
    expect(screen.getByText(t.ruleScopeUnregistered)).toBeInTheDocument()
    expect(update).toBeDisabled()
    fireEvent.click(screen.getByRole('checkbox', { name: 'files:write' }))
    fireEvent.click(screen.getByRole('checkbox', { name: 'files:read' }))
    expect(update).toBeEnabled()
  })

  //spec:covers REQ-OAUTH2-064: 段階のスコープを登録のスコープに入れさせない。
  it('refuses tier scopes in the registered scopes', async () => {
    const fetchMock = mock(() => Promise.resolve(Response.json(resourceServer)))
    stubGlobal('fetch', fetchMock)
    await renderWithRouter(
      <AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={resourceServer} />,
    )
    fireEvent.change(screen.getByLabelText(t.scopesLabel), {
      target: { value: 'files:read mcp.write' },
    })
    expect(await screen.findByText(t.scopesTierReserved)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: t.update })).toBeDisabled()
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('shows an error and keeps the form when updating fails', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    stubGlobal(
      'fetch',
      mock(() =>
        Promise.resolve(
          Response.json({ message: 'Could not update the resource.' }, { status: 400 }),
        ),
      ),
    )
    await renderWithRouter(
      <AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={resourceServer} />,
    )
    fireEvent.change(screen.getByLabelText(t.nameLabel), { target: { value: 'Renamed MCP' } })
    fireEvent.click(screen.getByRole('button', { name: t.update }))
    expect(await screen.findByText('Could not update the resource.')).toBeInTheDocument()
    expect(window.location.assign).not.toHaveBeenCalled()
  })
})
