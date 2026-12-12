import { afterEach, describe, it, expect, mock, spyOn } from 'bun:test'
import { createPrivateKey, createPublicKey } from 'node:crypto'
import { screen, fireEvent, waitFor } from '@testing-library/react'
import { renderWithRouter } from '../../test/renderWithRouter'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { AdminAgentCreatePage } from './AdminAgentCreatePage'
import { adminAgentsDictionary } from './AdminAgentsPage.i18n'
import { agentCreateFlowDictionary } from './agentCreateFlow.i18n'
import { oidcCredentialDictionary } from './oidcCredential.i18n'
import { spiffeCredentialDictionary } from './spiffeCredential.i18n'
import type { AdminAgent, McpResourceServer } from '../../types'

const t = adminAgentsDictionary.en

const response = (status: number, body: unknown = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
})

const agent: AdminAgent = {
  id: 'agent-1',
  tenant_id: 'tenant-1',
  name: 'invoice-bot',
  kind: 'autonomous',
  owner_user_id: 'user-1',
  status: 'active',
  client_ids: [],
  created_at: '2026-01-01T00:00:00Z',
}

const flow = agentCreateFlowDictionary.en
const spiffe = spiffeCredentialDictionary.en
const oidc = oidcCredentialDictionary.en

const server: McpResourceServer = {
  tenant_id: 'tenant-1',
  id: 'server-1',
  resource: 'https://docs.example/mcp',
  name: 'Docs MCP',
  scopes: ['mcp'],
  state: 'active',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
  access_rules: [
    {
      resource_type: 'idmagic_mcp_operation',
      relation: 'invoke',
      scopes: ['mcp'],
      tool: {
        id: 'op-read',
        name: 'read_document',
        display_name: 'Read documents',
        assignment_resource_id: 'server-1/op-read',
      },
    },
    {
      resource_type: 'idmagic_mcp_operation',
      relation: 'invoke',
      scopes: ['mcp'],
      tool: {
        id: 'op-delete',
        name: 'delete_document',
        display_name: 'Delete documents',
        assignment_resource_id: 'server-1/op-delete',
      },
    },
  ],
}

const publicJWK = '{"kty":"EC","crv":"P-256","x":"x-value","y":"y-value"}'

// routedFetch は登録、作成、束縛、割当の各段階に応答し、呼び出しを記録する。bind が失敗を返す回数を指定できる。
function routedFetch(failBind = 0) {
  const calls: { url: string; body?: unknown }[] = []
  stubGlobal(
    'fetch',
    mock((url: string, init?: RequestInit) => {
      calls.push({ url, body: init?.body ? JSON.parse(String(init.body)) : undefined })
      if (url.endsWith('/api/admin/v1/agents'))
        return Promise.resolve(response(201, { ...agent, id: 'agent-2' }))
      if (url.endsWith('/api/admin/v1/clients'))
        return Promise.resolve(response(201, { client: { client_id: 'agent-client' } }))
      if (url.endsWith('/credentials')) {
        if (failBind > 0) {
          failBind--
          return Promise.resolve(response(500, { message: 'Binding failed.' }))
        }
        return Promise.resolve(response(204))
      }
      return Promise.resolve(response(200, {}))
    }),
  )
  return calls
}

