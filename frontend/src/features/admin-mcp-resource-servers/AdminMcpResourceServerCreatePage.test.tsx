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

  //spec:covers REQ-OAUTH2-052, REQ-OAUTH2-143, REQ-OAUTH2-133, REQ-OAUTH2-137: 名前、URL、スコープだけを示して登録し、ユーザーとエージェントの割当を決める画面を開く。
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
    ])
    fill()
    fireEvent.change(screen.getByLabelText(t.scopesLabel), {
      target: { value: 'docs.read docs.write' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.register }))
    await waitFor(() =>
      expect(window.location.assign).toHaveBeenCalledWith(
        '/admin/mcp-resource-servers/resource-server-1/assignments',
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

  //spec:covers REQ-OAUTH2-145: 入力したスコープごとに説明の欄を示し、書いた説明だけを送る。
  it('registers the descriptions shown on the consent screen', async () => {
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
    fireEvent.change(screen.getByLabelText(t.scopesLabel), {
      target: { value: 'docs.read docs.write' },
    })
    fireEvent.change(screen.getByLabelText(`docs.read: ${t.scopeDescriptionJa}`), {
      target: { value: '文書を読む' },
    })
    expect(screen.getByLabelText(`docs.write: ${t.scopeDescriptionEn}`)).toHaveValue('')
    fireEvent.click(screen.getByRole('button', { name: t.register }))
    await waitFor(() => expect(calls).toHaveLength(1))
    expect(calls[0]).toMatchObject({ scope_descriptions: { 'docs.read': { ja: '文書を読む' } } })
  })

  //spec:covers REQ-OAUTH2-144: 取得したスコープを入力済みの欄に加え、公開されていなければ手入力を案内し、失敗しても入力を保つ。
  it.each([
    [{ scopes: ['docs.read', 'docs.write'] }, 200, 'docs.read docs.write', t.scopesDiscovered],
    [{ scopes: [] }, 200, 'docs.read', t.scopesNotDeclared],
    [
      { type: 'urn:idmagic:error:mcp_server_metadata_invalid' },
      400,
      'docs.read',
      t.scopesDiscoveryFailed,
    ],
  ])('reads the scopes that the server publishes: %j', async (body, status, scopes, message) => {
    const calls: { url: string; body: unknown }[] = []
    stubGlobal(
      'fetch',
      mock((url: string, init?: RequestInit) => {
        calls.push({ url, body: JSON.parse(String(init?.body)) })
        return Promise.resolve(Response.json(body, { status }))
      }),
    )
    await renderWithRouter(<AdminMcpResourceServerCreatePage csrfToken="csrf" />)
    const discover = screen.getByRole('button', { name: t.discoverScopes })
    expect(discover).toBeDisabled()
    fill()
    fireEvent.change(screen.getByLabelText(t.scopesLabel), { target: { value: 'docs.read' } })
    fireEvent.click(discover)
    expect(await screen.findByText(message)).toBeInTheDocument()
    expect(screen.getByLabelText(t.scopesLabel)).toHaveValue(scopes)
    expect(calls).toEqual([
      {
        url: expect.stringMatching(/\/api\/admin\/v1\/mcp-resource-servers\/metadata$/),
        body: { resource: 'https://mcp.example.com' },
      },
    ])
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
