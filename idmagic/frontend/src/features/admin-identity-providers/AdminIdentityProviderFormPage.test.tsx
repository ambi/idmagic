import type { IdentityProviderConnection } from '../../types'
import { chooseSelectValue } from '../../test/select'
import { afterEach, expect, it, mock } from 'bun:test'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import { AdminIdentityProviderEditPage } from './AdminIdentityProviderFormPage'
import { identityProvidersDictionary } from './AdminIdentityProvidersPage.i18n'

const t = identityProvidersDictionary.en
const connection: IdentityProviderConnection = {
  id: 'preview-provider',
  tenant_id: 'default',
  display_name: 'Preview provider',
  protocol: 'oidc',
  status: 'disabled',
  issuer: 'https://preview.example',
  client_id: 'preview-client',
  client_secret_configured: false,
  authorization_endpoint: 'https://preview.example/original-auth',
  token_endpoint: 'https://preview.example/original-token',
  jwks_uri: 'https://preview.example/original-jwks',
  claim_mapping: { subject: 'sub', username: 'email' },
  linking_policy: 'none',
  jit_provisioning: false,
  created_at: '2026-10-21T00:00:00Z',
  updated_at: '2026-10-21T00:00:00Z',
}
const candidates = {
  issuer: connection.issuer,
  authorization_endpoint: 'https://preview.example/new-auth',
  token_endpoint: 'https://preview.example/new-token',
  jwks_uri: 'https://preview.example/new-jwks',
  token_endpoint_auth_method: 'client_secret_post',
}
const response = (body: unknown) => ({ ok: true, status: 200, json: async () => body })
afterEach(restoreGlobals)

//spec:covers WCAG22-LABELS-ERRORS: サーバーが拒む issuer と、証明書でない値を欄のエラー文で示し、保存しないこと
it('https でない issuer と証明書でない値を欄で示し、保存しない', async () => {
  const fetchMock = mock(() => Promise.resolve(response({})))
  stubGlobal('fetch', fetchMock)
  await renderWithRouter(
    <AdminIdentityProviderEditPage
      csrfToken="csrf"
      connection={{
        ...connection,
        protocol: 'saml',
        saml_entity_id: 'https://idp.example/saml',
        saml_sso_url: 'https://idp.example/sso',
        saml_signing_certificates: [],
      }}
    />,
  )

  const issuer = screen.getByLabelText(t.issuer)
  fireEvent.change(issuer, { target: { value: 'http://preview.example' } })
  expect(issuer).toHaveAccessibleDescription(
    'Enter a URL that starts with https:// and has no user name or # fragment.',
  )
  fireEvent.change(issuer, { target: { value: 'https://preview.example' } })

  const certificates = screen.getByLabelText(t.samlCertificates)
  // メタデータの X509Certificate をそのまま写した値は、欄のエラーにしない。
  fireEvent.change(certificates, {
    target: {
      value:
        'MIIBszCCAVmgAwIBAgIUQ0FCQ0FCQ0FCQ0FCQ0FCQ0FCQ0Ew\nCgYIKoZIzj0EAwIwDzENMAsGA1UEAwwEdGVzdDAe',
    },
  })
  expect(certificates.getAttribute('aria-invalid')).not.toBe('true')
  fireEvent.change(certificates, { target: { value: 'not a certificate' } })
  expect(certificates).toHaveAccessibleDescription(
    'Paste a PEM certificate, or the X509Certificate value from the IdP metadata as it is.',
  )
  const update = screen.getByRole('button', { name: t.update })
  expect(update).toBeDisabled()
  fireEvent.submit(update.closest('form')!)
  const writes = fetchMock.mock.calls.filter(
    (call) => (call as unknown as [string, RequestInit?])[1]?.method === 'PUT',
  )
  expect(writes).toEqual([])
})

//spec:covers REQ-AUTHENTICATION-041: 候補の取得、フォームへの適用と保存は別の操作とする。
it('取得した候補は適用と保存を明示するまで接続を書き換えない', async () => {
  const fetchMock = mock((url: string, init?: RequestInit) => {
    if (url.endsWith('/metadata-preview')) return Promise.resolve(response(candidates))
    if (init?.method === 'PUT') return new Promise<Response>(() => {})
    throw new Error(`unexpected request ${url}`)
  })
  stubGlobal('fetch', fetchMock)
  await renderWithRouter(<AdminIdentityProviderEditPage csrfToken="csrf" connection={connection} />)
  fireEvent.click(screen.getByRole('button', { name: 'Fetch metadata' }))
  await screen.findByRole('button', { name: 'Apply candidates' })
  expect(screen.getByLabelText(t.authorizationEndpoint)).toHaveValue(
    connection.authorization_endpoint,
  )
  expect(fetchMock).toHaveBeenCalledTimes(1)
  expect(JSON.parse(String(fetchMock.mock.calls[0][1]?.body))).toEqual({
    issuer: connection.issuer,
  })
  fireEvent.click(screen.getByRole('button', { name: 'Apply candidates' }))
  expect(screen.getByLabelText(t.authorizationEndpoint)).toHaveValue(
    candidates.authorization_endpoint,
  )
  expect(screen.getByLabelText(t.tokenEndpoint)).toHaveValue(candidates.token_endpoint)
  expect(screen.getByLabelText(t.jwksUri)).toHaveValue(candidates.jwks_uri)
  expect(screen.getByRole('combobox', { name: t.tokenEndpointAuthMethod })).toHaveTextContent(
    t.authMethodPost,
  )
  expect(fetchMock).toHaveBeenCalledTimes(1)
  fireEvent.submit(screen.getByRole('button', { name: t.update }).closest('form')!)
  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2))
  const [url, init] = fetchMock.mock.calls[1]
  expect(url).toContain(`/identity-providers/${connection.id}`)
  expect(init?.method).toBe('PUT')
  expect(JSON.parse(String(init?.body))).toMatchObject(candidates)
})

