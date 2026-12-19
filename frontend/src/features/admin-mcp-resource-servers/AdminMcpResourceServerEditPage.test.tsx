import { chooseSelectValue } from '../../test/select'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import type { McpResourceServer } from '../../types'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import { AdminMcpResourceServerEditPage } from './AdminMcpResourceServerEditPage'

const t = adminMcpResourceServersDictionary.en

const response = (status: number, body: unknown = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
})

const resourceServer: McpResourceServer = {
  tenant_id: 'tenant-1',
  id: 'resource-server-1',
  resource: 'https://mcp.example.com',
  name: 'Example MCP',
  scopes: ['files:read', 'files:write'],
  state: 'active',
  created_at: '2026-07-20T00:00:00Z',
  updated_at: '2026-07-20T00:00:00Z',
}

const managedServer = (gatewayRules: NonNullable<McpResourceServer['hosting']>['gateway_rules']) =>
  ({
    ...resourceServer,
    scopes: [],
    hosting: {
      upstream_url: 'https://upstream.example/mcp',
      authentication: 'token_exchange',
      gateway_rules: gatewayRules,
    },
  }) satisfies McpResourceServer

const discovery = (items: unknown[]) => ({
  client_id: 'urn:idmagic:mcp-tool-discovery',
  metadata: {
    status: 'found',
    authorization_servers: ['https://idp.example/realms/default'],
    scopes_supported: ['mcp.read', 'files:read', 'files:admin'],
    issuer_trusted: true,
  },
  tools: { status: 'fetched', complete: true, items },
})

