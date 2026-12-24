import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import { chooseSelectValue } from '../../test/select'
import type { McpGateway, McpResourceServer, UpstreamOAuthConnector } from '../../types'
import { gatewayConsoleDictionary } from './gatewayConsole.i18n'
import { GatewayAggregationPage } from './GatewayAggregationPage'
import { GatewayAggregationsPage } from './GatewayAggregationsPage'
import { GatewayServerCreatePage } from './GatewayServerCreatePage'
import { GatewayServerPage } from './GatewayServerPage'
import { GatewayServersPage } from './GatewayServersPage'
import { SelfHostedGatewayCreatePage } from './SelfHostedGatewayCreatePage'
import { SelfHostedGatewayPage } from './SelfHostedGatewayPage'
import { SelfHostedGatewaysPage } from './SelfHostedGatewaysPage'
import { serviceTemplates } from './serviceTemplates'

const t = gatewayConsoleDictionary.en
const originalLocation = window.location

const server: McpResourceServer = {
  tenant_id: 'test',
  id: 'rs',
  name: 'Documents',
  resource: 'https://example.com/mcp/documents',
  scopes: [],
  state: 'active',
  created_at: '',
  updated_at: '',
}
const upstream: McpGateway['upstreams'][number] = {
  path: 'documents',
  resource_server_id: 'rs',
  resource: server.resource,
  upstream_url: 'https://upstream.example/mcp',
  authentication: 'token_exchange',
  allowed_origins: ['https://agent.example'],
  gateway_rules: { tools: { read_document: { impact: 'none' } }, version: 'a'.repeat(64) },
}
const gateway: McpGateway = {
  id: 'gw',
  name: 'Gateway',
  hosting: 'managed',
  client_id: 'gateway-client',
  upstreams: [upstream],
  aggregations: [],
  created_at: '',
  updated_at: '',
}
const selfHosted: McpGateway = {
  ...gateway,
  id: 'own',
  name: 'Own gateway',
  hosting: 'self_hosted',
  upstreams: [],
}
const connector: UpstreamOAuthConnector = {
  id: 'c1',
  tenant_id: 'test',
  name: 'GitHub',
  status: 'active',
  authorization_endpoint: 'https://github.com/login/oauth/authorize',
  token_endpoint: 'https://github.com/login/oauth/access_token',
  client_id: 'github-client',
  token_endpoint_auth_method: 'client_secret_post',
  allowed_scopes: ['repo', 'read:user'],
  created_at: '',
  updated_at: '',
} as UpstreamOAuthConnector
const oauthUpstream = {
  ...upstream,
  authentication: 'upstream_oauth' as const,
  connector_id: 'c1',
}

type Call = { method: string; path: string; body?: unknown }

// record は要求を順に記録する。reply が undefined を返した要求には空の一覧を返す。
function record(reply: (call: Call) => Response | undefined = () => undefined) {
  const calls: Call[] = []
  stubGlobal('location', { ...originalLocation, assign: mock() })
  stubGlobal(
    'fetch',
    mock((url: string, init?: RequestInit) => {
      const call: Call = {
        method: init?.method ?? 'GET',
        path: new URL(url, 'https://example.com').pathname.replace(/^.*\/api\/admin\/v1/, ''),
        ...(init?.body ? { body: JSON.parse(String(init.body)) } : {}),
      }
      if (call.method !== 'GET') calls.push(call)
      return Promise.resolve(
        reply(call) ??
          (call.method === 'DELETE'
            ? new Response(null, { status: 204 })
            : Response.json({ items: [], gateways: [], resource_servers: [] })),
      )
    }),
  )
  return calls
}

const type = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } })

afterEach(() => restoreGlobals())