//spec:covers REQ-AUTHENTICATION-025, REQ-AUTHENTICATION-041: 保存済みの方式を表示し、方式のない候補の適用は選んだ方式を保つ。
it('方式を選んで保存し、方式のない候補はその選択を変えない', async () => {
  const fetchMock = mock((url: string, init?: RequestInit) => {
    if (url.endsWith('/metadata-preview')) {
      const { token_endpoint_auth_method: _, ...withoutMethod } = candidates
      return Promise.resolve(response(withoutMethod))
    }
    if (init?.method === 'PUT') return new Promise<Response>(() => {})
    throw new Error(`unexpected request ${url}`)
  })
  stubGlobal('fetch', fetchMock)
  await renderWithRouter(
    <AdminIdentityProviderEditPage
      csrfToken="csrf"
      connection={{ ...connection, token_endpoint_auth_method: 'client_secret_basic' }}
    />,
  )
  const method = screen.getByRole('combobox', { name: t.tokenEndpointAuthMethod })
  expect(method).toHaveTextContent(t.authMethodBasic)
  await chooseSelectValue(method, 'client_secret_post')
  fireEvent.click(screen.getByRole('button', { name: 'Fetch metadata' }))
  fireEvent.click(await screen.findByRole('button', { name: 'Apply candidates' }))
  expect(method).toHaveTextContent(t.authMethodPost)
  fireEvent.submit(screen.getByRole('button', { name: t.update }).closest('form')!)
  await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2))
  expect(JSON.parse(String(fetchMock.mock.calls[1][1]?.body))).toMatchObject({
    token_endpoint_auth_method: 'client_secret_post',
  })
})

//spec:covers REQ-AUTHENTICATION-041: 取得中に issuer が変わったとき、古い応答をフォームへ適用できない。
it('取得中に issuer が変わったら古い候補を破棄する', async () => {
  let resolvePreview!: (value: ReturnType<typeof response>) => void
  stubGlobal(
    'fetch',
    mock(
      () =>
        new Promise<ReturnType<typeof response>>((resolve) => {
          resolvePreview = resolve
        }),
    ),
  )
  await renderWithRouter(<AdminIdentityProviderEditPage csrfToken="csrf" connection={connection} />)
  fireEvent.click(screen.getByRole('button', { name: 'Fetch metadata' }))
  fireEvent.change(screen.getByLabelText(t.issuer), {
    target: { value: 'https://replacement.example' },
  })
  resolvePreview(response(candidates))
  await waitFor(() =>
    expect(screen.getByRole('button', { name: 'Fetch metadata' })).not.toBeDisabled(),
  )
  expect(screen.queryByRole('button', { name: 'Apply candidates' })).not.toBeInTheDocument()
  expect(screen.getByLabelText(t.authorizationEndpoint)).toHaveValue(
    connection.authorization_endpoint,
  )
})

//spec:covers REQ-AUTHENTICATION-041: 取得後のプロトコルの切り替えは候補を破棄し、OIDC に戻しても再利用しない。
it('取得後にプロトコルを変えたら候補を破棄する', async () => {
  stubGlobal(
    'fetch',
    mock(() => Promise.resolve(response(candidates))),
  )
  await renderWithRouter(<AdminIdentityProviderEditPage csrfToken="csrf" connection={connection} />)
  fireEvent.click(screen.getByRole('button', { name: 'Fetch metadata' }))
  await screen.findByRole('button', { name: 'Apply candidates' })
  await chooseSelectValue(screen.getByRole('combobox', { name: t.protocol }), 'saml')
  expect(screen.queryByRole('button', { name: 'Apply candidates' })).not.toBeInTheDocument()
  await chooseSelectValue(screen.getByRole('combobox', { name: t.protocol }), 'oidc')
  expect(screen.queryByRole('button', { name: 'Apply candidates' })).not.toBeInTheDocument()
  expect(screen.getByLabelText(t.authorizationEndpoint)).toHaveValue(
    connection.authorization_endpoint,
  )
})
