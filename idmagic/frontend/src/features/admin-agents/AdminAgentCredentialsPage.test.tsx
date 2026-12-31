import { fireEvent, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, mock } from 'bun:test'
import { renderWithRouter } from '../../test/renderWithRouter'
import type { AgentSummaryResponse, WorkloadTrustBundleResponse } from '../../types'
import { AdminAgentCredentialsPage } from './AdminAgentCredentialsPage'
import { adminAgentsDictionary } from './AdminAgentsPage.i18n'
import { agentCredentialListDictionary } from './agentCredentialList.i18n'
import { agentCreateFlowDictionary } from './agentCreateFlow.i18n'
import { credentialFlowDictionary } from './credentialFlow.i18n'
import { oidcCredentialDictionary } from './oidcCredential.i18n'
import { spiffeCredentialDictionary } from './spiffeCredential.i18n'

const originalFetch = globalThis.fetch
afterEach(() => {
  globalThis.fetch = originalFetch
})
const t = adminAgentsDictionary.en
const spiffe = spiffeCredentialDictionary.en
const flow = agentCreateFlowDictionary.en
const spiffeBundle: WorkloadTrustBundleResponse = {
  id: 'tb-1',
  tenant_id: 't',
  name: 'SPIRE',
  profile: 'spiffe',
  trust_domain: 'example.org',
  has_inline_jwks: false,
  accepted_audiences: ['idmagic'],
  max_subject_token_ttl_seconds: 300,
  include_subject_in_tokens: false,
  status: 'enabled',
  created_at: '',
}
const agent: AgentSummaryResponse = {
  id: 'a1',
  tenant_id: 't',
  name: 'Assistant',
  owner_user_id: 'u1',
  kind: 'autonomous',
  status: 'active',
  client_ids: [],
  created_at: '',
}

//spec:covers REQ-IDMANAGEMENT-104: 束縛の失敗時に作成済み ID を保持し、作成を繰り返さず束縛だけを再試行する。
it('retries binding without creating another client', async () => {
  let created = 0
  let bound = 0
  globalThis.fetch = mock(async (input: RequestInfo | URL) => {
    const url = String(input)
    if (url.endsWith('/clients')) {
      created++
      return Response.json({ client: { client_id: 'created-client' } }, { status: 201 })
    }
    if (url.includes('/credentials')) {
      bound++
      return bound === 1
        ? Response.json(
            { error: 'binding_failed', error_description: 'Try again' },
            { status: 409 },
          )
        : new Response(null, { status: 204 })
    }
    return Response.json({ ...agent, client_ids: ['created-client'] })
  }) as unknown as typeof fetch
  await renderWithRouter(<AdminAgentCredentialsPage agent={agent} csrfToken="csrf" />)
  expect(screen.queryByLabelText(t.bindClientIdAria) === null).toBe(true)
  fireEvent.change(screen.getByLabelText(t.publicKeyLabel), {
    target: { value: JSON.stringify({ kty: 'RSA', n: 'test', e: 'AQAB' }) },
  })
  fireEvent.click(screen.getByRole('button', { name: t.createKeyCredential }))
  await waitFor(() =>
    expect(screen.getByLabelText(t.bindClientIdAria)).toHaveValue('created-client'),
  )
  fireEvent.click(screen.getByRole('button', { name: t.bind }))
  await waitFor(() =>
    expect(screen.getByText(credentialFlowDictionary.en.bound)).toBeInTheDocument(),
  )
  expect(created).toBe(1)
  expect(bound).toBe(2)
})

// spiffeFetch は SPIFFE ID の作成の各段階に応答し、呼び出しを記録する。関連付けが失敗を返す回数を指定できる。
function spiffeFetch(bundles: WorkloadTrustBundleResponse[], failBinding = 0) {
  const requests: { method: string; url: string; body: Record<string, unknown> | undefined }[] = []
  globalThis.fetch = mock(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input)
    const method = init?.method ?? 'GET'
    requests.push({ method, url, body: init?.body ? JSON.parse(String(init.body)) : undefined })
    if (url.endsWith('/workload-identity/trust-bundles')) {
      return Response.json({ trust_bundles: bundles })
    }
    if (url.endsWith('/bindings') && method === 'POST') {
      if (failBinding > 0) {
        failBinding--
        return Response.json(
          { error: 'agent_workload_binding_pattern_conflict', error_description: 'Conflict' },
          { status: 409 },
        )
      }
      return Response.json(
        {
          id: 'binding-1',
          trust_bundle_id: 'tb-1',
          agent_id: 'a1',
          subject_pattern: 'p',
          status: 'enabled',
        },
        { status: 201 },
      )
    }
    if (url.endsWith('/bindings')) return Response.json({ bindings: [] })
    if (url.endsWith('/clients')) {
      return Response.json({ client: { client_id: 'spiffe-client' } }, { status: 201 })
    }
    if (url.includes('/credentials')) return new Response(null, { status: 204 })
    if (url.includes('/agents?') || url.endsWith('/agents')) return Response.json({ agents: [] })
    return Response.json({ ...agent, client_ids: ['spiffe-client'] })
  }) as unknown as typeof fetch
  return requests
}