describe('relayed servers', () => {
  //spec:covers REQ-OAUTH2-127, REQ-UPSTREAMOAUTH-019: どの Gateway に載るかを示さず、集約が載せる MCP サーバーは消させず、ほかで使わない外部サービスを上流と接続先の後に消す。
  it('deletes a server, its registration and its unused connector in order', async () => {
    const calls = record((call) => (call.method === 'PATCH' ? Response.json(gateway) : undefined))
    const other = { ...upstream, path: 'wiki', resource_server_id: 'wiki' }
    await renderWithRouter(
      <GatewayServersPage
        csrfToken="csrf"
        gateways={[
          {
            ...gateway,
            upstreams: [oauthUpstream, other],
            aggregations: [
              {
                path: 'all',
                resource_server_id: 'all',
                resource: 'https://example.com/mcp/all',
                members: [{ upstream_path: 'wiki' }],
              },
            ],
          },
          selfHosted,
        ]}
        servers={[server, { ...server, id: 'wiki', name: 'Wiki' }]}
        connectors={[connector]}
      />,
    )
    expect(screen.queryByText('Gateway')).toBeNull()
    expect(screen.queryByText('Own gateway')).toBeNull()
    expect(screen.getByRole('button', { name: `${t.delete}: Wiki` })).toBeDisabled()
    expect(screen.getByText(t.serverAggregated.replace('{paths}', 'all'))).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: `${t.delete}: Documents` }))
    const dialog = await screen.findByRole('dialog', { name: t.deleteServerTitle })
    expect(
      within(dialog).getByText(t.deleteServerConnector.replace('{name}', 'GitHub')),
    ).toBeInTheDocument()
    expect(calls).toEqual([])
    fireEvent.click(within(dialog).getByRole('button', { name: t.delete }))
    await screen.findByText(t.deletedNotice.replace('{name}', 'Documents'))
    const { resource: _resource, ...kept } = other
    expect(calls).toEqual([
      { method: 'PATCH', path: '/mcp-gateways/gw', body: { upstreams: [kept] } },
      { method: 'DELETE', path: '/mcp-resource-servers/rs' },
      { method: 'DELETE', path: '/upstream-oauth/connectors/c1' },
    ])
  })

  it('keeps a connector that another server uses', async () => {
    const calls = record((call) => (call.method === 'PATCH' ? Response.json(gateway) : undefined))
    await renderWithRouter(
      <GatewayServersPage
        csrfToken="csrf"
        gateways={[
          {
            ...gateway,
            upstreams: [oauthUpstream, { ...oauthUpstream, path: 'x', resource_server_id: 'x' }],
          },
        ]}
        servers={[server]}
        connectors={[connector]}
      />,
    )
    fireEvent.click(screen.getByRole('button', { name: `${t.delete}: Documents` }))
    const dialog = await screen.findByRole('dialog', { name: t.deleteServerTitle })
    fireEvent.click(within(dialog).getByRole('button', { name: t.delete }))
    await waitFor(() => expect(calls).toHaveLength(2))
    await screen.findByText(t.deletedNotice.replace('{name}', 'Documents'))
    expect(calls.map((call) => call.path)).not.toContain('/upstream-oauth/connectors/c1')
  })
})

