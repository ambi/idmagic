import { fireEvent, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, mock } from 'bun:test'
import { renderWithRouter } from '../../test/renderWithRouter'
import { chooseSelectValue } from '../../test/select'
import type { AdminAgent, WorkloadTrustBundle } from '../../types'
import { AdminAgentCredentialsPage } from './AdminAgentCredentialsPage'
import { adminAgentsDictionary } from './AdminAgentsPage.i18n'
import { workloadCredentialDictionary } from './workloadCredential.i18n'

const originalFetch = globalThis.fetch
afterEach(() => {
  globalThis.fetch = originalFetch
})
const t = adminAgentsDictionary.en
const workload = workloadCredentialDictionary.en
const spiffeBundle: WorkloadTrustBundle = {
  id: 'tb-1',
  tenant_id: 't',
  name: 'SPIRE',
  profile: 'spiffe',
  trust_domain: 'example.org',
  has_inline_jwks: false,
  accepted_audiences: ['idmagic'],
  max_subject_token_ttl_seconds: 300,
  status: 'enabled',
  created_at: '',
}
const agent: AdminAgent = {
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
    expect(
      screen.getByText('Added to this agent. It is also shown in the list below.'),
    ).toBeInTheDocument(),
  )
  expect(created).toBe(1)
  expect(bound).toBe(2)
})