//spec:covers REQ-IDMANAGEMENT-104, REQ-OAUTH2-089: SPIFFE ID のトラストドメインの ワークロード ID 発行元へ、鍵を持たない spiffe_jwt のクライアント、束縛、関連付けを順に作り、失敗した段階だけを再試行する。
it('creates a SPIFFE ID credential and retries only the failed stage', async () => {
  const requests = spiffeFetch([{ ...spiffeBundle, id: 'oidc', profile: 'oidc' }, spiffeBundle], 1)
  const { container } = await renderWithRouter(
    <AdminAgentCredentialsPage agent={agent} csrfToken="csrf" />,
  )
  fireEvent.click(screen.getByLabelText(spiffe.kindLabel))
  expect(container.querySelector('#agent-public-key')).toBeNull()
  const spiffeID = () => container.querySelector('#agent-spiffe-id') as HTMLElement
  fireEvent.change(spiffeID(), { target: { value: 'spiffe://Example.org/*' } })
  await waitFor(() =>
    expect(container.textContent).toContain(
      spiffe.trustDomainMatched.replace('{trustDomain}', 'example.org').replace('{name}', 'SPIRE'),
    ),
  )
  fireEvent.click(screen.getByRole('button', { name: spiffe.create }))
  await waitFor(() => expect(container.textContent).toContain('Conflict'))
  fireEvent.change(spiffeID(), { target: { value: 'spiffe://example.org/agent' } })
  fireEvent.click(screen.getByRole('button', { name: spiffe.create }))
  await waitFor(() => expect(container.textContent).toContain(spiffe.created))

  const posts = (suffix: string) =>
    requests.filter((request) => request.method === 'POST' && request.url.endsWith(suffix))
  expect(posts('/workload-identity/trust-bundles')).toHaveLength(0)
  expect(posts('/clients')).toHaveLength(1)
  const client = posts('/clients')[0]!.body!
  expect(client.token_endpoint_auth_method).toBe('spiffe_jwt')
  expect('jwks' in client || 'jwks_uri' in client).toBe(false)
  expect(posts('/agents/a1/credentials')).toHaveLength(1)
  expect(posts('/trust-bundles/tb-1/bindings').map((request) => request.body)).toEqual([
    { subject_pattern: 'spiffe://Example.org/*', agent_id: 'a1' },
    { subject_pattern: 'spiffe://example.org/agent', agent_id: 'a1' },
  ])
})

//spec:covers REQ-IDMANAGEMENT-104: SPIFFE ID のトラストドメインに有効な ワークロード ID 発行元がなければ、登録へ案内し、作成させない。
it('asks to register a workload identity provider for an unknown trust domain', async () => {
  const requests = spiffeFetch([
    { ...spiffeBundle, trust_domain: 'off.example', status: 'disabled' },
  ])
  const { container } = await renderWithRouter(
    <AdminAgentCredentialsPage agent={agent} csrfToken="csrf" />,
  )
  fireEvent.click(screen.getByLabelText(spiffe.kindLabel))
  fireEvent.change(container.querySelector('#agent-spiffe-id')!, {
    target: { value: 'spiffe://off.example/agent' },
  })
  await waitFor(() =>
    expect(container.textContent).toContain(
      spiffe.trustDomainUnregistered.replace('{trustDomain}', 'off.example'),
    ),
  )
  expect(screen.getByRole('link', { name: spiffe.registerProvider })).toHaveAttribute(
    'href',
    expect.stringContaining('/admin/workload-identity/new'),
  )
  expect(screen.getByRole('button', { name: spiffe.create })).toBeDisabled()
  expect(requests.some((request) => request.method === 'POST')).toBe(false)
})

