import { chooseSelectValue } from '../../test/select'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import { AdminMcpResourceServerCreatePage } from './AdminMcpResourceServerCreatePage'

const t = adminMcpResourceServersDictionary.en

const response = (status: number, body: unknown = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
})

describe('AdminMcpResourceServerCreatePage', () => {
  const originalLocation = window.location
  afterEach(() => restoreGlobals())

  //spec:covers REQ-OAUTH2-091: マネージド型では上流だけを入力し、公開 URL を示して配置用の秘密を表示しない。
  it('registers a managed gateway and shows its public URL without deployment credentials', async () => {
    const calls: { url: string; method: string; body?: Record<string, unknown> }[] = []
    const publicURL = 'https://idmagic.example/mcp/managed'
    stubGlobal(
      'fetch',
      mock((url: string, init?: RequestInit) => {
        const method = init?.method ?? 'GET'
        const body = init?.body ? JSON.parse(String(init.body)) : undefined
        calls.push({ url, method, body })
        if (method === 'GET') return Promise.resolve(response(200, { applications: [] }))
        if (url.endsWith('/applications'))
          return Promise.resolve(
            response(201, {
              application: { id: 'managed-app' },
              client_id: 'internal-evaluator',
              client_secret: 'must-stay-hidden',
            }),
          )
        if (method === 'PATCH') return Promise.resolve(response(200))
        return Promise.resolve(
          response(201, {
            id: 'managed',
            name: 'Managed documents',
            resource: publicURL,
            scopes: ['mcp'],
            client_id: 'internal-evaluator',
            hosting: body.hosting,
            gateway_dpop_jwk: { kty: 'RSA', n: 'public', e: 'AQAB' },
            state: 'active',
          }),
        )
      }),
    )
    await renderWithRouter(<AdminMcpResourceServerCreatePage csrfToken="csrf" />)
    await chooseSelectValue(screen.getByLabelText(t.hostingMode), 'managed')
    expect(screen.queryByLabelText(t.resourceLabel)).not.toBeInTheDocument()
    expect(screen.queryByLabelText(t.connectorID)).not.toBeInTheDocument()
    await chooseSelectValue(screen.getByLabelText(t.upstreamAuthentication), 'token_vault')
    expect(screen.getByLabelText(t.connectorID)).toBeInTheDocument()
    await chooseSelectValue(screen.getByLabelText(t.upstreamAuthentication), 'token_exchange')
    fireEvent.change(screen.getByLabelText(t.nameLabel), { target: { value: 'Managed documents' } })
    fireEvent.change(screen.getByLabelText(t.upstreamURL), {
      target: { value: 'https://upstream.example/mcp' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.register }))
    await waitFor(() => expect(screen.getByText(publicURL)).toBeInTheDocument())
    expect(screen.queryByText('must-stay-hidden')).not.toBeInTheDocument()
    expect(screen.queryByText(t.resultConfig)).not.toBeInTheDocument()
    expect(screen.getByText(t.exchangeBypassHelp)).toBeInTheDocument()
    const registration = calls.find(
      (call) => call.url.endsWith('/mcp-resource-servers') && call.method === 'POST',
    )
    expect(registration?.body?.resource).toBeUndefined()
    expect(registration?.body?.hosting).toEqual({
      upstream_url: 'https://upstream.example/mcp',
      authentication: 'token_exchange',
      allowed_origins: [],
      gateway_rules: { tools: {} },
    })
    expect(calls.find((call) => call.method === 'PATCH')?.body?.grant_types).toContain(
      'urn:ietf:params:oauth:grant-type:token-exchange',
    )
  })

  it.each(['[null]', '[{"scopes":{}}]', '[{"resource_type":{}}]'])(
    'keeps invalid rule JSON editable: %s',
    async (value) => {
      await renderWithRouter(<AdminMcpResourceServerCreatePage csrfToken="csrf" />)
      fireEvent.click(screen.getByText(t.scopesAdvanced))
      fireEvent.change(screen.getByLabelText(t.scopesLabel), { target: { value: 'tools:read' } })

      fireEvent.change(screen.getByLabelText(t.accessRulesLabel), { target: { value } })

      expect(screen.getByLabelText(t.accessRulesLabel)).toHaveValue(value)
      expect(screen.getByText(t.accessRulesUnreadable)).toBeInTheDocument()
      fireEvent.change(screen.getByLabelText(t.accessRulesLabel), { target: { value: '[]' } })
      expect(screen.getByRole('button', { name: t.relationRuleAdd })).toBeInTheDocument()
    },
  )

  function openScopes() {
    fireEvent.click(screen.getByText(t.scopesAdvanced))
  }

  function fill(name = 'Example MCP') {
    fireEvent.change(screen.getByLabelText(t.resourceLabel), {
      target: { value: 'https://mcp.example.com' },
    })
    fireEvent.change(screen.getByLabelText(t.nameLabel), { target: { value: name } })
  }

  // routedFetch は URL と方法ごとに応答を返し、呼び出しを記録する。
  function routedFetch(serverResponses: ReturnType<typeof response>[]) {
    const calls: { url: string; method: string; body?: unknown }[] = []
    const fetchMock = mock((url: string, init?: RequestInit) => {
      const method = init?.method ?? 'GET'
      calls.push({ url, method, body: init?.body ? JSON.parse(String(init.body)) : undefined })
      if (url.includes('/api/admin/v1/applications') && method === 'GET') {
        return Promise.resolve(
          response(200, {
            applications: [
              {
                id: 'app-1',
                name: 'Existing gateway',
                kind: 'service',
                protocol: { type: 'oidc', client_id: 'existing-client' },
              },
              {
                id: 'app-2',
                name: 'Web app',
                kind: 'federated',
                protocol: { type: 'oidc', client_id: 'web-client' },
              },
            ],
          }),
        )
      }
      if (url.includes('/api/admin/v1/applications') && method === 'POST') {
        return Promise.resolve(
          response(201, {
            application: { id: 'app-3' },
            client_id: 'new-client',
            client_secret: 'new-secret',
          }),
        )
      }
      return Promise.resolve(serverResponses.shift() ?? response(500))
    })
    stubGlobal('fetch', fetchMock)
    return calls
  }

  const created = response(201, {
    id: 'resource-server-1',
    resource: 'https://mcp.example.com',
    name: 'Example MCP',
    scopes: [],
    state: 'active',
  })

  //spec:covers WCAG22-LABELS-ERRORS: サーバーが拒む resource と JSON でないアクセス規則を欄のエラー文で示し、登録しないこと
  it('rejects a resource with a fragment and access rules that are not JSON', async () => {
    const fetchMock = mock(() => Promise.resolve(response(200, [])))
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
    const writes = fetchMock.mock.calls.filter(
      (call) => (call as unknown as [string, RequestInit?])[1]?.method === 'POST',
    )
    expect(writes).toEqual([])
  })

  it('splits comma and whitespace separated scopes when registering', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const calls = routedFetch([created])
    await renderWithRouter(<AdminMcpResourceServerCreatePage csrfToken="csrf" />)

    fill()
    await chooseSelectValue(screen.getByLabelText(t.evaluatorLabel), '')
    openScopes()
    fireEvent.change(screen.getByLabelText(t.scopesLabel), {
      target: { value: 'files:read,  files:write profile' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.register }))

    await waitFor(() =>
      expect(window.location.assign).toHaveBeenCalledWith('/admin/mcp-resource-servers'),
    )
    expect(calls.find((call) => call.url.includes('mcp-resource-servers'))?.body).toEqual({
      resource: 'https://mcp.example.com',
      name: 'Example MCP',
      scopes: ['files:read', 'files:write', 'profile'],
      scope_hints: {},
      state: 'active',
    })
  })

  //spec:covers REQ-OAUTH2-088: 評価用のクライアントを同じ送信で作成して束縛し、シークレットと、段階の説明と規則のひな形を含む Gateway の設定を示す。client_id とスコープは入力しない。
  it('creates and binds a new evaluation client and shows the gateway configuration', async () => {
    const calls = routedFetch([created])
    await renderWithRouter(<AdminMcpResourceServerCreatePage csrfToken="csrf" />)

    fill()
    expect(
      screen.getByText(/add and bind a new evaluation client "Example MCP Gateway"/),
    ).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: t.register }))

    expect(await screen.findByText(t.resultHeading)).toBeInTheDocument()
    const application = calls.find(
      (call) => call.url.includes('/applications') && call.method === 'POST',
    )
    expect(application?.body).toEqual({ name: 'Example MCP Gateway', type: 'service' })
    expect(calls.find((call) => call.url.includes('mcp-resource-servers'))?.body).toEqual({
      resource: 'https://mcp.example.com',
      name: 'Example MCP',
      scopes: [],
      client_id: 'new-client',
      scope_hints: {},
      state: 'active',
    })
    expect(document.querySelector('#result-client-secret')).toHaveTextContent('new-secret')
    const config = document.querySelector('#result-gateway-config')?.textContent ?? ''
    expect(config).toContain('resource: https://mcp.example.com')
    expect(config).toContain('client_id: "new-client"')
    expect(config).toContain(
      '# Write a change level (impact) for each tool. none requires mcp.read, reversible requires mcp.write,\n# and irreversible',
    )
    expect(config).toContain('rules:\n  tools:\n    read_document:\n      impact: none')
    expect(config).toContain('    delete_document:\n      impact: irreversible')
    expect(config).not.toContain('new-secret')
    const writeText = mock().mockResolvedValue(undefined)
    const originalClipboard = navigator.clipboard
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } })
    try {
      for (const [label, value] of [
        ['Copy Evaluation client ID', 'new-client'],
        ['Copy Client secret', 'new-secret'],
        ['Copy Gateway configuration file (YAML)', config],
      ]) {
        fireEvent.click(screen.getByRole('button', { name: label }))
        await waitFor(() => expect(writeText).toHaveBeenLastCalledWith(value))
      }
    } finally {
      Object.defineProperty(navigator, 'clipboard', {
        configurable: true,
        value: originalClipboard,
      })
    }
    // セルフホスト型の規則は Gateway の設定にあるので、次は割り当てを行う接続先の画面へ進む。
    expect(screen.getByRole('button', { name: t.resultEdit })).toHaveAttribute(
      'href',
      '/admin/mcp-resource-servers/resource-server-1',
    )
  })

  //spec:covers REQ-OAUTH2-117: 交換の詳細設定で上流の宛先を入力して保存し、予約したスコープを送信前に拒み、設定の例に downstream.resource として示す。
  it('registers the upstream destination and shows it in the gateway configuration', async () => {
    const downstream = { resource: 'https://storage.example.com/mcp', scopes: ['files.read'] }
    const calls = routedFetch([
      response(201, {
        id: 'resource-server-1',
        resource: 'https://mcp.example.com',
        name: 'Example MCP',
        scopes: ['mcp'],
        state: 'active',
        downstream,
      }),
    ])
    await renderWithRouter(<AdminMcpResourceServerCreatePage csrfToken="csrf" />)

    fill()
    fireEvent.click(screen.getByText(t.downstreamAdvanced))
    fireEvent.change(screen.getByLabelText(t.downstreamResource), {
      target: { value: downstream.resource },
    })
    fireEvent.change(screen.getByLabelText(t.downstreamScopes), {
      target: { value: 'files.read offline_access' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.register }))
    expect(await screen.findByText(t.downstreamScopesReserved)).toBeInTheDocument()
    expect(calls.some((call) => call.method === 'POST')).toBe(false)

    fireEvent.change(screen.getByLabelText(t.downstreamScopes), { target: { value: 'files.read' } })
    fireEvent.click(screen.getByRole('button', { name: t.register }))
    expect(await screen.findByText(t.resultHeading)).toBeInTheDocument()
    const registration = calls.find(
      (call) => call.url.endsWith('/mcp-resource-servers') && call.method === 'POST',
    )
    expect((registration?.body as { downstream?: unknown })?.downstream).toEqual(downstream)
    const config = document.querySelector('#result-gateway-config')?.textContent ?? ''
    expect(config).toContain('downstream:\n  resource: https://storage.example.com/mcp')
    expect(config).toContain('dpop_key_file:')
  })

  //spec:covers REQ-OAUTH2-088: 既存のサービスは名前で選び、client_id を入力しない。
  it('binds an existing service chosen by name', async () => {
    const calls = routedFetch([created])
    await renderWithRouter(<AdminMcpResourceServerCreatePage csrfToken="csrf" />)

    fill()
    fireEvent.click(screen.getByLabelText(t.evaluatorLabel))
    await screen.findByRole('option', { name: 'Existing gateway' })
    expect(screen.queryByRole('option', { name: 'Web app' })).toBeNull()
    await chooseSelectValue(screen.getByLabelText(t.evaluatorLabel), 'existing-client')
    fireEvent.click(screen.getByRole('button', { name: t.register }))

    expect(await screen.findByText(t.resultHeading)).toBeInTheDocument()
    expect(calls.some((call) => call.url.includes('/applications') && call.method === 'POST')).toBe(
      false,
    )
    expect(document.querySelector('#result-client-id')).toHaveTextContent('existing-client')
    expect(document.querySelector('#result-client-secret')).toBeNull()
  })

  //spec:covers REQ-OAUTH2-088: 登録だけが失敗したら作成済みのクライアントを保ち、再試行で作り直さない。
  it('keeps the created client and retries only the registration', async () => {
    const calls = routedFetch([
      response(409, { message: 'This resource is already registered.' }),
      created,
    ])
    await renderWithRouter(<AdminMcpResourceServerCreatePage csrfToken="csrf" />)

    fill()
    fireEvent.click(screen.getByRole('button', { name: t.register }))
    expect(await screen.findByText('This resource is already registered.')).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('new-client')

    fireEvent.click(screen.getByRole('button', { name: t.register }))
    expect(await screen.findByText(t.resultHeading)).toBeInTheDocument()
    expect(
      calls.filter((call) => call.url.includes('/applications') && call.method === 'POST'),
    ).toHaveLength(1)
    expect(document.querySelector('#result-client-secret')).toHaveTextContent('new-secret')
  })

  //spec:covers REQ-OAUTH2-064: 関係の規則はスコープが一つなら行ごとの選択を出さず、そのスコープを使う。
  it('hides per-rule scope choices while only one scope exists', async () => {
    await renderWithRouter(<AdminMcpResourceServerCreatePage csrfToken="csrf" />)
    openScopes()
    fireEvent.change(screen.getByLabelText(t.scopesLabel), { target: { value: 'files:read' } })

    fireEvent.click(screen.getByRole('button', { name: t.relationRuleAdd }))
    expect(screen.getByText(t.ruleScopes).closest('fieldset')).not.toBeVisible()
    expect(
      JSON.parse((screen.getByLabelText(t.accessRulesLabel) as HTMLTextAreaElement).value)[0],
    ).toEqual({ resource_type: '', relation: '', scopes: ['files:read'] })
  })

  //spec:covers REQ-OAUTH2-064, REQ-OAUTH2-123: セルフホスト型の登録はツールの規則を持たず、Gateway の規則の欄はマネージド型にだけ示す。
  it('shows the tool rules editor only for managed registrations', async () => {
    await renderWithRouter(<AdminMcpResourceServerCreatePage csrfToken="csrf" />)
    expect(screen.queryByText(t.gatewayRules)).toBeNull()
    expect(document.querySelector('#gateway-tool-name')).toBeNull()

    await chooseSelectValue(screen.getByLabelText(t.hostingMode), 'managed')
    expect(screen.getByText(t.gatewayRules)).toBeInTheDocument()
    expect(screen.getByText(t.gatewayRulesEmpty)).toBeInTheDocument()
  })
})
