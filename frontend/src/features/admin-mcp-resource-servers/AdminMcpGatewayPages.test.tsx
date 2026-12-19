import { fireEvent, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import { chooseSelectValue } from '../../test/select'
import type { McpGateway, McpResourceServer } from '../../types'
import { AdminMcpGatewayCreatePage, AdminMcpGatewayDetailPage } from './AdminMcpGatewayPages'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'

const t = adminMcpResourceServersDictionary.en
const gateway: McpGateway = {
  id: 'gw',
  name: 'Gateway',
  hosting: 'managed',
  client_id: 'evaluator',
  upstreams: [],
  aggregations: [],
  created_at: '',
  updated_at: '',
}
const server: McpResourceServer = {
  tenant_id: 'test',
  id: 'rs',
  name: 'Documents',
  resource: 'https://example.com/mcp/documents',
  scopes: ['files:read'],
  state: 'active',
  created_at: '',
  updated_at: '',
}
afterEach(() => restoreGlobals())

//spec:covers REQ-OAUTH2-127: 既存の機密クライアントを Gateway へ束縛する。
it('binds a previously registered service by name', async () => {
  const saved: unknown[] = []
  stubGlobal(
    'fetch',
    mock((url: string, init?: RequestInit) => {
      if (url.includes('/applications')) {
        expect(init?.method).not.toBe('POST')
        return Promise.resolve(
          Response.json({
            applications: [
              {
                id: 'app',
                name: 'Existing gateway',
                kind: 'service',
                protocol: { client_id: 'evaluator' },
              },
            ],
          }),
        )
      }
      saved.push(JSON.parse(String(init?.body)))
      return Promise.resolve(Response.json(gateway, { status: 201 }))
    }),
  )
  await renderWithRouter(<AdminMcpGatewayCreatePage csrfToken="csrf" />)
  fireEvent.change(screen.getByLabelText(t.nameLabel), { target: { value: 'Gateway' } })
  await chooseSelectValue(screen.getByLabelText(t.hostingMode), 'managed')
  await chooseSelectValue(screen.getByLabelText(t.evaluatorLabel), 'evaluator')
  fireEvent.click(screen.getByRole('button', { name: t.register }))
  await screen.findByRole('button', { name: 'Add upstream' })
  expect(saved).toEqual([{ name: 'Gateway', hosting: 'managed', client_id: 'evaluator' }])
  expect(document.querySelector('#gateway-secret')).toBeNull()
})

//spec:covers REQ-OAUTH2-088, REQ-OAUTH2-127: 評価用クライアントを作成し、Gateway の登録に失敗した場合も再利用する。
it('keeps the evaluation client when gateway registration must be retried', async () => {
  let creations = 0
  let registrations = 0
  stubGlobal(
    'fetch',
    mock((url: string, init?: RequestInit) => {
      if (url.endsWith('/applications') && init?.method === 'POST') {
        creations++
        return Promise.resolve(
          Response.json(
            { application: { id: 'app' }, client_id: 'evaluator', client_secret: 'secret' },
            { status: 201 },
          ),
        )
      }
      if (url.endsWith('/applications')) return Promise.resolve(Response.json({ applications: [] }))
      if (url.endsWith('/mcp-gateways') && init?.method === 'POST') {
        registrations++
        expect(JSON.parse(String(init.body))).toEqual({
          name: 'Gateway',
          hosting: 'self_hosted',
          client_id: 'evaluator',
        })
        if (registrations === 1)
          return Promise.resolve(Response.json({ message: 'Try again' }, { status: 409 }))
        return Promise.resolve(
          Response.json({ ...gateway, hosting: 'self_hosted' }, { status: 201 }),
        )
      }
      return Promise.resolve(Response.json({}))
    }),
  )
  await renderWithRouter(<AdminMcpGatewayCreatePage csrfToken="csrf" />)
  fireEvent.change(screen.getByLabelText(t.nameLabel), { target: { value: 'Gateway' } })
  fireEvent.click(screen.getByRole('button', { name: t.register }))
  expect(await screen.findByText('Try again')).toBeInTheDocument()
  expect(screen.getByRole('status')).toHaveTextContent('evaluator')
  fireEvent.click(screen.getByRole('button', { name: t.register }))
  await screen.findByRole('button', { name: 'Add upstream' })
  expect(creations).toBe(1)
  expect(registrations).toBe(2)
  expect(document.querySelector('#gateway-secret')).toHaveTextContent('secret')
})

//spec:covers REQ-OAUTH2-095, REQ-OAUTH2-123: 上流の取得の候補と変更度を示し、管理者の選択と規則の保存を Gateway に送る。
it('discovers and adds a tool to the selected managed upstream', async () => {
  const initial: McpGateway = {
    ...gateway,
    upstreams: [
      {
        path: 'documents',
        resource_server_id: server.id,
        resource: server.resource,
        upstream_url: 'https://upstream.example/mcp',
        authentication: 'token_exchange',
        gateway_rules: { tools: { read_document: { impact: 'none' } }, version: 'a'.repeat(64) },
      },
    ],
  }
  const saved: unknown[] = []
  stubGlobal(
    'fetch',
    mock((url: string, init?: RequestInit) => {
      if (url.endsWith('/mcp-gateways/gw/upstreams/documents/tool-discovery')) {
        return Promise.resolve(
          Response.json({
            client_id: 'discovery',
            metadata: {
              status: 'found',
              issuer_trusted: true,
              scopes_supported: ['files:read', 'mcp.read'],
            },
            tools: {
              status: 'fetched',
              complete: true,
              items: [
                { name: 'read_document', suggested_impact: 'none' },
                { name: 'write_document', suggested_impact: 'reversible' },
              ],
            },
          }),
        )
      }
      if (init?.method === 'PATCH') {
        saved.push(JSON.parse(String(init.body)))
        return Promise.resolve(Response.json(initial))
      }
      return Promise.resolve(Response.json({}))
    }),
  )
  await renderWithRouter(
    <AdminMcpGatewayDetailPage csrfToken="csrf" gateway={initial} resourceServers={[server]} />,
  )
  fireEvent.click(screen.getByRole('button', { name: 'Edit' }))
  expect(screen.getByText('a'.repeat(64))).toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: t.discoverFetch }))
  expect(await screen.findByText(t.discoverToolsManagedHelp)).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: `${t.discoverAddTool} read_document` })).toBeNull()
  fireEvent.click(screen.getByRole('button', { name: `${t.discoverAddTool} write_document` }))
  fireEvent.click(screen.getByRole('button', { name: t.update }))
  await waitFor(() =>
    expect(saved).toEqual([
      {
        upstreams: [
          {
            path: 'documents',
            resource_server_id: 'rs',
            upstream_url: 'https://upstream.example/mcp',
            authentication: 'token_exchange',
            allowed_origins: [],
            gateway_rules: {
              tools: {
                read_document: { impact: 'none' },
                write_document: { impact: 'reversible' },
              },
            },
          },
        ],
      },
    ]),
  )
})