describe('adding a relayed server', () => {
  const render = (connectors: UpstreamOAuthConnector[] = []) =>
    renderWithRouter(<GatewayServerCreatePage csrfToken="csrf" connectors={connectors} />)
  const labels = (form: HTMLFormElement) =>
    [...form.querySelectorAll('label')].map((item) => item.getAttribute('for'))

  //spec:covers REQ-OAUTH2-140, REQ-OAUTH2-123, REQ-OAUTH2-137: 名前、公開パス、中継先、認証、種類、ツールだけを入力させ、許可オリジン、有効期間、DPoP の欄を持たず、一つの要求で保存する。
  it('saves everything with one request', async () => {
    const calls = record(() => Response.json({ id: 'new' }, { status: 201 }))
    await render()
    const form = screen.getByLabelText(t.name).closest('form') as HTMLFormElement
    expect(labels(form)).toEqual([
      'name',
      'public-path',
      'upstream-url',
      'upstream-authentication',
      'upstream-type',
      'gateway-tool-name',
    ])
    type(t.name, 'Wiki')
    type(t.publicPath, 'Bad_Path')
    expect(screen.getByLabelText(t.publicPath)).toHaveAccessibleDescription(t.publicPathInvalid)
    type(t.publicPath, 'wiki')
    expect(screen.getByText(/\/mcp\/wiki$/)).toBeInTheDocument()
    type(t.upstreamURL, 'https://wiki.example/mcp')
    type(t.toolName, 'read_page')
    fireEvent.click(screen.getByRole('button', { name: t.toolAdd }))
    await chooseSelectValue(screen.getByLabelText(t.toolImpact), 'none')
    expect(form.querySelector('details[open]')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: t.add }))
    await waitFor(() => expect(window.location.assign).toHaveBeenCalledWith('/gateway/servers/new'))
    expect(calls).toEqual([
      {
        method: 'POST',
        path: '/mcp-resource-servers',
        body: {
          name: 'Wiki',
          scopes: [],
          relay: {
            path: 'wiki',
            upstream_url: 'https://wiki.example/mcp',
            authentication: 'token_exchange',
            gateway_rules: { tools: { read_page: { impact: 'none' } } },
          },
        },
      },
    ])
  })

  async function fillOAuth(service: string) {
    type(t.name, 'Code')
    type(t.publicPath, 'code')
    type(t.upstreamURL, 'https://code.example/mcp')
    await chooseSelectValue(screen.getByLabelText(t.authentication), 'upstream_oauth')
    await chooseSelectValue(screen.getByLabelText(t.serviceChoice), service)
  }

  //spec:covers REQ-UPSTREAMOAUTH-019, REQ-OAUTH2-140: テンプレートではクライアント ID、シークレット、スコープだけを入力させ、外部サービスも同じ要求で登録する。登録済みの名前とは重ねない。
  it('registers a template service together with the server', async () => {
    const calls = record(() => Response.json({ id: 'new' }, { status: 201 }))
    await render([connector])
    await fillOAuth('template:github')
    expect(screen.queryByLabelText(t.tokenEndpoint)).toBeNull()
    expect(screen.getByText(t.redirectURLLater)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: t.add })).toBeDisabled()
    type(t.clientId, 'client')
    type(t.clientSecret, 'secret')
    fireEvent.click(screen.getByRole('button', { name: t.add }))
    await waitFor(() => expect(calls).toHaveLength(1))
    const template = serviceTemplates.find((item) => item.key === 'github')!
    expect(calls[0]?.body).toMatchObject({
      relay: {
        authentication: 'upstream_oauth',
        connector: {
          name: 'GitHub (Code)',
          client_id: 'client',
          client_secret: 'secret',
          token_endpoint: template.token_endpoint,
          authorization_endpoint: template.authorization_endpoint,
        },
      },
    })
  })

  //spec:covers REQ-UPSTREAMOAUTH-019: 登録済みの外部サービスを選ぶと資格情報を入力させず、カスタムへ替えるとテンプレートの値を残して編集させる。
  it('reuses a registered service and keeps template values in custom', async () => {
    const calls = record(() =>
      Response.json({ error: 'connector_conflict', message: 'conflict' }, { status: 409 }),
    )
    await render([connector])
    await fillOAuth('id:c1')
    expect(screen.queryByLabelText(t.clientSecret)).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: t.add }))
    await waitFor(() => expect(calls).toHaveLength(1))
    expect(calls[0]?.body).toMatchObject({ relay: { connector_id: 'c1' } })
    expect(await screen.findByText(t.serviceConflict)).toBeInTheDocument()
    expect(window.location.assign).not.toHaveBeenCalled()
    await chooseSelectValue(screen.getByLabelText(t.serviceChoice), 'template:microsoft')
    await chooseSelectValue(screen.getByLabelText(t.serviceChoice), 'custom')
    expect(screen.getByLabelText(t.tokenEndpoint)).toHaveValue(
      serviceTemplates.find((item) => item.key === 'microsoft')!.token_endpoint,
    )
  })
})