//spec:covers REQ-IDMANAGEMENT-104: 公開鍵を JWKS の URL から取得させると、jwks_uri を持つ private_key_jwt のクライアントを作る。
it('creates a key client from a JWKS URL', async () => {
  const requests: { url: string; body: Record<string, unknown> | undefined }[] = []
  globalThis.fetch = mock(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input)
    requests.push({ url, body: init?.body ? JSON.parse(String(init.body)) : undefined })
    if (url.endsWith('/clients')) {
      return Response.json({ client: { client_id: 'jwks-client' } }, { status: 201 })
    }
    if (url.includes('/credentials')) return new Response(null, { status: 204 })
    if (url.endsWith('/workload-identity/trust-bundles'))
      return Response.json({ trust_bundles: [] })
    return Response.json({ ...agent, client_ids: ['jwks-client'] })
  }) as unknown as typeof fetch
  await renderWithRouter(<AdminAgentCredentialsPage agent={agent} csrfToken="csrf" />)
  fireEvent.click(screen.getByLabelText(flow.keySourceJwksUri))
  fireEvent.change(document.querySelector('#agent-jwks-uri')!, {
    target: { value: 'https://agent.example/jwks.json' },
  })
  fireEvent.click(screen.getByRole('button', { name: t.createKeyCredential }))
  await waitFor(() =>
    expect(screen.getByText(credentialFlowDictionary.en.bound)).toBeInTheDocument(),
  )
  const created = requests.find((request) => request.url.endsWith('/clients'))!.body!
  expect(created).toMatchObject({
    token_endpoint_auth_method: 'private_key_jwt',
    jwks_uri: 'https://agent.example/jwks.json',
  })
})

const oidc = oidcCredentialDictionary.en
const oidcBundle: WorkloadTrustBundleResponse = {
  ...spiffeBundle,
  id: 'tb-1',
  name: 'Kubernetes',
  profile: 'oidc',
  trust_domain: 'k8s-prod',
  issuer: 'https://k8s.example',
}

//spec:covers REQ-IDMANAGEMENT-104, REQ-OAUTH2-108: 有効な oidc の ワークロード ID 発行元へ、鍵を持たない federated_jwt のクライアント、束縛、主体のパターンの関連付けを順に作り、失敗した段階だけを再試行する。spiffe の発行元は選択肢に出さない。
it('creates an OIDC workload identity credential and retries only the failed stage', async () => {
  const requests = spiffeFetch([{ ...spiffeBundle, id: 'spiffe' }, oidcBundle], 1)
  const { container } = await renderWithRouter(
    <AdminAgentCredentialsPage agent={agent} csrfToken="csrf" />,
  )
  fireEvent.click(screen.getByLabelText(oidc.kindLabel))
  expect(container.querySelector('#agent-public-key')).toBeNull()
  await waitFor(() =>
    expect(container.textContent).toContain(
      oidc.providerIssuer.replace('{issuer}', 'https://k8s.example'),
    ),
  )
  expect(container.textContent).not.toContain('SPIRE')
  const subject = () => container.querySelector('#agent-oidc-subject') as HTMLElement
  fireEvent.change(subject(), { target: { value: 'system:serviceaccount:prod:*' } })
  fireEvent.click(screen.getByRole('button', { name: oidc.create }))
  await waitFor(() => expect(container.textContent).toContain('Conflict'))
  expect(container.textContent).toContain(oidc.stageClient.replace('{clientId}', 'spiffe-client'))
  fireEvent.change(subject(), { target: { value: 'system:serviceaccount:prod:doc-agent' } })
  fireEvent.click(screen.getByRole('button', { name: oidc.create }))
  await waitFor(() => expect(container.textContent).toContain(oidc.created))

  const posts = (suffix: string) =>
    requests.filter((request) => request.method === 'POST' && request.url.endsWith(suffix))
  expect(posts('/clients')).toHaveLength(1)
  const client = posts('/clients')[0]!.body!
  expect(client.token_endpoint_auth_method).toBe('federated_jwt')
  expect('jwks' in client || 'jwks_uri' in client).toBe(false)
  expect(posts('/agents/a1/credentials')).toHaveLength(1)
  expect(posts('/trust-bundles/tb-1/bindings').map((request) => request.body)).toEqual([
    { subject_pattern: 'system:serviceaccount:prod:*', agent_id: 'a1' },
    { subject_pattern: 'system:serviceaccount:prod:doc-agent', agent_id: 'a1' },
  ])
})

//spec:covers REQ-IDMANAGEMENT-104: 有効な oidc の ワークロード ID 発行元がなければ、登録へ案内し、作成させない。
it('asks to register an OIDC workload identity provider when none is enabled', async () => {
  const requests = spiffeFetch([spiffeBundle, { ...oidcBundle, status: 'disabled' }])
  const { container } = await renderWithRouter(
    <AdminAgentCredentialsPage agent={agent} csrfToken="csrf" />,
  )
  fireEvent.click(screen.getByLabelText(oidc.kindLabel))
  await waitFor(() => expect(container.textContent).toContain(oidc.providersUnregistered))
  expect(screen.getByRole('link', { name: oidc.registerProvider })).toHaveAttribute(
    'href',
    expect.stringContaining('/admin/workload-identity/new'),
  )
  expect(screen.getByRole('button', { name: oidc.create })).toBeDisabled()
  expect(requests.some((request) => request.method === 'POST')).toBe(false)
})

