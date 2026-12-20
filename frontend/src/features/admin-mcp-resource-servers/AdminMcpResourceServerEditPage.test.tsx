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

  it('locks the resource URI, validates rules and updates the resource server', async () => {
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
      t.evaluatorLabel,
      t.hostingMode,
      t.downstreamResource,
      t.upstreamURL,
      t.toolName,
    ]) {
      expect(screen.queryByLabelText(label)).toBeNull()
    }
    fireEvent.change(screen.getByLabelText(t.nameLabel), { target: { value: 'Renamed MCP' } })
    fireEvent.change(screen.getByLabelText(t.accessRulesLabel), { target: { value: '{}' } })
    fireEvent.click(screen.getByRole('button', { name: t.update }))
    expect(await screen.findByText(t.accessRulesInvalidError)).toBeInTheDocument()
    expect(saved).toHaveLength(0)
    const rules = [{ resource_type: 'document', relation: 'viewer', scopes: ['files:read'] }]
    fireEvent.change(screen.getByLabelText(t.accessRulesLabel), {
      target: { value: JSON.stringify(rules) },
    })
    fireEvent.click(screen.getByRole('button', { name: t.update }))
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
