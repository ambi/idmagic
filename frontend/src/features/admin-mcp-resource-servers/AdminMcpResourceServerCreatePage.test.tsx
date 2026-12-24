import { fireEvent, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import { chooseSelectValue } from '../../test/select'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import { AdminMcpResourceServerCreatePage } from './AdminMcpResourceServerCreatePage'

const t = adminMcpResourceServersDictionary.en

describe('AdminMcpResourceServerCreatePage', () => {
  const originalLocation = window.location
  afterEach(() => restoreGlobals())

  function fill() {
    fireEvent.change(screen.getByLabelText(t.resourceLabel), {
      target: { value: 'https://mcp.example.com' },
    })
    fireEvent.change(screen.getByLabelText(t.nameLabel), { target: { value: 'Example MCP' } })
  }

  // recordCreations は接続先の作成の本文を記録し、外部サービスの一覧には一件を返す。
  function recordCreations() {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const calls: unknown[] = []
    stubGlobal(
      'fetch',
      mock((url: string, init?: RequestInit) => {
        if (url.includes('/upstream-oauth/connectors')) {
          return Promise.resolve(Response.json({ items: [{ id: 'connector-1', name: 'GitHub' }] }))
        }
        calls.push([url, init?.method, JSON.parse(String(init?.body))])
        return Promise.resolve(Response.json({ id: 'resource-server-1' }, { status: 201 }))
      }),
    )
    return calls
  }

  // visibleFields は、閉じた折りたたみの外にある入力欄の名前を画面の順に返す。
  function visibleFields(form: HTMLFormElement) {
    return [...form.querySelectorAll('label')]
      .filter((label) => !label.closest('details:not([open])'))
      .map((label) => label.firstChild?.textContent)
  }

  //spec:covers REQ-OAUTH2-140: 直接接続で最初に見える欄は名前、接続方法、リソース URL、スコープだけで、中継を選ぶと公開パス、上流の URL、認証の方式、ツールが加わり、ツール以外の操作の規則と折りたたみの入れ子を持たない。
  it('shows only the fields that the connection method needs', async () => {
    recordCreations()
    await renderWithRouter(<AdminMcpResourceServerCreatePage csrfToken="csrf" />)
    const form = screen.getByLabelText(t.nameLabel).closest('form') as HTMLFormElement
    expect(visibleFields(form)).toEqual([
      t.nameLabel,
      t.connectionMethod,
      t.resourceLabel,
      t.scopesLabel,
    ])
    await chooseSelectValue(screen.getByLabelText(t.connectionMethod), 'relay')
    expect(visibleFields(form)).toEqual([
      t.nameLabel,
      t.connectionMethod,
      t.publicPath,
      t.upstreamURL,
      t.upstreamAuthentication,
      t.upstreamType,
      t.toolName,
      t.scopesLabel,
    ])
    expect(form.querySelector('details details')).toBeNull()
    expect(screen.queryByText(t.operationsHeading)).toBeNull()
    expect(form.querySelector('textarea')).toBeNull()
  })

  //spec:covers REQ-OAUTH2-052, REQ-OAUTH2-064, REQ-OAUTH2-133, REQ-OAUTH2-137: 直接接続の接続先は中継の項目を送らずに登録できる。
  it('registers a direct connection', async () => {
    const calls = recordCreations()
    await renderWithRouter(<AdminMcpResourceServerCreatePage csrfToken="csrf" />)
    fill()
    expect(screen.getByLabelText(t.dpopRequiredLabel)).toHaveTextContent(t.dpopRequired)
    await chooseSelectValue(screen.getByLabelText(t.dpopRequiredLabel), 'false')
    expect(screen.getByLabelText(t.accessTokenTTLLabel)).toHaveValue('600')
    fireEvent.change(screen.getByLabelText(t.accessTokenTTLLabel), { target: { value: '59' } })
    expect(screen.getByRole('button', { name: t.register })).toBeDisabled()
    fireEvent.change(screen.getByLabelText(t.accessTokenTTLLabel), { target: { value: '60' } })
    fireEvent.change(screen.getByLabelText(t.scopesLabel), {
      target: { value: 'files:read, files:write profile' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.register }))
    await waitFor(() =>
      expect(window.location.assign).toHaveBeenCalledWith(
        '/admin/mcp-resource-servers/resource-server-1',
      ),
    )
    expect(calls).toEqual([
      [
        expect.stringContaining('/api/admin/v1/mcp-resource-servers'),
        'POST',
        {
          resource: 'https://mcp.example.com',
          name: 'Example MCP',
          access_token_ttl_seconds: 60,
          dpop_bound_access_tokens_required: false,
          scopes: ['files:read', 'files:write', 'profile'],
          scope_hints: {},
        },
      ],
    ])
  })

  //spec:covers REQ-OAUTH2-140: 公開パスから決まる公開 URL を示し、上流とツールの規則を接続先と一つの要求で送る。
  it('registers a relayed connection with one request', async () => {
    const calls = recordCreations()
    await renderWithRouter(<AdminMcpResourceServerCreatePage csrfToken="csrf" />)
    fill()
    await chooseSelectValue(screen.getByLabelText(t.connectionMethod), 'relay')
    fireEvent.change(screen.getByLabelText(t.publicPath), { target: { value: 'Bad_Path' } })
    expect(screen.getByLabelText(t.publicPath)).toHaveAccessibleDescription(t.publicPathInvalid)
    fireEvent.change(screen.getByLabelText(t.publicPath), { target: { value: 'wiki' } })
    expect(screen.getByText(/\/mcp\/wiki$/)).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText(t.upstreamURL), {
      target: { value: 'https://wiki.example/mcp' },
    })
    fireEvent.change(screen.getByLabelText(t.toolName), { target: { value: 'read_page' } })
    fireEvent.click(screen.getByRole('button', { name: t.ruleAdd }))
    await chooseSelectValue(screen.getByLabelText(t.toolImpact), 'none')
    fireEvent.click(screen.getByRole('button', { name: t.register }))
    await waitFor(() => expect(window.location.assign).toHaveBeenCalled())
    expect(calls).toEqual([
      [
        expect.stringContaining('/api/admin/v1/mcp-resource-servers'),
        'POST',
        {
          name: 'Example MCP',
          access_token_ttl_seconds: 600,
          dpop_bound_access_tokens_required: true,
          scopes: [],
          scope_hints: {},
          relay: {
            path: 'wiki',
            upstream_url: 'https://wiki.example/mcp',
            authentication: 'token_exchange',
            allowed_origins: [],
            gateway_rules: { tools: { read_page: { impact: 'none' } } },
          },
        },
      ],
    ])
  })

  //spec:covers REQ-OAUTH2-140, REQ-OAUTH2-091: 外部サービスの資格情報を使う中継では、登録した外部サービスを名前で選ばせる。
  it('chooses the external service by name', async () => {
    const calls = recordCreations()
    await renderWithRouter(<AdminMcpResourceServerCreatePage csrfToken="csrf" />)
    fill()
    await chooseSelectValue(screen.getByLabelText(t.connectionMethod), 'relay')
    fireEvent.change(screen.getByLabelText(t.publicPath), { target: { value: 'code' } })
    fireEvent.change(screen.getByLabelText(t.upstreamURL), {
      target: { value: 'https://code.example/mcp' },
    })
    await chooseSelectValue(screen.getByLabelText(t.upstreamAuthentication), 'upstream_oauth')
    expect(screen.getByRole('button', { name: t.register })).toBeDisabled()
    await chooseSelectValue(screen.getByLabelText(t.connectorLabel), 'connector-1')
    expect(screen.getByLabelText(t.connectorLabel)).toHaveTextContent('GitHub')
    fireEvent.click(screen.getByRole('button', { name: t.register }))
    await waitFor(() => expect(calls).toHaveLength(1))
    expect(calls[0]).toMatchObject([
      expect.anything(),
      'POST',
      { relay: { authentication: 'upstream_oauth', connector_id: 'connector-1' } },
    ])
  })

  //spec:covers WCAG22-LABELS-ERRORS: 入力された URL の問題を欄に示す。
  it('rejects a resource with a fragment', async () => {
    const fetchMock = mock(() => Promise.resolve(Response.json([])))
    stubGlobal('fetch', fetchMock)
    await renderWithRouter(<AdminMcpResourceServerCreatePage csrfToken="csrf" />)
    fill()
    const resource = screen.getByLabelText(t.resourceLabel)
    fireEvent.change(resource, { target: { value: 'https://mcp.example.com/#tools' } })
    expect(resource).toHaveAccessibleDescription(
      'Enter a URL without a # fragment, such as https://mcp.example.com/.',
    )
    const register = screen.getByRole('button', { name: t.register })
    expect(register).toBeDisabled()
    fireEvent.submit(register.closest('form') as HTMLFormElement)
    expect(fetchMock).not.toHaveBeenCalled()
  })
})
