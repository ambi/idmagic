import { fireEvent, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import { AdminMcpResourceServerCreatePage } from './AdminMcpResourceServerCreatePage'

const t = adminMcpResourceServersDictionary.en

describe('AdminMcpResourceServerCreatePage', () => {
  const originalLocation = window.location
  afterEach(() => restoreGlobals())

  function fill(resource = 'https://mcp.example.com') {
    fireEvent.change(screen.getByLabelText(t.nameLabel), { target: { value: 'Example MCP' } })
    fireEvent.change(screen.getByLabelText(t.resourceLabel), { target: { value: resource } })
  }

  //spec:covers REQ-OAUTH2-052, REQ-OAUTH2-143, REQ-OAUTH2-133, REQ-OAUTH2-137: 名前、URL、スコープと、閉じた詳細設定の承認と交換の欄を示し、入力しない項目を送らずに登録し、ユーザーとエージェントの割当を決める画面を開く。
  it('registers a server from a name, a URL and optional scopes', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const calls: unknown[] = []
    stubGlobal(
      'fetch',
      mock((_url: string, init?: RequestInit) => {
        calls.push(JSON.parse(String(init?.body)))
        return Promise.resolve(Response.json({ id: 'resource-server-1' }, { status: 201 }))
      }),
    )
    await renderWithRouter(<AdminMcpResourceServerCreatePage csrfToken="csrf" />)
    const form = screen.getByLabelText(t.nameLabel).closest('form') as HTMLFormElement
    expect([...form.querySelectorAll('input, select, textarea')].map((item) => item.id)).toEqual([
      'name',
      'resource',
      'scopes',
      'client_id',
      'downstream_resource',
      'downstream_scopes',
    ])
    expect(form.querySelector('details')).not.toHaveAttribute('open')
    fill()
    fireEvent.change(screen.getByLabelText(t.scopesLabel), {
      target: { value: 'docs.read docs.write' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.register }))
    await waitFor(() =>
      expect(window.location.assign).toHaveBeenCalledWith(
        '/admin/mcp-resource-servers/resource-server-1',
      ),
    )
    expect(calls).toEqual([
      {
        name: 'Example MCP',
        resource: 'https://mcp.example.com',
        scopes: ['docs.read', 'docs.write'],
      },
    ])
  })

  //spec:covers REQ-OAUTH2-143: 交換先はクライアントとスコープがそろうまで登録させず、そろえば三つの値を送る。
  it('requires the client and the scopes of an exchange destination', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const calls: unknown[] = []
    stubGlobal(
      'fetch',
      mock((_url: string, init?: RequestInit) => {
        calls.push(JSON.parse(String(init?.body)))
        return Promise.resolve(Response.json({ id: 'resource-server-1' }, { status: 201 }))
      }),
    )
    await renderWithRouter(<AdminMcpResourceServerCreatePage csrfToken="csrf" />)
    fill()
    const register = screen.getByRole('button', { name: t.register })
    const enter = (label: string, value: string) =>
      fireEvent.change(screen.getByLabelText(label), { target: { value } })
    enter(t.downstreamResourceLabel, 'https://upstream.example/mcp')
    expect(register).toBeDisabled()
    enter(t.exchangeClientLabel, 'gateway')
    expect(register).toBeDisabled()
    enter(t.downstreamScopesLabel, 'mcp')
    fireEvent.click(register)
    await waitFor(() =>
      expect(calls).toEqual([
        {
          name: 'Example MCP',
          resource: 'https://mcp.example.com',
          scopes: [],
          client_id: 'gateway',
          downstream: { resource: 'https://upstream.example/mcp', scopes: ['mcp'] },
        },
      ]),
    )
  })

  //spec:covers WCAG22-LABELS-ERRORS: 入力された URL の問題を欄に示す。
  it('rejects a resource with a fragment', async () => {
    const fetchMock = mock(() => Promise.resolve(Response.json([])))
    stubGlobal('fetch', fetchMock)
    await renderWithRouter(<AdminMcpResourceServerCreatePage csrfToken="csrf" />)
    fill('https://mcp.example.com/#tools')
    expect(screen.getByLabelText(t.resourceLabel)).toHaveAccessibleDescription(
      'Enter a URL without a # fragment, such as https://mcp.example.com/.',
    )
    const register = screen.getByRole('button', { name: t.register })
    expect(register).toBeDisabled()
    fireEvent.submit(register.closest('form') as HTMLFormElement)
    expect(fetchMock).not.toHaveBeenCalled()
  })
})