describe('a relayed server', () => {
  const render = (
    current: McpGateway['upstreams'][number],
    connectors: UpstreamOAuthConnector[] = [],
  ) =>
    renderWithRouter(
      <GatewayServerPage
        csrfToken="csrf"
        server={{ ...server, gateway_id: 'gw', gateway_hosting: 'managed' }}
        gateway={{ ...gateway, upstreams: [current] }}
        upstream={current}
        connectors={connectors}
      />,
    )

  //spec:covers REQ-OAUTH2-095, REQ-OAUTH2-123: 取得したツールを選んだときだけ規則に加え、画面で編集しない項目を保ったまま保存する。
  it('adds a discovered tool and keeps the settings that are not shown', async () => {
    const calls = record((call) => {
      if (call.path.endsWith('/tool-discovery')) {
        return Response.json({
          client_id: 'discovery',
          metadata: { status: 'found', issuer_trusted: true, scopes_supported: ['files:read'] },
          tools: {
            status: 'fetched',
            complete: true,
            items: [
              { name: 'read_document', suggested_impact: 'none' },
              { name: 'write_document', suggested_impact: 'reversible' },
            ],
          },
        })
      }
      return call.method === 'PATCH' ? Response.json(gateway) : undefined
    })
    await render(upstream)
    expect(screen.queryByText('a'.repeat(64))).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: t.discoverFetch }))
    expect(await screen.findByText(t.discoverToolsManagedHelp)).toBeInTheDocument()
    expect(screen.queryByText('files:read')).toBeNull()
    expect(screen.queryByRole('button', { name: `${t.discoverAddTool} read_document` })).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: `${t.discoverAddTool} write_document` }))
    fireEvent.click(screen.getByRole('button', { name: t.save }))
    expect(await screen.findByText(t.savedNotice)).toBeInTheDocument()
    expect(calls.filter((call) => call.method === 'PATCH')).toEqual([
      {
        method: 'PATCH',
        path: '/mcp-gateways/gw',
        body: {
          upstreams: [
            {
              path: 'documents',
              resource_server_id: 'rs',
              upstream_url: 'https://upstream.example/mcp',
              authentication: 'token_exchange',
              allowed_origins: ['https://agent.example'],
              gateway_rules: {
                tools: {
                  read_document: { impact: 'none' },
                  write_document: { impact: 'reversible' },
                },
              },
            },
          ],
        },
      },
    ])
  })

  //spec:covers REQ-UPSTREAMOAUTH-019, REQ-UPSTREAMOAUTH-005: 外部サービスに登録するリダイレクト URL を示し、変えた項目だけを更新し、空のシークレットを送らない。停止中なら再開させる。
  it('updates only the changed connector fields and resumes a stopped one', async () => {
    const calls = record((call) => {
      if (call.method !== 'PATCH') return undefined
      return call.path.startsWith('/mcp-gateways')
        ? Response.json({ ...gateway, upstreams: [oauthUpstream] })
        : Response.json({ ...connector, ...(call.body as object) })
    })
    await render(oauthUpstream, [{ ...connector, status: 'disabled' }])
    expect(
      screen.getByText(/^https?:\/\/.+\/api\/upstream-oauth\/v1\/callback\/c1$/),
    ).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: t.serviceEnable }))
    await waitFor(() => expect(screen.queryByRole('button', { name: t.serviceEnable })).toBeNull())
    await waitFor(() => expect(screen.getByRole('button', { name: t.save })).toBeEnabled())
    type(t.clientId, 'next')
    fireEvent.click(screen.getByRole('button', { name: t.save }))
    await waitFor(() => expect(calls).toHaveLength(3))
    expect(calls.slice(0, 2).map((call) => [call.path, call.body])).toEqual([
      ['/upstream-oauth/connectors/c1', { status: 'active' }],
      ['/upstream-oauth/connectors/c1', { client_id: 'next' }],
    ])
    expect(calls[2]?.body).toMatchObject({ upstreams: [{ connector_id: 'c1' }] })
    await screen.findByText(t.savedNotice)
  })
})

