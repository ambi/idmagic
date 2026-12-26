import { fireEvent, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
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
      'client_id',
      'downstream_resource',
      'downstream_scopes',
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

  //spec:covers REQ-OAUTH2-143: 空にした承認と交換の設定を、解除の値で送る。
  it('clears the exchange settings that were emptied', async () => {
    const saved = recordUpdates()
    await renderWithRouter(
      <AdminMcpResourceServerEditPage
        csrfToken="csrf"
        resourceServer={{
          ...resourceServer,
          client_id: 'gateway',
          downstream: { resource: 'https://upstream.example/mcp', scopes: ['mcp'] },
        }}
      />,
    )
    for (const label of [
      t.exchangeClientLabel,
      t.downstreamResourceLabel,
      t.downstreamScopesLabel,
    ]) {
      fireEvent.change(screen.getByLabelText(label), { target: { value: '' } })
    }
    fireEvent.click(screen.getByRole('button', { name: t.update }))
    await waitFor(() =>
      expect(saved).toEqual([
        { name: 'Example MCP', state: 'active', client_id: '', downstream: null },
      ]),
    )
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