// detailFetch は一覧の内容の読み取りに応答する。failing の間はクライアントの読み取りを失敗させる。
function detailFetch(state: { failing: boolean }) {
  const oidcBundle = { ...spiffeBundle, id: 'tb-2', name: 'Cluster', profile: 'oidc' }
  const bind = (id: string, bundleID: string, pattern: string, agentID = 'a1') => ({
    id,
    trust_bundle_id: bundleID,
    agent_id: agentID,
    subject_pattern: pattern,
    status: 'enabled',
  })
  const clients: Record<string, object> = {
    // 鍵とサムプリントは RFC 7638 の 3.1 節の例である。
    key: {
      token_endpoint_auth_method: 'private_key_jwt',
      jwks: {
        keys: [
          {
            kty: 'RSA',
            kid: '2011-04-29',
            alg: 'RS256',
            e: 'AQAB',
            n: '0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw',
          },
        ],
      },
    },
    remote: {
      token_endpoint_auth_method: 'private_key_jwt',
      jwks_uri: 'https://agent.example/jwks.json',
    },
    spiffe: { token_endpoint_auth_method: 'spiffe_jwt' },
    federated: { token_endpoint_auth_method: 'federated_jwt' },
  }
  globalThis.fetch = mock(async (input: RequestInfo | URL) => {
    const url = String(input)
    if (url.endsWith('/access-summary')) {
      return Response.json({
        clients: Object.keys(clients).map((id) => ({
          client_id: id,
          scopes: [],
          missing: false,
          last_token_issued_at: id === 'key' ? '2026-12-01T00:00:00Z' : undefined,
        })),
      })
    }
    if (url.endsWith('/trust-bundles')) {
      return Response.json({ trust_bundles: [spiffeBundle, oidcBundle] })
    }
    if (url.endsWith('/tb-1/bindings')) {
      return Response.json({
        bindings: [
          bind('b1', 'tb-1', 'spiffe://example.org/assistant'),
          bind('b2', 'tb-1', 'spiffe://example.org/other', 'a2'),
        ],
      })
    }
    if (url.endsWith('/tb-2/bindings')) {
      return Response.json({ bindings: [bind('b3', 'tb-2', 'system:serviceaccount:prod:bot')] })
    }
    const id = url.match(/\/clients\/(\w+)$/)?.[1]
    if (id) {
      return state.failing
        ? new Response(null, { status: 500 })
        : Response.json({ client_id: id, ...clients[id] })
    }
    return Response.json({ agents: [] })
  }) as unknown as typeof fetch
  return Object.keys(clients)
}

//spec:covers REQ-IDMANAGEMENT-104: 一覧は資格情報ごとに認証方式と最終発行を示し、公開鍵はサムプリント、取得先は URL、ワークロードはその種別の主体と発行元を示す。読み取りの失敗中も ID と解除を使える。
it('shows what identifies each credential', async () => {
  const cl = agentCredentialListDictionary.en
  const state = { failing: true }
  const ids = detailFetch(state)
  await renderWithRouter(
    <AdminAgentCredentialsPage agent={{ ...agent, client_ids: ids }} csrfToken="csrf" />,
  )
  const row = (id: string) =>
    screen
      .getAllByRole('listitem')
      .find((item) => item.querySelector('code')?.textContent === id) as HTMLElement

  expect(await screen.findByText(cl.loadFailed)).toBeInTheDocument()
  expect(row('key')).toHaveTextContent(t.unbind)

  state.failing = false
  fireEvent.click(screen.getByRole('button', { name: cl.retry }))
  await waitFor(() => expect(row('key')).toHaveTextContent(cl.private_key_jwt))
  expect(row('key')).toHaveTextContent('kid: 2011-04-29')
  expect(row('key')).toHaveTextContent('NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs')
  expect(row('key')).not.toHaveTextContent(cl.neverUsed)
  expect(row('remote')).toHaveTextContent('https://agent.example/jwks.json')
  expect(row('remote')).toHaveTextContent(cl.neverUsed)
  expect(row('spiffe')).toHaveTextContent('spiffe://example.org/assistant')
  expect(row('spiffe')).toHaveTextContent('SPIRE')
  expect(row('spiffe')).not.toHaveTextContent('spiffe://example.org/other')
  expect(row('spiffe')).not.toHaveTextContent('system:serviceaccount')
  expect(row('federated')).toHaveTextContent('system:serviceaccount:prod:bot')
  expect(row('federated')).toHaveTextContent('Cluster')
})
