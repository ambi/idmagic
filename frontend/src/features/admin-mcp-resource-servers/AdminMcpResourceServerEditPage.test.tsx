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

  function recordUpdates() {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const saved: unknown[] = []
    stubGlobal(
      'fetch',
      mock((_url: string, init?: RequestInit) => {
        saved.push(JSON.parse(String(init?.body)))
        return Promise.resolve(Response.json(resourceServer))
      }),
    )
    return saved
  }

  //spec:covers REQ-OAUTH2-133, REQ-OAUTH2-137: 有効期間と DPoP の欄を持たず、送らないことで保存済みの値を維持する。
  it('updates the name without touching the settings that are not shown', async () => {
    const saved = recordUpdates()
    await renderWithRouter(
      <AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={resourceServer} />,
    )
    const form = screen.getByLabelText(t.nameLabel).closest('form') as HTMLFormElement
    expect([...form.querySelectorAll('label')].map((item) => item.getAttribute('for'))).toEqual([
      'name',
      'resource',
      'state',
      'scopes',
    ])
    expect(screen.getByLabelText(t.resourceLabel)).toBeDisabled()
    fireEvent.change(screen.getByLabelText(t.nameLabel), { target: { value: 'Renamed MCP' } })
    fireEvent.click(screen.getByRole('button', { name: t.update }))
    await waitFor(() => expect(saved).toEqual([{ name: 'Renamed MCP', state: 'active' }]))
    expect(window.location.assign).toHaveBeenCalledWith('/admin/mcp-resource-servers')
  })

  //spec:covers REQ-OAUTH2-097: スコープを減らしたときは、API で登録した影響度を残したスコープの分だけ引き継ぐ。
  it('keeps the hints of the remaining scopes', async () => {
    const saved = recordUpdates()
    const read = { changes: 'none' as const, personal_data: false }
    await renderWithRouter(
      <AdminMcpResourceServerEditPage
        csrfToken="csrf"
        resourceServer={{
          ...resourceServer,
          scope_hints: {
            'files:read': read,
            'files:write': { changes: 'reversible', personal_data: false },
          },
        }}
      />,
    )
    fireEvent.change(screen.getByLabelText(t.scopesLabel), { target: { value: 'files:read' } })
    fireEvent.click(screen.getByRole('button', { name: t.update }))
    await waitFor(() =>
      expect(saved).toEqual([
        {
          name: 'Example MCP',
          state: 'active',
          scopes: ['files:read'],
          scope_hints: { 'files:read': read },
        },
      ]),
    )
  })

  //spec:covers REQ-OAUTH2-140: IdMagic が中継する MCP サーバーでは名前と URL を変えさせず、ゲートウェイ コンソールへ案内する。
  it('sends relayed servers to the gateway console', async () => {
    const saved = recordUpdates()
    await renderWithRouter(
      <AdminMcpResourceServerEditPage
        csrfToken="csrf"
        resourceServer={{ ...resourceServer, gateway_id: 'gw', gateway_hosting: 'managed' }}
      />,
    )
    expect(screen.getByLabelText(t.nameLabel)).toBeDisabled()
    expect(screen.getByLabelText(t.resourceLabel)).toBeDisabled()
    expect(screen.queryByLabelText(t.scopesLabel)).toBeNull()
    expect(screen.getByRole('link', { name: t.openInGateway })).toHaveAttribute(
      'href',
      '/gateway/servers/resource-server-1',
    )
    await chooseSelectValue(screen.getByLabelText(t.stateLabel), 'disabled')
    fireEvent.click(screen.getByRole('button', { name: t.update }))
    await waitFor(() => expect(saved).toEqual([{ state: 'disabled' }]))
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
