import { afterEach, describe, it, expect, mock, spyOn } from 'bun:test'
import { createPrivateKey, createPublicKey } from 'node:crypto'
import { screen, fireEvent, waitFor } from '@testing-library/react'
import { renderWithRouter } from '../../test/renderWithRouter'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { AdminAgentCreatePage } from './AdminAgentCreatePage'
import { adminAgentsDictionary } from './AdminAgentsPage.i18n'
import { agentCreateFlowDictionary } from './agentCreateFlow.i18n'
import { workloadIdentityFieldsDictionary } from './workloadIdentityFields.i18n'
import type { AdminAgent, McpResourceServer, WorkloadTrustBundle } from '../../types'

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
const wi = workloadIdentityFieldsDictionary.en

const server: McpResourceServer = {
  tenant_id: 'tenant-1',
  id: 'server-1',
  resource: 'https://docs.example/mcp',
  name: 'Docs MCP',
  scopes: ['mcp'],
  state: 'active',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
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
    // 先に走ったファイルが同じ関数を差し替えたままだと、その呼び出し記録を引き継ぐ。この操作の
    // ダウンロードだけを見るため、記録を空にしてから始める。
    download.mockClear()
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

  //spec:covers REQ-IDMANAGEMENT-105: 一つの送信で Agent、公開鍵のクライアント、束縛を作り、選んだ接続先には割当を作らず、接続先の画面への導線と配置先へ渡す値を示す。
  it('creates the agent, its key client, and the binding, and links chosen connections without assigning', async () => {
    const calls = routedFetch()
    await renderWithRouter(<AdminAgentCreatePage csrfToken="csrf" resourceServers={[server]} />)

    fireEvent.change(screen.getByLabelText(t.agentNameLabel), { target: { value: 'docs-bot' } })
    fireEvent.change(screen.getByLabelText(flow.publicKeyLabel), { target: { value: publicJWK } })
    fireEvent.click(screen.getByLabelText('Docs MCP'))
    expect(document.querySelector('#agent-create-summary')).toHaveTextContent(
      'Register "docs-bot", and let it authenticate with a public key. Prepare to use Docs MCP.',
    )
    fireEvent.click(screen.getByRole('button', { name: t.register }))

    expect(await screen.findByText(flow.resultHeading)).toBeInTheDocument()
    expect(
      calls.map((call) => new URL(call.url, 'http://x').pathname.replace(/^\/realms\/[^/]+/, '')),
    ).toEqual([
      '/api/admin/v1/agents',
      '/api/admin/v1/clients',
      '/api/admin/v1/agents/agent-2/credentials',
    ])
    expect(calls[1]?.body).toMatchObject({
      token_endpoint_auth_method: 'private_key_jwt',
      scope: 'openid profile mcp',
      jwks: { keys: [JSON.parse(publicJWK)] },
    })
    expect(
      screen.getByRole('link', { name: `${flow.resultAssign}: Docs MCP` }).getAttribute('href'),
    ).toEndWith('/admin/mcp-resource-servers/server-1')
    const config = document.querySelector('#agent-deployment-values')?.textContent ?? ''
    expect(config).toContain('agent-client')
    expect(config).toContain('/token')
    expect(config).toContain('private_key_jwt')
    expect(config).toContain('https://docs.example/mcp')
    expect(document.body.textContent).not.toMatch(/OAuth2Client|\bbound\b|\bbinding\b/i)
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

  //spec:covers REQ-IDMANAGEMENT-105, REQ-IDMANAGEMENT-119: SPIFFE の連携先では SPIFFE ID だけを求め、トラストドメインの一致するものだけで、spiffe_jwt のクライアント、紐付け、関連付けを一度の送信で作る。
  it('registers an agent that authenticates with a SPIFFE ID', async () => {
    const calls = workloadFetch([
      trustBundle({ id: 'tb-1', name: 'SPIRE', profile: 'spiffe', trust_domain: 'example.org' }),
    ])
    await startWorkload('spiffe-bot')
    // 連携先が一つだけなら選んだものとして扱う。
    const spiffeID = await screen.findByLabelText(new RegExp(wi.spiffeIdLabel))
    expect(screen.queryByLabelText(wi.formatCustom)).toBeNull()
    expect(document.querySelector('#agent-create-summary')).toHaveTextContent(wi.summaryAuth)
    const submit = screen.getByRole<HTMLButtonElement>('button', { name: t.register })
    fireEvent.change(spiffeID, { target: { value: 'spiffe://other.example/spiffe-bot' } })
    expect(spiffeID).toHaveAccessibleDescription(
      wi.spiffeDomainMismatch.replace('{trustDomain}', 'example.org'),
    )
    expect(submit.disabled).toBe(true)
    fireEvent.change(spiffeID, { target: { value: 'spiffe://example.org/spiffe-bot' } })
    expect(submit.disabled).toBe(false)
    fireEvent.click(submit)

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
    expect(document.querySelector('#agent-deployment-values')?.textContent).toContain('spiffe_jwt')
  })

  //spec:covers REQ-IDMANAGEMENT-105, REQ-IDMANAGEMENT-119: 発行者から形式を見分けられない oidc の連携先では、主体のパターンを直接入力でき、例を示さない。
  it('registers an agent with a subject pattern entered directly', async () => {
    const calls = workloadFetch([trustBundle({ id: 'tb-k8s', issuer: 'https://k8s.example' })])
    await startWorkload('k8s-bot')
    fireEvent.change(await screen.findByLabelText(new RegExp(`^${escaped(wi.subjectLabel)}`)), {
      target: { value: 'system:serviceaccount:prod:*' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.register }))

    expect(await screen.findByText(flow.resultHeading)).toBeInTheDocument()
    const posts = calls.filter((call) => call.method === 'POST')
    expect(posts[1]?.body).toMatchObject({ token_endpoint_auth_method: 'federated_jwt' })
    expect(posts[3]?.body).toEqual({
      subject_pattern: 'system:serviceaccount:prod:*',
      agent_id: 'agent-2',
    })
    expect(document.querySelector('#result-agent-example')).toBeNull()
  })

  //spec:covers REQ-IDMANAGEMENT-105: 登録画面は区分を選ばせず、autonomous で登録する。
  it('registers an autonomous agent without offering the kind', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const calls = routedFetch()
    await renderWithRouter(<AdminAgentCreatePage csrfToken="csrf" />)

    expect(screen.queryByLabelText(t.kindLabel)).toBeNull()
    expect(screen.queryByText(t.kindSupervisedOption)).toBeNull()
    fireEvent.change(screen.getByLabelText(t.agentNameLabel), { target: { value: 'nightly-bot' } })
    fireEvent.click(screen.getByLabelText(flow.authLater))
    fireEvent.click(screen.getByRole('button', { name: t.register }))

    await waitFor(() => expect(calls[0]?.body).toMatchObject({ kind: 'autonomous' }))
  })

  //spec:covers REQ-IDMANAGEMENT-119, REQ-IDMANAGEMENT-105: GitHub の連携先では ID を含む主体を組み立てて関連付け、連携先を作らず、workflow の例を示す。
  it('builds the GitHub Actions subject and shows the workflow example', async () => {
    const calls = workloadFetch([githubBundle({})])
    await startWorkload('deploy-bot')
    await screen.findByLabelText('GitHub Actions')
    fillGitHub()
    expect(document.querySelector('#agent-subject')).toHaveTextContent(
      'repo:octo-org@123456/octo-repo@456789:ref:refs/heads/main',
    )
    fireEvent.click(screen.getByLabelText(wi.githubConditionEnvironment))
    fireEvent.change(document.querySelector('#agent-subject-githubEnvironment')!, {
      target: { value: 'production' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.register }))

    expect(await screen.findByText(flow.resultHeading)).toBeInTheDocument()
    const posts = calls.filter((call) => call.method === 'POST')
    expect(posts.map((call) => new URL(call.url, 'http://x').pathname)).toEqual([
      '/api/admin/v1/agents',
      '/api/admin/v1/clients',
      '/api/admin/v1/agents/agent-2/credentials',
      '/api/admin/v1/workload-identity/trust-bundles/tb-gh/bindings',
    ])
    expect(posts[3]?.body).toEqual({
      subject_pattern: 'repo:octo-org@123456/octo-repo@456789:environment:production',
      agent_id: 'agent-2',
    })
    // 例の audience は、環境に設定するトークンエンドポイントと同じ発行者識別子である。
    const endpoint = document.querySelector('[data-value="token-endpoint"] code')?.textContent ?? ''
    const example = document.querySelector('#result-agent-example')?.textContent ?? ''
    expect(endpoint).toEndWith('/token')
    expect(example).toContain(`audience=${encodeURIComponent(endpoint.replace(/\/token$/, ''))}`)
    expect(example).toContain("--data-urlencode 'client_id=workload-client'")
    expect(example).toContain('environment: "production"')
  })

  //spec:covers REQ-IDMANAGEMENT-105: 有効な連携先がなければ登録画面へ案内し、送信を受け付けず、連携先を作らない。登録した後は読み直して続けられる。
  it('guides to provider registration instead of creating a provider', async () => {
    let bundles = [githubBundle({ status: 'disabled' })]
    const calls = workloadFetch(() => bundles)
    await startWorkload('ci-bot')
    expect(await screen.findByText(wi.providersUnregistered)).toBeInTheDocument()
    expect(screen.getByRole('link', { name: wi.registerProvider }).getAttribute('href')).toEndWith(
      '/admin/workload-identity/new',
    )
    const submit = screen.getByRole<HTMLButtonElement>('button', { name: t.register })
    expect(submit.disabled).toBe(true)
    fireEvent.submit(submit.closest('form') as HTMLFormElement)
    await Promise.resolve()
    expect(calls.filter((call) => call.method === 'POST')).toEqual([])

    bundles = [githubBundle({})]
    fireEvent.click(screen.getByRole('button', { name: wi.providersRetry }))
    expect(await screen.findByLabelText('GitHub Actions')).toBeChecked()
    expect(screen.getByLabelText(t.agentNameLabel)).toHaveValue('ci-bot')
  })

  //spec:covers REQ-IDMANAGEMENT-119: 主体に glob の記号や区切りの「:」を含む入力は受け付けない。
  it('rejects subject parts that would widen or rewrite the subject', async () => {
    workloadFetch([githubBundle({})])
    await startWorkload('ci-bot')
    await screen.findByLabelText('GitHub Actions')
    fillGitHub()
    const submit = screen.getByRole<HTMLButtonElement>('button', { name: t.register })
    expect(submit.disabled).toBe(false)
    const change = (id: string, value: string) =>
      fireEvent.change(document.querySelector(`#agent-subject-${id}`)!, { target: { value } })
    for (const branch of ['*', 'main:environment:prod', 'feature/[x]']) {
      change('githubBranch', branch)
      expect(submit.disabled).toBe(true)
    }
    change('githubBranch', 'release/2026')
    expect(submit.disabled).toBe(false)
    change('githubRepositoryID', '0')
    expect(submit.disabled).toBe(true)
  })
})

