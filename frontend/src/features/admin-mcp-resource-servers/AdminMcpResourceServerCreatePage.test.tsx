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

  //spec:covers REQ-OAUTH2-052, REQ-OAUTH2-064: 接続先は Gateway の項目を入力せず登録できる。
  it('registers a connection without gateway inputs', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const calls: unknown[] = []
    stubGlobal(
      'fetch',
      mock((url: string, init?: RequestInit) => {
        calls.push([url, init?.method, JSON.parse(String(init?.body))])
        return Promise.resolve(Response.json({ id: 'resource-server-1' }, { status: 201 }))
      }),
    )
    await renderWithRouter(<AdminMcpResourceServerCreatePage csrfToken="csrf" />)
    fill()
    expect(screen.getByLabelText(t.dpopRequiredLabel)).toHaveTextContent(t.dpopRequired)
    await chooseSelectValue(screen.getByLabelText(t.dpopRequiredLabel), 'false')
    expect(screen.getByLabelText(t.accessTokenTTLLabel)).toHaveValue('600')
    fireEvent.change(screen.getByLabelText(t.accessTokenTTLLabel), { target: { value: '59' } })
    expect(screen.getByRole('button', { name: t.register })).toBeDisabled()
    fireEvent.change(screen.getByLabelText(t.accessTokenTTLLabel), { target: { value: '60' } })
    for (const label of [
      t.hostingMode,
      t.evaluatorLabel,
      t.upstreamURL,
      t.downstreamResource,
      t.toolName,
    ]) {
      expect(screen.queryByLabelText(label)).toBeNull()
    }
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
          state: 'active',
        },
      ],
    ])
  })

  it.each(['[null]', '[{"scopes":{}}]', '[{"resource_type":{}}]'])(
    'keeps invalid rule JSON editable: %s',
    async (value) => {
      await renderWithRouter(<AdminMcpResourceServerCreatePage csrfToken="csrf" />)
      fireEvent.change(screen.getByLabelText(t.scopesLabel), { target: { value: 'tools:read' } })
      fireEvent.change(screen.getByLabelText(t.accessRulesLabel), { target: { value } })
      expect(screen.getByLabelText(t.accessRulesLabel)).toHaveValue(value)
      expect(screen.getByText(t.accessRulesUnreadable)).toBeInTheDocument()
      fireEvent.change(screen.getByLabelText(t.accessRulesLabel), { target: { value: '[]' } })
      expect(screen.getByRole('button', { name: t.relationRuleAdd })).toBeInTheDocument()
    },
  )

  //spec:covers WCAG22-LABELS-ERRORS: 入力された URL と規則の問題を欄に示す。
  it('rejects a resource with a fragment and access rules that are not JSON', async () => {
    const fetchMock = mock(() => Promise.resolve(Response.json([])))
    stubGlobal('fetch', fetchMock)
    await renderWithRouter(<AdminMcpResourceServerCreatePage csrfToken="csrf" />)
    fill()
    const resource = screen.getByLabelText(t.resourceLabel)
    fireEvent.change(resource, { target: { value: 'https://mcp.example.com/#tools' } })
    expect(resource).toHaveAccessibleDescription(
      'Enter a URL without a # fragment, such as https://mcp.example.com/.',
    )
    fireEvent.change(resource, { target: { value: 'https://mcp.example.com/' } })
    const rules = screen.getByLabelText(t.accessRulesLabel)
    fireEvent.change(rules, { target: { value: '[{' } })
    expect(rules).toHaveAccessibleDescription(t.accessRulesInvalidError)
    const register = screen.getByRole('button', { name: t.register })
    expect(register).toBeDisabled()
    fireEvent.submit(register.closest('form') as HTMLFormElement)
    expect(fetchMock).not.toHaveBeenCalled()
  })

  //spec:covers REQ-OAUTH2-064: 関係の規則で一つの登録スコープを使う。
  it('hides per-rule scope choices while only one scope exists', async () => {
    await renderWithRouter(<AdminMcpResourceServerCreatePage csrfToken="csrf" />)
    fireEvent.change(screen.getByLabelText(t.scopesLabel), { target: { value: 'files:read' } })
    fireEvent.click(screen.getByRole('button', { name: t.relationRuleAdd }))
    expect(screen.queryByLabelText(t.ruleScopes)).toBeNull()
  })
})