describe('AdminAgentCreatePage', () => {
  const originalLocation = window.location
  afterEach(() => restoreGlobals())

  //spec:covers REQ-IDMANAGEMENT-103, REQ-IDMANAGEMENT-105: ブラウザーで生成した秘密鍵をダウンロードし、保存後は公開鍵で登録する。
  it('downloads the generated private key and registers its public key', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const calls = routedFetch()
    const download = spyOn(URL, 'createObjectURL').mockReturnValue('blob:agent-private-key')
    const revoke = spyOn(URL, 'revokeObjectURL').mockImplementation(() => {})
    const click = spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    try {
      await renderWithRouter(<AdminAgentCreatePage csrfToken="csrf" />)
      fireEvent.change(screen.getByLabelText(t.agentNameLabel), {
        target: { value: 'generated-key-agent' },
      })
      fireEvent.click(screen.getByLabelText(flow.authKey))
      fireEvent.click(screen.getByLabelText(flow.keySourceGenerate))
      fireEvent.click(screen.getByRole('button', { name: 'Generate a key pair' }))
      const downloadButton = await screen.findByRole('button', { name: 'Download private key' })
      const accept = screen.getByRole<HTMLButtonElement>('button', {
        name: 'I saved the private key. Use this key.',
      })
      expect(accept.disabled).toBe(true)
      const submit = screen.getByRole<HTMLButtonElement>('button', { name: t.register })
      expect(submit.disabled).toBe(true)
      fireEvent.click(downloadButton)
      await waitFor(() => expect(accept.disabled).toBe(false))

      const file = download.mock.calls[0]?.[0]
      if (!(file instanceof Blob)) throw new Error('秘密鍵のダウンロードが始まりませんでした。')
      const pem = await file.text()
      expect(pem).toStartWith('-----BEGIN PRIVATE KEY-----\n')
      const key = createPublicKey(createPrivateKey(pem))
      expect(key.asymmetricKeyDetails?.modulusLength).toBe(3072)
      expect(calls).toEqual([])
      fireEvent.click(accept)
      await waitFor(() => expect(submit.disabled).toBe(false))
      fireEvent.click(submit)
      const jwks = { keys: [{ ...key.export({ format: 'jwk' }), alg: 'PS384', use: 'sig' }] }
      await waitFor(() =>
        expect(calls.find(({ url }) => url.endsWith('/api/admin/v1/clients'))?.body).toEqual(
          expect.objectContaining({ jwks }),
        ),
      )
    } finally {
      click.mockRestore()
      revoke.mockRestore()
      download.mockRestore()
    }
  })

  it('registers an agent and redirects to its detail page', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const calls = routedFetch()
    await renderWithRouter(<AdminAgentCreatePage csrfToken="csrf" />)

    fireEvent.change(screen.getByLabelText(t.agentNameLabel), { target: { value: 'billing-bot' } })
    fireEvent.click(screen.getByLabelText(flow.authLater))
    fireEvent.click(screen.getByRole('button', { name: t.register }))

    await waitFor(() =>
      expect(window.location.assign).toHaveBeenCalledWith('/admin/agents/agent-2'),
    )
    expect(calls).toEqual([
      {
        url: expect.stringContaining('/api/admin/v1/agents'),
        body: { name: 'billing-bot', kind: 'autonomous' },
      },
    ])
  })

  it('shows an error and keeps the form when registration fails', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(409, { message: 'This agent name is already in use.' }))),
    )
    await renderWithRouter(<AdminAgentCreatePage csrfToken="csrf" />)

    fireEvent.change(screen.getByLabelText(t.agentNameLabel), { target: { value: 'billing-bot' } })
    fireEvent.click(screen.getByLabelText(flow.authLater))
    fireEvent.click(screen.getByRole('button', { name: t.register }))

    expect(await screen.findByText('This agent name is already in use.')).toBeInTheDocument()
    expect(window.location.assign).not.toHaveBeenCalled()
  })

  //spec:covers REQ-IDMANAGEMENT-105: 一つの送信で Agent、公開鍵のクライアント、束縛、選んだ操作の割当を作り、配置先へ渡す値をまとめて示す。
  it('creates the agent, its key client, the binding, and the chosen assignments in one submission', async () => {
    const calls = routedFetch()
    await renderWithRouter(<AdminAgentCreatePage csrfToken="csrf" resourceServers={[server]} />)

    fireEvent.change(screen.getByLabelText(t.agentNameLabel), { target: { value: 'docs-bot' } })
    fireEvent.change(screen.getByLabelText(flow.publicKeyLabel), { target: { value: publicJWK } })
    fireEvent.click(screen.getByLabelText('Read documents'))
    expect(document.querySelector('#agent-create-summary')).toHaveTextContent(
      'Register "docs-bot", and let it authenticate with a public key. Allow Read documents.',
    )
    fireEvent.click(screen.getByRole('button', { name: t.register }))

    expect(await screen.findByText(flow.resultHeading)).toBeInTheDocument()
    expect(
      calls.map((call) => new URL(call.url, 'http://x').pathname.replace(/^\/realms\/[^/]+/, '')),
    ).toEqual([
      '/api/admin/v1/agents',
      '/api/admin/v1/clients',
      '/api/admin/v1/agents/agent-2/credentials',
      '/api/admin/v1/authorization/relation-tuples',
    ])
    expect(calls[1]?.body).toMatchObject({
      token_endpoint_auth_method: 'private_key_jwt',
      scope: 'openid profile mcp',
      jwks: { keys: [JSON.parse(publicJWK)] },
    })
    expect(calls[3]?.body).toEqual({
      writes: [
        {
          resource_type: 'idmagic_mcp_operation',
          resource_id: 'server-1/op-read',
          relation: 'invoke',
          subject_type: 'agent',
          subject_id: 'agent-2',
        },
      ],
      deletes: [],
    })
    const config = document.querySelector('#result-agent-config')?.textContent ?? ''
    expect(config).toContain('client_id: "agent-client"')
    expect(config).toContain('resource: https://docs.example/mcp')
    expect(config).not.toContain('agent-2')
  })

  //spec:covers REQ-IDMANAGEMENT-105: JWKS の URL を選ぶと jwks_uri のクライアントを作り、公開鍵を求めない。
  it('creates a client that reads keys from a JWKS URL', async () => {
    const calls = routedFetch()
    await renderWithRouter(<AdminAgentCreatePage csrfToken="csrf" resourceServers={[server]} />)

    fireEvent.change(screen.getByLabelText(t.agentNameLabel), { target: { value: 'docs-bot' } })
    fireEvent.click(screen.getByLabelText(flow.keySourceJwksUri))
    expect(screen.queryByLabelText(flow.publicKeyLabel)).toBeNull()
    fireEvent.change(screen.getByLabelText(flow.jwksUriLabel), {
      target: { value: 'https://agent.example/jwks.json' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.register }))

    expect(await screen.findByText(flow.resultHeading)).toBeInTheDocument()
    expect(calls[1]?.body).toMatchObject({ jwks_uri: 'https://agent.example/jwks.json' })
    expect(calls[1]?.body).not.toHaveProperty('jwks')
  })

  //spec:covers REQ-IDMANAGEMENT-105: 束縛だけが失敗したら、再試行で Agent とクライアントを作り直さず束縛から続ける。
  //spec:covers WCAG22-LABELS-ERRORS: サーバーが拒む JWKS URL を欄のエラー文で示し、送信を止めること
  it('rejects a JWKS URL that is not https or has a fragment', async () => {
    const fetchMock = mock(() => Promise.resolve(response(201, {})))
    stubGlobal('fetch', fetchMock)
    await renderWithRouter(<AdminAgentCreatePage csrfToken="csrf" resourceServers={[server]} />)

    fireEvent.change(screen.getByLabelText(t.agentNameLabel), { target: { value: 'docs-bot' } })
    fireEvent.click(screen.getByLabelText(flow.keySourceJwksUri))
    const jwks = screen.getByLabelText(flow.jwksUriLabel)
    for (const value of ['http://keys.example/jwks.json', 'https://keys.example/jwks.json#k']) {
      fireEvent.change(jwks, { target: { value } })
      expect(jwks.getAttribute('aria-invalid')).toBe('true')
      expect(jwks).toHaveAccessibleDescription(
        'Enter a URL that starts with https:// and has no user name or # fragment.',
      )
    }
    const submit = screen.getByRole('button', { name: t.register })
    expect(submit).toBeDisabled()
    fireEvent.submit(submit.closest('form') as HTMLFormElement)
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('retries only the unfinished steps after a partial failure', async () => {
    const calls = routedFetch(1)
    await renderWithRouter(<AdminAgentCreatePage csrfToken="csrf" resourceServers={[server]} />)

    fireEvent.change(screen.getByLabelText(t.agentNameLabel), { target: { value: 'docs-bot' } })
    fireEvent.change(screen.getByLabelText(flow.publicKeyLabel), { target: { value: publicJWK } })
    fireEvent.click(screen.getByRole('button', { name: t.register }))
    expect(await screen.findByText('Binding failed.')).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('agent-client')

    fireEvent.click(screen.getByRole('button', { name: t.register }))
    expect(await screen.findByText(flow.resultHeading)).toBeInTheDocument()
    const paths = calls.map((call) => new URL(call.url, 'http://x').pathname)
    expect(paths.filter((path) => path.endsWith('/api/admin/v1/agents'))).toHaveLength(1)
    expect(paths.filter((path) => path.endsWith('/api/admin/v1/clients'))).toHaveLength(1)
    expect(paths.filter((path) => path.endsWith('/credentials'))).toHaveLength(2)
  })

  //spec:covers REQ-IDMANAGEMENT-105, REQ-IDMANAGEMENT-104: SPIFFE ID を使うと、トラストドメインの ワークロード ID 連携先へ Agent、spiffe_jwt のクライアント、紐付け、関連付けを一度の送信で作り、配置先へ spiffe_jwt を示す。
  it('registers an agent that authenticates with a SPIFFE ID', async () => {
    const calls: { method: string; url: string; body?: Record<string, unknown> }[] = []
    stubGlobal(
      'fetch',
      mock((url: string, init?: RequestInit) => {
        const method = init?.method ?? 'GET'
        calls.push({ method, url, body: init?.body ? JSON.parse(String(init.body)) : undefined })
        if (url.endsWith('/workload-identity/trust-bundles'))
          return Promise.resolve(
            response(200, {
              trust_bundles: [
                {
                  id: 'tb-1',
                  tenant_id: 'tenant-1',
                  name: 'SPIRE',
                  profile: 'spiffe',
                  trust_domain: 'example.org',
                  has_inline_jwks: false,
                  accepted_audiences: ['idmagic'],
                  max_subject_token_ttl_seconds: 300,
                  status: 'enabled',
                  created_at: '',
                },
              ],
            }),
          )
        if (url.endsWith('/bindings'))
          return Promise.resolve(
            response(201, { id: 'binding-1', trust_bundle_id: 'tb-1', agent_id: 'agent-2' }),
          )
        if (url.endsWith('/api/admin/v1/agents'))
          return Promise.resolve(response(201, { ...agent, id: 'agent-2' }))
        if (url.endsWith('/api/admin/v1/clients'))
          return Promise.resolve(response(201, { client: { client_id: 'spiffe-client' } }))
        if (url.endsWith('/credentials')) return Promise.resolve(response(204))
        return Promise.resolve(response(200, {}))
      }),
    )
    await renderWithRouter(<AdminAgentCreatePage csrfToken="csrf" />)

    fireEvent.change(screen.getByLabelText(t.agentNameLabel), { target: { value: 'spiffe-bot' } })
    fireEvent.click(screen.getByLabelText(spiffe.kindLabel))
    expect(screen.queryByLabelText(flow.publicKeyLabel)).toBeNull()
    fireEvent.change(document.querySelector('#agent-spiffe-id')!, {
      target: { value: 'spiffe://example.org/spiffe-bot' },
    })
    expect(document.querySelector('#agent-create-summary')).toHaveTextContent(spiffe.summaryAuth)
    // 失敗時の DOM の出力が重いので、真偽値で待つ。
    const submit = screen.getByRole<HTMLButtonElement>('button', { name: t.register })
    await waitFor(() => expect(submit.disabled).toBe(false))
    fireEvent.click(screen.getByRole('button', { name: t.register }))

    expect(await screen.findByText(flow.resultHeading)).toBeInTheDocument()
    const posts = calls.filter((call) => call.method === 'POST')
    expect(posts.map((call) => new URL(call.url, 'http://x').pathname)).toEqual([
      '/api/admin/v1/agents',
      '/api/admin/v1/clients',
      '/api/admin/v1/agents/agent-2/credentials',
      '/api/admin/v1/workload-identity/trust-bundles/tb-1/bindings',
    ])
    expect(posts[1]?.body).toMatchObject({ token_endpoint_auth_method: 'spiffe_jwt' })
    expect(posts[1]?.body).not.toHaveProperty('jwks')
    expect(posts[3]?.body).toEqual({
      subject_pattern: 'spiffe://example.org/spiffe-bot',
      agent_id: 'agent-2',
    })
    expect(document.querySelector('#result-agent-config')?.textContent).toContain(
      'token_endpoint_auth_method: spiffe_jwt',
    )
  })

  //spec:covers REQ-IDMANAGEMENT-105, REQ-IDMANAGEMENT-104: OIDC のワークロード ID を使うと、選んだ oidc の ワークロード ID 連携先へ Agent、federated_jwt のクライアント、紐付け、関連付けを一度の送信で作り、配置先へ federated_jwt を示す。
  it('registers an agent that authenticates with an OIDC workload identity', async () => {
    const calls: { method: string; url: string; body?: Record<string, unknown> }[] = []
    stubGlobal(
      'fetch',
      mock((url: string, init?: RequestInit) => {
        const method = init?.method ?? 'GET'
        calls.push({ method, url, body: init?.body ? JSON.parse(String(init.body)) : undefined })
        if (url.endsWith('/workload-identity/trust-bundles'))
          return Promise.resolve(
            response(200, {
              trust_bundles: [
                {
                  id: 'tb-k8s',
                  tenant_id: 'tenant-1',
                  name: 'Kubernetes',
                  profile: 'oidc',
                  trust_domain: 'k8s-prod',
                  issuer: 'https://k8s.example',
                  has_inline_jwks: false,
                  accepted_audiences: ['idmagic'],
                  max_subject_token_ttl_seconds: 600,
                  status: 'enabled',
                  created_at: '',
                },
              ],
            }),
          )
        if (url.endsWith('/bindings'))
          return Promise.resolve(
            response(201, { id: 'binding-1', trust_bundle_id: 'tb-k8s', agent_id: 'agent-2' }),
          )
        if (url.endsWith('/api/admin/v1/agents'))
          return Promise.resolve(response(201, { ...agent, id: 'agent-2' }))
        if (url.endsWith('/api/admin/v1/clients'))
          return Promise.resolve(response(201, { client: { client_id: 'k8s-client' } }))
        if (url.endsWith('/credentials')) return Promise.resolve(response(204))
        return Promise.resolve(response(200, {}))
      }),
    )
    await renderWithRouter(<AdminAgentCreatePage csrfToken="csrf" />)

    fireEvent.change(screen.getByLabelText(t.agentNameLabel), { target: { value: 'k8s-bot' } })
    fireEvent.click(screen.getByLabelText(oidc.kindLabel))
    expect(screen.queryByLabelText(flow.publicKeyLabel)).toBeNull()
    await waitFor(() => expect(document.querySelector('#agent-oidc-subject')).not.toBeNull())
    fireEvent.change(document.querySelector('#agent-oidc-subject')!, {
      target: { value: 'system:serviceaccount:prod:k8s-bot' },
    })
    expect(document.querySelector('#agent-create-summary')).toHaveTextContent(oidc.summaryAuth)
    const submit = screen.getByRole<HTMLButtonElement>('button', { name: t.register })
    await waitFor(() => expect(submit.disabled).toBe(false))
    fireEvent.click(submit)

    expect(await screen.findByText(flow.resultHeading)).toBeInTheDocument()
    const posts = calls.filter((call) => call.method === 'POST')
    expect(posts.map((call) => new URL(call.url, 'http://x').pathname)).toEqual([
      '/api/admin/v1/agents',
      '/api/admin/v1/clients',
      '/api/admin/v1/agents/agent-2/credentials',
      '/api/admin/v1/workload-identity/trust-bundles/tb-k8s/bindings',
    ])
    expect(posts[1]?.body).toMatchObject({ token_endpoint_auth_method: 'federated_jwt' })
    expect(posts[1]?.body).not.toHaveProperty('jwks')
    expect(posts[3]?.body).toEqual({
      subject_pattern: 'system:serviceaccount:prod:k8s-bot',
      agent_id: 'agent-2',
    })
    expect(document.querySelector('#result-agent-config')?.textContent).toContain(
      'token_endpoint_auth_method: federated_jwt',
    )
  })
})
