import type { McpResourceServerResponse } from '../../types'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import { AdminMcpResourceServerEditPage } from './AdminMcpResourceServerEditPage'

const t = adminMcpResourceServersDictionary.en
const resourceServer: McpResourceServerResponse = {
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
    expect(window.location.assign).toHaveBeenCalledWith(
      '/admin/mcp-resource-servers/resource-server-1',
    )
    expect(form.querySelector('details')).not.toHaveAttribute('open')
  })

  //spec:covers REQ-OAUTH2-145: スコープと説明を変えたときは、残したスコープの説明だけを送る。
  it('sends the descriptions of the remaining scopes', async () => {
    const saved = recordUpdates()
    await renderWithRouter(
      <AdminMcpResourceServerEditPage
        csrfToken="csrf"
        resourceServer={{
          ...resourceServer,
          scope_descriptions: { 'files:read': { ja: '読む' }, 'files:write': { ja: '書く' } },
        }}
      />,
    )
    fireEvent.change(screen.getByLabelText(t.scopesLabel), { target: { value: 'files:read' } })
    fireEvent.change(screen.getByLabelText(`files:read: ${t.scopeDescriptionEn}`), {
      target: { value: 'Read' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.update }))
    await waitFor(() =>
      expect(saved).toEqual([
        {
          name: 'Example MCP',
          state: 'active',
          scopes: ['files:read'],
          scope_descriptions: { 'files:read': { ja: '読む', en: 'Read' } },
        },
      ]),
    )
  })

  //spec:covers REQ-OAUTH2-143: 保存済みの連携の設定は開いて示し、空にすると解除の値で送る。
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
    expect(document.querySelector('details')).toHaveAttribute('open')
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

  //spec:covers REQ-OAUTH2-143: 交換先はクライアントとスコープがそろうまで保存させず、そろえば三つの値を送る。
  it('requires the client and the scopes of an exchange destination', async () => {
    const saved = recordUpdates()
    await renderWithRouter(
      <AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={resourceServer} />,
    )
    const update = screen.getByRole('button', { name: t.update })
    const enter = (label: string, value: string) =>
      fireEvent.change(screen.getByLabelText(label), { target: { value } })
    enter(t.downstreamResourceLabel, 'https://upstream.example/mcp')
    expect(update).toBeDisabled()
    enter(t.exchangeClientLabel, 'gateway')
    expect(update).toBeDisabled()
    enter(t.downstreamScopesLabel, 'mcp')
    fireEvent.click(update)
    await waitFor(() =>
      expect(saved).toEqual([
        {
          name: 'Example MCP',
          state: 'active',
          client_id: 'gateway',
          downstream: { resource: 'https://upstream.example/mcp', scopes: ['mcp'] },
        },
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