describe('aggregations', () => {
  //spec:covers REQ-OAUTH2-129: 載せた上流と選んだツールを保存し、Gateway の保存に失敗したら、作った接続先を残さない。
  it('creates an aggregation and cleans up after a failure', async () => {
    let fail = true
    const calls = record((call) => {
      if (call.method === 'POST') return Response.json({ id: 'all' }, { status: 201 })
      if (call.method !== 'PATCH') return undefined
      if (fail) {
        fail = false
        return Response.json({ message: 'Try again' }, { status: 409 })
      }
      return Response.json(gateway)
    })
    await renderWithRouter(
      <GatewayAggregationPage
        csrfToken="csrf"
        gateways={[
          gateway,
          {
            ...gateway,
            id: 'gw2',
            upstreams: [{ ...upstream, path: 'wiki', resource_server_id: 'wiki' }],
          },
        ]}
        servers={[server, { ...server, id: 'wiki', name: 'Wiki' }]}
      />,
    )
    type(t.name, 'All')
    type(t.publicPath, 'all')
    expect(screen.getByRole('button', { name: t.add })).toBeDisabled()
    fireEvent.click(screen.getByRole('checkbox', { name: 'Documents' }))
    expect(screen.getByRole('checkbox', { name: 'Wiki' })).toBeDisabled()
    type(t.memberTools, 'read_document')
    fireEvent.click(screen.getByRole('button', { name: t.add }))
    expect(await screen.findByText('Try again')).toBeInTheDocument()
    expect(calls.at(-1)).toEqual({ method: 'DELETE', path: '/mcp-resource-servers/all' })
    fireEvent.click(screen.getByRole('button', { name: t.add }))
    await waitFor(() =>
      expect(window.location.assign).toHaveBeenCalledWith('/gateway/aggregations/all'),
    )
    expect(calls.at(-1)).toEqual({
      method: 'PATCH',
      path: '/mcp-gateways/gw',
      body: {
        aggregations: [
          {
            path: 'all',
            resource_server_id: 'all',
            members: [{ upstream_path: 'documents', tools: ['read_document'] }],
          },
        ],
      },
    })
  })

  it('asks for a server before an aggregation', async () => {
    await renderWithRouter(<GatewayAggregationsPage csrfToken="csrf" gateways={[]} servers={[]} />)
    expect(screen.getByText(t.aggregationsNoServers)).toBeInTheDocument()
    expect(screen.queryByText(t.addAggregation)).toBeNull()
  })
})