function escaped(value: string) {
  return value.replace(/[()]/g, '\\$&')
}

async function startWorkload(name: string) {
  await renderWithRouter(<AdminAgentCreatePage csrfToken="csrf" />)
  fireEvent.change(screen.getByLabelText(t.agentNameLabel), { target: { value: name } })
  fireEvent.click(screen.getByLabelText(wi.methodLabel))
}

function trustBundle(patch: Partial<WorkloadTrustBundle>): WorkloadTrustBundle {
  return githubBundle({ name: 'Provider', issuer: undefined, ...patch })
}

function githubBundle(patch: Partial<WorkloadTrustBundle>): WorkloadTrustBundle {
  return {
    id: 'tb-gh',
    tenant_id: 'tenant-1',
    name: 'GitHub',
    profile: 'oidc',
    trust_domain: 'github',
    issuer: 'https://token.actions.githubusercontent.com',
    jwks_uri: 'https://token.actions.githubusercontent.com/.well-known/jwks',
    has_inline_jwks: false,
    accepted_audiences: ['idmagic'],
    max_subject_token_ttl_seconds: 600,
    status: 'enabled',
    created_at: '',
    ...patch,
  }
}

function fillGitHub() {
  for (const [id, value] of [
    ['githubOwner', 'octo-org'],
    ['githubOwnerID', '123456'],
    ['githubRepository', 'octo-repo'],
    ['githubRepositoryID', '456789'],
  ] as const) {
    fireEvent.change(document.querySelector(`#agent-subject-${id}`)!, { target: { value } })
  }
}