describe('AdminMcpResourceServerEditPage', () => {
  const originalLocation = window.location
  afterEach(() => restoreGlobals())

  it('locks the resource URI field and updates the resource server', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    stubGlobal(
      'fetch',
      mock((url: string) =>
        Promise.resolve(
          url.includes('/api/admin/v1/mcp-resource-servers/resource-server-1')
            ? response(200, { ...resourceServer, name: 'Renamed MCP' })
            : response(200, { applications: [] }),
        ),
      ),
    )
    await renderWithRouter(
      <AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={resourceServer} />,
    )

    expect(screen.getByLabelText(t.resourceLabel)).toBeDisabled()

    fireEvent.change(screen.getByLabelText(t.nameLabel), { target: { value: 'Renamed MCP' } })
    fireEvent.click(screen.getByRole('button', { name: t.update }))

    await waitFor(() =>
      expect(fetch).toHaveBeenCalledWith(
        expect.stringContaining('/api/admin/v1/mcp-resource-servers/resource-server-1'),
        expect.objectContaining({ method: 'PATCH' }),
      ),
    )
    await waitFor(() =>
      expect(window.location.assign).toHaveBeenCalledWith('/admin/mcp-resource-servers'),
    )
  })

  // routedFetch はアプリケーションの一覧と MCP サーバーからの取得に応答し、保存の要求を記録する。
  function routedFetch(save: ReturnType<typeof response>, discovered: unknown = discovery([])) {
    const saved: unknown[] = []
    stubGlobal(
      'fetch',
      mock((url: string, init?: RequestInit) => {
        if (url.includes('/tool-discovery')) return Promise.resolve(response(200, discovered))
        if (url.includes('/api/admin/v1/applications')) {
          return Promise.resolve(
            response(200, {
              applications: [
                {
                  id: 'app-1',
                  name: 'Docs gateway',
                  kind: 'service',
                  protocol: { type: 'oidc', client_id: 'rs-client' },
                },
              ],
            }),
          )
        }
        saved.push(JSON.parse(String(init?.body)))
        return Promise.resolve(save)
      }),
    )
    return saved
  }

  it('sends the evaluation client and rules and refuses rules that are not a JSON array', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const saved = routedFetch(response(200, resourceServer))
    await renderWithRouter(
      <AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={resourceServer} />,
    )

    fireEvent.click(screen.getByLabelText(t.evaluatorLabel))
    await screen.findByRole('option', { name: 'Docs gateway' })
    expect(screen.queryByRole('option', { name: t.evaluatorNew })).toBeNull()
    await chooseSelectValue(screen.getByLabelText(t.evaluatorLabel), 'rs-client')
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
          name: resourceServer.name,
          scopes: resourceServer.scopes,
          scope_hints: {},
          client_id: 'rs-client',
          access_rules: rules,
          state: 'active',
          downstream: null,
        },
      ]),
    )
  })

  //spec:covers REQ-OAUTH2-064: 段階のスコープを登録のスコープに入れさせない。
  it('refuses tier scopes in the registered scopes', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const saved = routedFetch(response(200, resourceServer))
    await renderWithRouter(
      <AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={resourceServer} />,
    )

    fireEvent.change(screen.getByLabelText(t.scopesLabel), {
      target: { value: 'files:read mcp.write' },
    })
    expect(await screen.findByText(t.scopesTierReserved)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: t.update })).toBeDisabled()
    expect(saved).toHaveLength(0)
  })

  //spec:covers REQ-OAUTH2-117: 保存済みの上流の宛先を詳細設定に示して更新し、欄を空にすると null を送って除く。
  it('edits the upstream destination and clears it with null', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const withDownstream: McpResourceServer = {
      ...resourceServer,
      client_id: 'rs-client',
      downstream: { resource: 'https://storage.example.com/mcp', scopes: ['files.read'] },
    }
    const saved = routedFetch(response(200, withDownstream))
    const view = await renderWithRouter(
      <AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={withDownstream} />,
    )

    expect(screen.getByLabelText(t.downstreamResource)).toHaveValue(
      'https://storage.example.com/mcp',
    )
    fireEvent.change(screen.getByLabelText(t.downstreamScopes), {
      target: { value: 'files.read files.write' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.update }))
    await waitFor(() => expect(saved).toHaveLength(1))
    expect((saved[0] as { downstream: unknown }).downstream).toEqual({
      resource: 'https://storage.example.com/mcp',
      scopes: ['files.read', 'files.write'],
    })
    // 保存に成功すると一覧へ移るので、除く操作は開き直した画面で行う。
    view.unmount()
    await renderWithRouter(
      <AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={withDownstream} />,
    )

    fireEvent.change(screen.getByLabelText(t.downstreamResource), { target: { value: '' } })
    fireEvent.change(screen.getByLabelText(t.downstreamScopes), { target: { value: '' } })
    fireEvent.click(screen.getByRole('button', { name: t.update }))
    await waitFor(() => expect(saved).toHaveLength(2))
    expect((saved[1] as { downstream: unknown }).downstream).toBeNull()
  })

  //spec:covers REQ-OAUTH2-095: MCP サーバーからの取得の後、登録にも段階のスコープにもないメタデータのスコープを出所付きの候補にし、選んだものだけを保存する。取得したツールは注釈から提案した変更度とともに示し、セルフホスト型では規則へ加える操作を置かない。
  it('offers metadata scopes and shows fetched tools with suggested impacts', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const saved = routedFetch(
      response(200, resourceServer),
      discovery([
        { name: 'search', title: 'Search', read_only_hint: true, suggested_impact: 'none' },
      ]),
    )
    await renderWithRouter(
      <AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={resourceServer} />,
    )

    fireEvent.click(screen.getByRole('button', { name: t.discoverFetch }))
    expect(await screen.findByText(t.discoverMetadataFound)).toBeInTheDocument()
    expect(screen.getByText(t.discoverScopeSource)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: `${t.discoverAddScope} mcp.read` })).toBeNull()
    expect(screen.queryByRole('button', { name: `${t.discoverAddScope} files:read` })).toBeNull()
    expect(screen.getByText('Search')).toBeInTheDocument()
    expect(
      screen.getByText(t.discoverSuggestedImpact.replace('{impact}', t.toolImpactNone)),
    ).toBeInTheDocument()
    expect(screen.getByText(t.discoverToolsSelfHostedHelp)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: `${t.discoverAddTool} search` })).toBeNull()

    fireEvent.click(screen.getByRole('button', { name: `${t.discoverAddScope} files:admin` }))
    expect(screen.queryByRole('button', { name: `${t.discoverAddScope} files:admin` })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: t.update }))
    await waitFor(() =>
      expect(saved).toEqual([
        expect.objectContaining({ scopes: ['files:read', 'files:write', 'files:admin'] }),
      ]),
    )
  })

  //spec:covers REQ-OAUTH2-095: 一覧を取得できないときは理由と、MCP サーバーの運用者が許可する一覧取得用の client_id を示す。
  it('explains why tools were not fetched', async () => {
    routedFetch(response(200, resourceServer), {
      ...discovery([]),
      tools: { status: 'unauthorized' },
    })
    await renderWithRouter(
      <AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={resourceServer} />,
    )
    fireEvent.click(screen.getByRole('button', { name: t.discoverFetch }))
    expect(await screen.findByText(t.discoverToolsUnauthorized)).toBeInTheDocument()
    expect(screen.getByText('urn:idmagic:mcp-tool-discovery')).toBeInTheDocument()
  })

  //spec:covers REQ-OAUTH2-123: 取得の候補を選ぶと、注釈から提案した変更度を初期値にして規則へ加え、規則にあるツールには加える操作を置かない。
  it('adds a fetched tool to the managed rules with the suggested impact', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const server = managedServer({ tools: { read_document: { impact: 'none' } } })
    const saved = routedFetch(
      response(200, server),
      discovery([
        { name: 'read_document', read_only_hint: true, suggested_impact: 'none' },
        { name: 'update_document', destructive_hint: false, suggested_impact: 'reversible' },
        { name: 'delete_document', suggested_impact: 'irreversible' },
      ]),
    )
    await renderWithRouter(
      <AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={server} />,
    )

    fireEvent.click(screen.getByRole('button', { name: t.discoverFetch }))
    expect(await screen.findByText(t.discoverToolsManagedHelp)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: `${t.discoverAddTool} read_document` })).toBeNull()
    expect(screen.getByText(t.discoverToolInRules)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: `${t.discoverAddTool} update_document` }))
    expect(
      screen.queryByRole('button', { name: `${t.discoverAddTool} update_document` }),
    ).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: t.update }))

    await waitFor(() => expect(saved).toHaveLength(1))
    expect((saved[0] as Partial<McpResourceServer>).hosting?.gateway_rules).toEqual({
      tools: { read_document: { impact: 'none' }, update_document: { impact: 'reversible' } },
    })
  })

  //spec:covers REQ-OAUTH2-123: ツール名を入力して規則へ加え、同じ名前を拒み、変更度を空にしたツールは「すべて」にだけ含まれると示し、ツールを規則から除ける。
  it('adds tools by name, refuses duplicates, and explains a missing impact', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const server = managedServer({
      tools: { read_document: { impact: 'none' }, purge: { impact: 'irreversible' } },
    })
    const saved = routedFetch(response(200, server))
    await renderWithRouter(
      <AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={server} />,
    )

    expect(screen.queryByText(t.toolImpactUnsetHelp)).toBeNull()
    const name = screen.getByLabelText(t.toolName)
    fireEvent.change(name, { target: { value: 'read_document' } })
    expect(screen.getByText(t.toolNameDuplicate)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: t.ruleAdd })).toBeDisabled()
    fireEvent.change(name, { target: { value: 'archive' } })
    fireEvent.click(screen.getByRole('button', { name: t.ruleAdd }))
    expect(name).toHaveValue('')
    expect(screen.getByText(t.toolImpactUnsetHelp)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: `${t.ruleRemove} purge` }))
    fireEvent.click(screen.getByRole('button', { name: t.update }))

    await waitFor(() => expect(saved).toHaveLength(1))
    expect((saved[0] as Partial<McpResourceServer>).hosting?.gateway_rules).toEqual({
      tools: { archive: {}, read_document: { impact: 'none' } },
    })
  })

  //spec:covers REQ-OAUTH2-123: 保存したバージョンを示し、承認の併用を止め、Gateway の規則を hosting に送る。
  it('edits managed Gateway rules and keeps existing limits', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const published = managedServer({
      version: 'a'.repeat(64),
      tools: {
        delete_document: {
          impact: 'irreversible',
          deny_when: 'false',
          require_approval_when: 'arguments.amount > 100',
          limits: [{ by: ['agent'], max_requests: 10, window_seconds: 60 }],
        },
      },
    })
    const saved = routedFetch(response(200, published))
    await renderWithRouter(
      <AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={published} />,
    )

    expect(screen.getByLabelText(t.ruleLimitMaxRequests)).toHaveValue(10)
    expect(screen.getByText('a'.repeat(64))).toBeInTheDocument()
    fireEvent.click(screen.getByLabelText(t.ruleApproval))
    const condition = screen.getByLabelText(t.ruleRequireApprovalWhen)
    expect(condition).toHaveAttribute('aria-invalid', 'true')
    expect(condition.getAttribute('aria-describedby')?.split(' ')).toContain(
      screen.getByText(t.approvalConditionConflict).id,
    )
    expect(screen.getByRole('button', { name: t.update })).toBeDisabled()

    fireEvent.change(condition, { target: { value: '' } })
    fireEvent.change(screen.getByLabelText(t.ruleDenyWhen), { target: { value: '' } })
    expect(screen.queryByText(t.approvalConditionConflict)).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: t.update }))

    await waitFor(() => expect(saved).toHaveLength(1))
    const request = saved[0] as Partial<McpResourceServer>
    expect(request.access_rules).toEqual([])
    expect(request.hosting?.gateway_rules).toEqual({
      tools: {
        delete_document: {
          impact: 'irreversible',
          require_approval: true,
          limits: [{ by: ['agent'], max_requests: 10, window_seconds: 60 }],
        },
      },
    })
  })

  //spec:covers REQ-OAUTH2-123: セルフホスト型では Gateway の編集欄を表示しない。
  it('keeps the rules editor out of self-hosted settings', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    routedFetch(response(200, resourceServer))
    await renderWithRouter(
      <AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={resourceServer} />,
    )

    expect(screen.queryByLabelText(t.ruleApproval)).toBeNull()
    expect(screen.queryByText(t.gatewayRules)).toBeNull()
  })

  it('shows an error and keeps the form when updating fails', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(400, { message: 'Could not update the resource.' }))),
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