describe('self-hosted gateways', () => {
  //spec:covers REQ-FRONTEND-001, REQ-OAUTH2-127: 自分で運用するゲートウェイだけを一覧に示し、確認の後に削除して結果を知らせる。
  it('lists gateways and deletes one after confirmation', async () => {
    const calls = record()
    await renderWithRouter(
      <SelfHostedGatewaysPage csrfToken="csrf" gateways={[gateway, selfHosted]} />,
    )
    expect(screen.queryByText('Gateway')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: `${t.delete}: Own gateway` }))
    const dialog = await screen.findByRole('dialog', { name: t.deleteGatewayTitle })
    expect(calls).toEqual([])
    fireEvent.click(within(dialog).getByRole('button', { name: t.delete }))
    expect(await screen.findByText(t.selfHostedEmpty)).toBeInTheDocument()
    expect(calls).toEqual([{ method: 'DELETE', path: '/mcp-gateways/own' }])
  })

  //spec:covers REQ-OAUTH2-088, REQ-OAUTH2-127: 名前だけを受け取って Gateway のクライアントを作成し、Gateway の登録に失敗した場合も再利用する。
  it('keeps the gateway client when gateway registration must be retried', async () => {
    let registrations = 0
    const calls = record((call) => {
      if (call.path === '/applications') {
        return Response.json(
          { application: { id: 'app' }, client_id: 'gateway-client', client_secret: 'secret' },
          { status: 201 },
        )
      }
      if (call.path !== '/mcp-gateways') return Response.json({})
      registrations++
      return registrations === 1
        ? Response.json({ message: 'Try again' }, { status: 409 })
        : Response.json(selfHosted, { status: 201 })
    })
    await renderWithRouter(<SelfHostedGatewayCreatePage csrfToken="csrf" />)
    const form = screen.getByLabelText(t.name).closest('form') as HTMLFormElement
    expect(form.querySelectorAll('label')).toHaveLength(1)
    type(t.name, 'Own gateway')
    fireEvent.click(screen.getByRole('button', { name: t.register }))
    expect(await screen.findByText('Try again')).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('gateway-client')
    fireEvent.click(screen.getByRole('button', { name: t.register }))
    await screen.findByRole('button', { name: t.addProtected })
    expect(calls.filter((call) => call.path === '/applications')).toHaveLength(1)
    expect(calls.at(-1)?.body).toEqual({
      name: 'Own gateway',
      hosting: 'self_hosted',
      client_id: 'gateway-client',
    })
    expect(document.querySelector('#gateway-secret')).toHaveTextContent('secret')
  })

  const protectedUpstream = {
    path: 'documents',
    resource_server_id: 'rs',
    resource: server.resource,
    downstream: { resource: 'https://storage.example/mcp', scopes: ['files:read'] },
  }

  //spec:covers REQ-OAUTH2-117: セルフホスト型の上流に下流の宛先を設定する。
  it('changes the downstream destination', async () => {
    const calls = record(() => Response.json({ ...selfHosted, upstreams: [protectedUpstream] }))
    await renderWithRouter(
      <SelfHostedGatewayPage
        csrfToken="csrf"
        gateway={{ ...selfHosted, upstreams: [protectedUpstream] }}
        resourceServers={[server]}
      />,
    )
    fireEvent.click(screen.getByRole('button', { name: t.edit }))
    expect(screen.queryByText(t.tools)).toBeNull()
    type(t.downstreamScopes, 'files:read offline_access')
    expect(screen.getByRole('button', { name: t.save })).toBeDisabled()
    type(t.downstreamScopes, 'files:write')
    fireEvent.click(screen.getByRole('button', { name: t.save }))
    await waitFor(() => expect(calls).toHaveLength(1))
    expect(calls[0]?.body).toEqual({
      upstreams: [
        {
          path: 'documents',
          resource_server_id: 'rs',
          downstream: { resource: 'https://storage.example/mcp', scopes: ['files:write'] },
        },
      ],
    })
  })

  //spec:covers REQ-OAUTH2-127: 上流を除く操作は呼び出しを止めるので、対象を示して確かめてから保存する。
  it('removes a protected server only after confirmation', async () => {
    const calls = record(() => Response.json(selfHosted))
    await renderWithRouter(
      <SelfHostedGatewayPage
        csrfToken="csrf"
        gateway={{ ...selfHosted, upstreams: [protectedUpstream] }}
        resourceServers={[server]}
      />,
    )
    fireEvent.click(screen.getByRole('button', { name: t.remove }))
    const dialog = await screen.findByRole('dialog', { name: t.removeProtectedTitle })
    expect(within(dialog).getByText('documents')).toBeInTheDocument()
    expect(calls).toEqual([])
    fireEvent.click(within(dialog).getByRole('button', { name: t.remove }))
    expect(await screen.findByText(t.protectedEmpty)).toBeInTheDocument()
    expect(calls[0]?.body).toEqual({ upstreams: [] })
  })
})