// workloadFetch は登録の各段階に応答し、呼び出しを記録する。bundles は一覧が返す信頼設定である。
function workloadFetch(bundles: WorkloadTrustBundle[] | (() => WorkloadTrustBundle[])) {
  const calls: { method: string; url: string; body?: Record<string, unknown> }[] = []
  stubGlobal(
    'fetch',
    mock((url: string, init?: RequestInit) => {
      const method = init?.method ?? 'GET'
      calls.push({ method, url, body: init?.body ? JSON.parse(String(init.body)) : undefined })
      if (url.endsWith('/workload-identity/trust-bundles') && method === 'GET')
        return Promise.resolve(
          response(200, { trust_bundles: typeof bundles === 'function' ? bundles() : bundles }),
        )
      if (url.endsWith('/bindings'))
        return Promise.resolve(response(201, { id: 'binding-1', agent_id: 'agent-2' }))
      if (url.endsWith('/api/admin/v1/agents'))
        return Promise.resolve(response(201, { ...agent, id: 'agent-2' }))
      if (url.endsWith('/api/admin/v1/clients'))
        return Promise.resolve(response(201, { client: { client_id: 'workload-client' } }))
      if (url.endsWith('/credentials')) return Promise.resolve(response(204))
      return Promise.resolve(response(200, {}))
    }),
  )
  return calls
}
