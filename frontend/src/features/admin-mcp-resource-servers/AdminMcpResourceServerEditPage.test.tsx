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
  scopes: ['mcp.read', 'mcp.write'],
  state: 'active',
  created_at: '2026-07-20T00:00:00Z',
  updated_at: '2026-07-20T00:00:00Z',
}

describe('AdminMcpResourceServerEditPage', () => {
  const originalLocation = window.location
  afterEach(() => restoreGlobals())

  it('locks the resource URI field and updates the resource server', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    stubGlobal(
      'fetch',
      mock((url: string) =>
        Promise.resolve(
          url.includes('/api/admin/v1/mcp-resource-servers/resource-server-1') &&
            !url.includes('tool-catalog')
            ? response(200, { ...resourceServer, name: 'Renamed MCP' })
            : response(200, { tools: [], complete: false, applications: [] }),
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

  // routedFetch は一覧とカタログの読み込みに応答し、保存の要求を記録する。
  function routedFetch(
    save: ReturnType<typeof response>,
    catalog: unknown = { tools: [], complete: false },
  ) {
    const saved: unknown[] = []
    stubGlobal(
      'fetch',
      mock((url: string, init?: RequestInit) => {
        if (url.includes('/tool-catalog')) return Promise.resolve(response(200, catalog))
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

    const rules = [{ resource_type: 'document', relation: 'viewer', scopes: ['mcp.read'] }]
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

  //spec:covers REQ-OAUTH2-087: ゲートウェイが報告した宛先と登録の宛先が異なれば、片方だけの値も含めて両方を警告に示し、一致するときとカタログがないときは示さない。
  it('warns when the gateway reports a different upstream destination', async () => {
    const destination = 'https://storage.example.com/mcp'
    const withDownstream: McpResourceServer = {
      ...resourceServer,
      client_id: 'rs-client',
      downstream: { resource: destination, scopes: ['files.read'] },
    }
    const received = { tools: [], complete: true, received_at: '2026-12-01T00:00:00Z' }
    const cases: [McpResourceServer, unknown, boolean][] = [
      [withDownstream, { ...received, downstream_resource: 'https://other.example.com/mcp' }, true],
      [withDownstream, received, true],
      [resourceServer, { ...received, downstream_resource: destination }, true],
      [withDownstream, { ...received, downstream_resource: destination }, false],
      [withDownstream, { tools: [], complete: false }, false],
    ]
    for (const [server, catalog, warns] of cases) {
      routedFetch(response(200, server), catalog)
      const view = await renderWithRouter(
        <AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={server} />,
      )
      // カタログを読み終えてから、警告の有無を確かめる。
      const loaded = (catalog as { received_at?: string }).received_at
      await screen.findByText(loaded ? /List received/ : t.catalogNone)
      if (warns) {
        const alert = await screen.findByText(t.downstreamMismatchTitle)
        expect(alert.parentElement).toHaveTextContent(
          (catalog as { downstream_resource?: string }).downstream_resource ??
            t.downstreamMismatchNone,
        )
        expect(alert.parentElement).toHaveTextContent(
          server.downstream?.resource ?? t.downstreamMismatchNone,
        )
      } else {
        expect(screen.queryByText(t.downstreamMismatchTitle)).toBeNull()
      }
      view.unmount()
    }
  })

  //spec:covers REQ-OAUTH2-095: MCP サーバーからの取得の後、登録にないメタデータのスコープを出所付きの候補にし、選んだものだけを保存し、取得した一覧をカタログとして読み直す。
  it('fetches from the MCP server and offers metadata scopes as candidates until chosen', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    let discovered = false
    const saved: unknown[] = []
    stubGlobal(
      'fetch',
      mock((url: string, init?: RequestInit) => {
        if (url.includes('/tool-discovery')) {
          discovered = true
          return Promise.resolve(
            response(200, {
              client_id: 'urn:idmagic:mcp-tool-discovery',
              metadata: {
                status: 'found',
                authorization_servers: ['https://idp.example/realms/default'],
                scopes_supported: ['mcp.read', 'files:read'],
                issuer_trusted: true,
              },
              tools: { status: 'fetched', count: 1, complete: true },
            }),
          )
        }
        if (url.includes('/tool-catalog')) {
          return Promise.resolve(
            response(
              200,
              discovered
                ? {
                    tools: [{ name: 'search', title: 'Search' }],
                    complete: true,
                    received_at: '2026-11-19T00:00:00Z',
                  }
                : { tools: [], complete: false },
            ),
          )
        }
        if (url.includes('/api/admin/v1/applications')) {
          return Promise.resolve(response(200, { applications: [] }))
        }
        saved.push(JSON.parse(String(init?.body)))
        return Promise.resolve(response(200, resourceServer))
      }),
    )
    await renderWithRouter(
      <AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={resourceServer} />,
    )

    fireEvent.click(screen.getByRole('button', { name: t.discoverFetch }))
    expect(await screen.findByText(t.discoverMetadataFound)).toBeInTheDocument()
    expect(screen.getByText(t.discoverScopeSource)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: `${t.discoverAddScope} mcp.read` })).toBeNull()
    expect(await screen.findByText('Search')).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: `${t.discoverAddScope} files:read` }))
    expect(screen.queryByRole('button', { name: `${t.discoverAddScope} files:read` })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: t.update }))
    await waitFor(() =>
      expect(saved).toEqual([
        expect.objectContaining({ scopes: ['mcp.read', 'mcp.write', 'files:read'] }),
      ]),
    )
  })

  //spec:covers REQ-OAUTH2-095: 一覧を取得できないときは理由と、MCP サーバーの運用者が許可する一覧取得用の client_id を示す。マネージド型には取得の操作を示さない。
  it('explains why tools were not fetched and hides the action for managed registrations', async () => {
    stubGlobal(
      'fetch',
      mock((url: string) =>
        Promise.resolve(
          url.includes('/tool-discovery')
            ? response(200, {
                client_id: 'urn:idmagic:mcp-tool-discovery',
                metadata: {
                  status: 'found',
                  authorization_servers: ['https://idp.example/realms/default'],
                  issuer_trusted: true,
                },
                tools: { status: 'unauthorized' },
              })
            : response(200, { tools: [], complete: false, applications: [] }),
        ),
      ),
    )
    const { unmount } = await renderWithRouter(
      <AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={resourceServer} />,
    )
    fireEvent.click(screen.getByRole('button', { name: t.discoverFetch }))
    expect(await screen.findByText(t.discoverToolsUnauthorized)).toBeInTheDocument()
    expect(screen.getByText('urn:idmagic:mcp-tool-discovery')).toBeInTheDocument()
    unmount()

    await renderWithRouter(
      <AdminMcpResourceServerEditPage
        csrfToken="csrf"
        resourceServer={{
          ...resourceServer,
          hosting: {
            upstream_url: 'https://upstream.example/mcp',
            authentication: 'token_exchange',
          },
        }}
      />,
    )
    expect(screen.queryByRole('button', { name: t.discoverFetch })).toBeNull()
  })

  //spec:covers REQ-OAUTH2-087: カタログのツールは選ぶまで公開されず、選ぶと名前と表示名を入れた行になる。完全なカタログにない公開中のツールは削除せずに示す。
  it('publishes a catalog tool only when chosen and flags published tools missing from a complete catalog', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const published = {
      ...resourceServer,
      scopes: ['mcp'],
      access_rules: [
        {
          resource_type: 'idmagic_mcp_operation',
          relation: 'invoke',
          scopes: ['mcp'],
          tool: { id: 'op-1', name: 'archive_document', display_name: 'Archive' },
        },
      ],
    }
    const saved = routedFetch(response(200, published), {
      complete: true,
      received_at: '2026-11-03T09:00:00Z',
      tools: [
        {
          name: 'read_document',
          title: 'Read documents',
          description: '<b>reads</b>',
          arguments: ['document_id'],
        },
        { name: 'delete_document' },
      ],
    })
    await renderWithRouter(
      <AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={published} />,
    )

    expect(await screen.findByText('Read documents')).toBeInTheDocument()
    expect(screen.getByText('<b>reads</b>')).toBeInTheDocument()
    expect(
      screen.getByText(t.catalogMissing.replace('{names}', 'archive_document')),
    ).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: `${t.catalogPublish} read_document` }))
    expect(
      screen.getByRole('button', { name: `${t.catalogPublish} delete_document` }),
    ).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: t.update }))

    await waitFor(() => expect(saved).toHaveLength(1))
    const rules = (
      saved[0] as {
        access_rules: { tool?: { name: string; display_name: string }; scopes: string[] }[]
      }
    ).access_rules
    expect(rules.map((rule) => rule.tool?.name)).toEqual(['archive_document', 'read_document'])
    expect(rules[1]).toMatchObject({
      scopes: ['mcp'],
      tool: { name: 'read_document', display_name: 'Read documents' },
    })
  })

  //spec:covers REQ-OAUTH2-087: 前回の一覧からの追加、削除、定義変更を、公開中かどうかと変更前の定義とともに示し、表示だけでは保存しない。
  it('shows changes since the previous catalog', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const published = {
      ...resourceServer,
      scopes: ['mcp'],
      access_rules: ['read_document', 'delete_document'].map((name, index) => ({
        resource_type: 'idmagic_mcp_operation',
        relation: 'invoke',
        scopes: ['mcp'],
        tool: { id: `op-${index}`, name, display_name: name },
      })),
    }
    const saved = routedFetch(response(200, published), {
      complete: true,
      received_at: '2026-11-04T09:00:00Z',
      tools: [
        { name: 'read_document', description: 'sends documents outside', arguments: ['id', 'to'] },
        { name: 'write_document' },
      ],
      changes: {
        changed_at: '2026-11-04T08:00:00Z',
        added: ['write_document'],
        removed: ['delete_document'],
        modified: [
          {
            name: 'read_document',
            fields: ['description', 'arguments'],
            previous: { name: 'read_document', description: 'reads documents', arguments: ['id'] },
          },
        ],
      },
    })
    await renderWithRouter(
      <AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={published} />,
    )

    const changes = await screen.findByRole('region', { name: t.changesHeading })
    const within = (text: string) => changes.querySelector(`[data-change="${text}"]`)
    expect(within('added')?.textContent).toContain('write_document')
    expect(within('removed')?.textContent).toContain('delete_document')
    expect(within('removed')?.textContent).toContain(t.catalogPublished)
    const modified = within('modified')?.textContent ?? ''
    expect(modified).toContain('read_document')
    expect(modified).toContain(`${t.changeFieldDescription}, ${t.changeFieldArguments}`)
    expect(modified).toContain(
      t.changesPreviousDescription.replace('{description}', 'reads documents'),
    )
    expect(modified).toContain(t.changesPreviousArguments.replace('{arguments}', 'id'))
    expect(modified).toContain(t.catalogPublished)
    expect(saved).toHaveLength(0)
  })

  //spec:covers REQ-OAUTH2-090: 行で承認を求めると明細の種類の不足を示して保存させず、入力欄のない項目を保ち、条件を空にすると除く。
  it('edits approval and conditions in the rule row and keeps other fields', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const published = {
      ...resourceServer,
      scopes: ['mcp'],
      access_rules: [
        {
          resource_type: 'idmagic_mcp_operation',
          relation: 'invoke',
          scopes: ['mcp'],
          tool: { id: 'op-1', name: 'delete_document', display_name: 'Delete' },
          condition: { deny_when: 'false', version: 'v1' },
          limits: [{ by: ['agent' as const], max_requests: 10, window_seconds: 60 }],
        },
      ],
    }
    const saved = routedFetch(response(200, published))
    await renderWithRouter(
      <AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={published} />,
    )

    expect(screen.getByLabelText(t.ruleLimitMaxRequests)).toHaveValue(10)
    fireEvent.click(screen.getByLabelText(t.ruleApproval))
    const detailType = screen.getByLabelText(t.ruleDetailType)
    expect(detailType).toHaveAttribute('aria-invalid', 'true')
    expect(detailType.getAttribute('aria-describedby')?.split(' ')).toContain(
      screen.getByText(t.detailTypeRequired).id,
    )
    expect(screen.getByRole('button', { name: t.update })).toBeDisabled()

    fireEvent.change(detailType, { target: { value: 'document_deletion' } })
    fireEvent.change(screen.getByLabelText(t.ruleDenyWhen), { target: { value: '' } })
    expect(screen.queryByText(t.detailTypeRequired)).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: t.update }))

    await waitFor(() => expect(saved).toHaveLength(1))
    expect((saved[0] as { access_rules: unknown[] }).access_rules).toEqual([
      {
        resource_type: 'idmagic_mcp_operation',
        relation: 'invoke',
        scopes: ['mcp'],
        tool: { id: 'op-1', name: 'delete_document', display_name: 'Delete' },
        limits: [{ by: ['agent'], max_requests: 10, window_seconds: 60 }],
        requires_approved_operation: true,
        authorization_detail_type: 'document_deletion',
      },
    ])
  })

  //spec:covers REQ-OAUTH2-090: 入力欄で表せない型の制約は読み取り専用に示し、行の編集で失わない。
  it('shows constraints that the fields cannot represent as read-only JSON', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const odd = {
      ...resourceServer,
      scopes: ['mcp'],
      access_rules: [
        {
          resource_type: 'idmagic_mcp_operation',
          relation: 'invoke',
          scopes: ['mcp'],
          tool: { name: 'read_document', display_name: 'Read' },
          limits: [{ by: ['tenant'], max_requests: 1, window_seconds: 60 }],
        },
      ],
    } as unknown as McpResourceServer
    const saved = routedFetch(response(200, odd))
    await renderWithRouter(<AdminMcpResourceServerEditPage csrfToken="csrf" resourceServer={odd} />)

    expect(screen.getByText(t.ruleConstraintsUnreadable)).toBeInTheDocument()
    expect(screen.queryByLabelText(t.ruleApproval)).toBeNull()
    fireEvent.change(screen.getByLabelText(t.toolDisplayName), { target: { value: 'Read docs' } })
    fireEvent.click(screen.getByRole('button', { name: t.update }))

    await waitFor(() => expect(saved).toHaveLength(1))
    expect((saved[0] as { access_rules: { limits: unknown }[] }).access_rules[0]?.limits).toEqual([
      { by: ['tenant'], max_requests: 1, window_seconds: 60 },
    ])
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