//spec:covers REQ-OAUTH2-117: セルフホスト型の上流に下流の宛先を設定する。
it('changes the downstream destination of a self-hosted upstream', async () => {
  const initial: McpGateway = {
    ...gateway,
    hosting: 'self_hosted',
    upstreams: [
      {
        path: 'documents',
        resource_server_id: server.id,
        resource: server.resource,
        downstream: { resource: 'https://storage.example/mcp', scopes: ['files:read'] },
      },
    ],
  }
  const saved: unknown[] = []
  stubGlobal(
    'fetch',
    mock((_url: string, init?: RequestInit) => {
      saved.push(JSON.parse(String(init?.body)))
      return Promise.resolve(Response.json(initial))
    }),
  )
  await renderWithRouter(
    <AdminMcpGatewayDetailPage csrfToken="csrf" gateway={initial} resourceServers={[server]} />,
  )
  fireEvent.click(screen.getByRole('button', { name: 'Edit' }))
  expect(screen.queryByText(t.gatewayRules)).toBeNull()
  fireEvent.change(screen.getByLabelText(t.downstreamScopes), {
    target: { value: 'files:read offline_access' },
  })
  expect(screen.getByRole('button', { name: t.update })).toBeDisabled()
  fireEvent.change(screen.getByLabelText(t.downstreamScopes), { target: { value: 'files:write' } })
  fireEvent.click(screen.getByRole('button', { name: t.update }))
  await waitFor(() =>
    expect(saved).toEqual([
      {
        upstreams: [
          {
            path: 'documents',
            resource_server_id: 'rs',
            downstream: { resource: 'https://storage.example/mcp', scopes: ['files:write'] },
          },
        ],
      },
    ]),
  )
})