//spec:covers REQ-IDMANAGEMENT-104, REQ-OAUTH2-089: ワークロードの証明を選ぶと、SPIFFE の信頼設定、鍵を持たない spiffe_jwt のクライアント、束縛、関連付けを順に作り、失敗した段階だけを再試行する。
it('creates a workload attestation credential and retries only the failed stage', async () => {
  const requests: { method: string; url: string; body: Record<string, unknown> | undefined }[] = []
  let bindingAttempts = 0
  globalThis.fetch = mock(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input)
    const method = init?.method ?? 'GET'
    requests.push({ method, url, body: init?.body ? JSON.parse(String(init.body)) : undefined })
    if (url.endsWith('/workload-identity/trust-bundles') && method === 'GET') {
      // 有効な spiffe の信頼設定がないので、新規登録を選んだ状態になる。
      return Response.json({
        trust_bundles: [
          { ...spiffeBundle, id: 'oidc', profile: 'oidc' },
          { ...spiffeBundle, id: 'off', status: 'disabled' },
        ],
      })
    }
    if (url.endsWith('/workload-identity/trust-bundles')) {
      return Response.json({ ...spiffeBundle, id: 'tb-new' }, { status: 201 })
    }
    if (url.endsWith('/bindings') && method === 'POST') {
      bindingAttempts++
      return bindingAttempts === 1
        ? Response.json(
            { error: 'agent_workload_binding_pattern_conflict', error_description: 'Conflict' },
            { status: 409 },
          )
        : Response.json(
            {
              id: 'binding-1',
              trust_bundle_id: 'tb-new',
              agent_id: 'a1',
              subject_pattern: 'spiffe://example.org/agent',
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
  const { container } = await renderWithRouter(
    <AdminAgentCredentialsPage agent={agent} csrfToken="csrf" />,
  )
  fireEvent.click(screen.getByLabelText(workload.kindLabel))
  expect(screen.queryByLabelText(t.publicKeyLabel) === null).toBe(true)
  // 失敗時の DOM の出力が重いので、新規登録の欄が現れるのを querySelector で待つ。
  await waitFor(() => expect(container.querySelector('#trust_domain')).not.toBeNull())
  expect(screen.getByLabelText(workload.sourceNew)).toBeChecked()
  const field = (id: string) => container.querySelector(`#${id}`) as HTMLElement
  fireEvent.change(field('name'), { target: { value: 'SPIRE prod' } })
  fireEvent.change(field('trust_domain'), { target: { value: 'example.org' } })
  fireEvent.change(field('jwks_uri'), { target: { value: 'https://spire.example/keys' } })
  fireEvent.change(field('accepted_audiences'), { target: { value: 'idmagic' } })
  fireEvent.change(field('workload-credential-pattern'), {
    target: { value: 'spiffe://example.org/*' },
  })
  fireEvent.click(screen.getByRole('button', { name: workload.create }))
  await waitFor(() => expect(screen.getByText('Conflict')).toBeInTheDocument())
  expect(screen.getByText(workload.stageTrustBundle, { exact: false })).toBeInTheDocument()
  fireEvent.change(field('workload-credential-pattern'), {
    target: { value: 'spiffe://example.org/agent' },
  })
  fireEvent.click(screen.getByRole('button', { name: workload.create }))
  await waitFor(() => expect(screen.getByText(workload.created)).toBeInTheDocument())

  const posts = (suffix: string) =>
    requests.filter((request) => request.method === 'POST' && request.url.endsWith(suffix))
  expect(posts('/workload-identity/trust-bundles')).toHaveLength(1)
  expect(posts('/workload-identity/trust-bundles')[0].body).toMatchObject({
    profile: 'spiffe',
    trust_domain: 'example.org',
    jwks_uri: 'https://spire.example/keys',
  })
  expect(posts('/clients')).toHaveLength(1)
  const client = posts('/clients')[0].body!
  expect(client.token_endpoint_auth_method).toBe('spiffe_jwt')
  expect('jwks' in client || 'jwks_uri' in client).toBe(false)
  expect(posts('/agents/a1/credentials')).toHaveLength(1)
  expect(posts('/trust-bundles/tb-new/bindings').map((request) => request.body)).toEqual([
    { subject_pattern: 'spiffe://example.org/*', agent_id: 'a1' },
    { subject_pattern: 'spiffe://example.org/agent', agent_id: 'a1' },
  ])
})

//spec:covers REQ-IDMANAGEMENT-104: 登録済みの有効な spiffe の信頼設定を選ぶと、信頼設定を作らずに関連付ける。
it('binds a workload attestation to a registered issuer without creating one', async () => {
  const requests: { method: string; url: string; body: Record<string, unknown> | undefined }[] = []
  globalThis.fetch = mock(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input)
    const method = init?.method ?? 'GET'
    requests.push({ method, url, body: init?.body ? JSON.parse(String(init.body)) : undefined })
    if (url.endsWith('/workload-identity/trust-bundles')) {
      return Response.json({ trust_bundles: [spiffeBundle] })
    }
    if (url.endsWith('/bindings') && method === 'POST') {
      return Response.json(
        {
          id: 'binding-1',
          trust_bundle_id: 'tb-1',
          agent_id: 'a1',
          subject_pattern: 'spiffe://example.org/agent',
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
  const { container } = await renderWithRouter(
    <AdminAgentCredentialsPage agent={agent} csrfToken="csrf" />,
  )
  fireEvent.click(screen.getByLabelText(workload.kindLabel))
  await waitFor(() => expect(container.querySelector('#workload-credential-bundle')).not.toBeNull())
  expect(screen.getByLabelText(workload.sourceExisting)).toBeChecked()
  await chooseSelectValue(
    document.querySelector<HTMLElement>('#workload-credential-bundle')!,
    'tb-1',
  )
  fireEvent.change(container.querySelector('#workload-credential-pattern')!, {
    target: { value: 'spiffe://example.org/agent' },
  })
  fireEvent.click(screen.getByRole('button', { name: workload.create }))
  await waitFor(() => expect(screen.getByText(workload.created)).toBeInTheDocument())
  expect(
    requests.some((request) => request.method === 'POST' && request.url.endsWith('/trust-bundles')),
  ).toBe(false)
  expect(
    requests.some(
      (request) =>
        request.method === 'POST' && request.url.endsWith('/trust-bundles/tb-1/bindings'),
    ),
  ).toBe(true)
})

//spec:covers REQ-IDMANAGEMENT-104: JWKS の URL を指定すると、jwks_uri を持つ private_key_jwt のクライアントを作る。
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
  fireEvent.click(screen.getByLabelText(t.credentialKindJwksUri))
  fireEvent.change(document.querySelector('#agent-jwks-uri')!, {
    target: { value: 'https://agent.example/jwks.json' },
  })
  fireEvent.click(screen.getByRole('button', { name: t.createKeyCredential }))
  await waitFor(() =>
    expect(
      screen.getByText('Added to this agent. It is also shown in the list below.'),
    ).toBeInTheDocument(),
  )
  const created = requests.find((request) => request.url.endsWith('/clients'))!.body!
  expect(created).toMatchObject({
    token_endpoint_auth_method: 'private_key_jwt',
    jwks_uri: 'https://agent.example/jwks.json',
  })
})
