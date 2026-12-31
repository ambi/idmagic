import type { WorkloadTrustBundleResponse } from '../../types'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import { adminWorkloadIdentityDictionary } from './AdminWorkloadIdentityPage.i18n'
import { wagDictionary } from './Wag.i18n'
import { AdminWorkloadTrustBundleCreatePage } from './AdminWorkloadTrustBundleCreatePage'
import { AdminWorkloadTrustBundleEditPage } from './AdminWorkloadTrustBundleEditPage'

const t = adminWorkloadIdentityDictionary.en

//spec:covers REQ-WORKLOADIDENTITY-016: 発行者情報は候補を表示してから明示的に適用し、他の入力を保つ。
it('applies issuer metadata only after reviewing the JWKS URI', async () => {
  stubGlobal(
    'fetch',
    mock(() =>
      Promise.resolve(
        response(200, {
          issuer: 'https://issuer.example',
          jwks_uri: 'https://issuer.example/keys',
        }),
      ),
    ),
  )
  await renderWithRouter(<AdminWorkloadTrustBundleCreatePage csrfToken="csrf" />)
  fireEvent.change(screen.getByLabelText(t.nameLabel), { target: { value: 'Keep my name' } })
  fireEvent.change(screen.getByLabelText(t.issuerLabel), {
    target: { value: 'https://issuer.example' },
  })
  fireEvent.click(screen.getByRole('button', { name: t.fetchIssuerMetadata }))
  const apply = await screen.findByRole('button', { name: t.applyIssuerMetadata })
  expect(screen.getByLabelText(t.jwksUriLabel)).toHaveValue('')
  fireEvent.click(apply)
  expect(screen.getByLabelText(t.jwksUriLabel)).toHaveValue('https://issuer.example/keys')
  expect(screen.getByLabelText(t.nameLabel)).toHaveValue('Keep my name')
  restoreGlobals()
})

const response = (status: number, body: unknown = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
  headers: new Headers(),
})

const bundle: WorkloadTrustBundleResponse = {
  id: 'bundle-1',
  tenant_id: 'tenant-a',
  name: 'prod-cluster',
  profile: 'oidc',
  trust_domain: 'example.org',
  issuer: 'https://issuer.example',
  jwks_uri: 'https://issuer.example/keys',
  has_inline_jwks: false,
  accepted_audiences: ['idmagic', 'https://idmagic.example'],
  max_subject_token_ttl_seconds: 900,
  include_subject_in_tokens: false,
  status: 'enabled',
  created_at: '2026-08-16T00:00:00Z',
}

function fill(label: string, value: string) {
  fireEvent.change(screen.getByLabelText(label), { target: { value } })
}

describe('AdminWorkloadTrustBundleCreatePage', () => {
  afterEach(() => restoreGlobals())

  it('registers a bundle with the audiences split out of one field', async () => {
    const fetchMock = mock((_url: string, _init: RequestInit) =>
      Promise.resolve(response(201, bundle)),
    )
    stubGlobal('fetch', fetchMock)
    stubGlobal('location', { assign: mock(), pathname: '/', search: '' })
    await renderWithRouter(<AdminWorkloadTrustBundleCreatePage csrfToken="csrf" />)

    fill(t.nameLabel, 'prod-cluster')
    fill(t.trustDomainLabel, 'example.org')
    fill(t.issuerLabel, 'https://issuer.example')
    fill(t.jwksUriLabel, 'https://issuer.example/keys')
    fill(t.acceptedAudiencesLabel, 'idmagic, https://idmagic.example')
    fireEvent.submit(screen.getByRole('button', { name: t.register }).closest('form')!)

    await screen.findByRole('button', { name: t.register })
    const [, init] = fetchMock.mock.calls[0]
    expect(JSON.parse(String(init.body))).toEqual({
      name: 'prod-cluster',
      profile: 'oidc',
      trust_domain: 'example.org',
      issuer: 'https://issuer.example',
      jwks_uri: 'https://issuer.example/keys',
      accepted_audiences: ['idmagic', 'https://idmagic.example'],
      max_subject_token_ttl_seconds: 3600,
      include_subject_in_tokens: false,
    })
  })

  //spec:covers REQ-WORKLOADIDENTITY-025: テンプレートは発行元の値とテナントの発行者識別子の audience を欄へ入れ、送信するまで登録せず、編集した値を送る。
  it('fills the form from a template and registers what the administrator confirms', async () => {
    const fetchMock = mock((_url: string, _init: RequestInit) =>
      Promise.resolve(response(201, bundle)),
    )
    stubGlobal('fetch', fetchMock)
    stubGlobal('location', {
      assign: mock(),
      origin: 'https://idp.example',
      pathname: '/',
      search: '',
    })
    await renderWithRouter(<AdminWorkloadTrustBundleCreatePage csrfToken="csrf" />)

    fireEvent.click(screen.getByLabelText('GitHub Actions'))
    expect(screen.getByLabelText(t.issuerLabel)).toHaveValue(
      'https://token.actions.githubusercontent.com',
    )
    expect(fetchMock).not.toHaveBeenCalled()
    fill(t.nameLabel, 'CI')
    fireEvent.submit(screen.getByRole('button', { name: t.register }).closest('form')!)

    await screen.findByRole('button', { name: t.register })
    expect(JSON.parse(String(fetchMock.mock.calls[0][1].body))).toEqual({
      name: 'CI',
      profile: 'oidc',
      trust_domain: 'token.actions.githubusercontent.com',
      issuer: 'https://token.actions.githubusercontent.com',
      jwks_uri: 'https://token.actions.githubusercontent.com/.well-known/jwks',
      accepted_audiences: ['https://idp.example'],
      max_subject_token_ttl_seconds: 3600,
      include_subject_in_tokens: false,
    })
  })

  //spec:covers REQ-WORKLOADIDENTITY-025: 残りのテンプレートも表の値だけを入れ、決められない欄は空のままにし、選び直すと前の値を残さない。
  it('leaves the fields a template cannot know blank', async () => {
    await renderWithRouter(<AdminWorkloadTrustBundleCreatePage csrfToken="csrf" />)
    fireEvent.click(screen.getByLabelText('GitLab CI'))
    expect(screen.getByLabelText(t.issuerLabel)).toHaveValue('https://gitlab.com')
    expect(screen.getByLabelText(t.trustDomainLabel)).toHaveValue('gitlab.com')
    expect(screen.getByLabelText(t.jwksUriLabel)).toHaveValue(
      'https://gitlab.com/oauth/discovery/keys',
    )
    fireEvent.click(screen.getByLabelText('Kubernetes'))
    expect(screen.getByLabelText(t.nameLabel)).toHaveValue('Kubernetes')
    expect(screen.getByLabelText(t.issuerLabel)).toHaveValue('')
    expect(screen.getByLabelText(t.jwksUriLabel)).toHaveValue('')
    expect(screen.getByRole('button', { name: t.register })).toBeDisabled()
    fireEvent.click(screen.getByLabelText('SPIFFE'))
    expect(screen.getByLabelText(t.spiffeBundleUrlLabel)).toHaveValue('')
    fireEvent.click(screen.getByLabelText(t.templateNone))
    expect(screen.getByLabelText(t.nameLabel)).toHaveValue('')
  })

  //spec:covers REQ-WORKLOADIDENTITY-024: 一つの登録画面で種類を選ばせ、WAG の種類ではその入力欄だけを示し、戻すと元の入力欄を示す。
  it('offers every issuer kind and shows only the fields of the chosen one', async () => {
    const wag = wagDictionary.en
    await renderWithRouter(<AdminWorkloadTrustBundleCreatePage csrfToken="csrf" />)
    const chooseKind = async (name: string) => {
      fireEvent.click(screen.getByRole('combobox', { name: t.profileLabel }))
      const option = await screen.findByRole('option', { name })
      fireEvent.pointerDown(option)
      fireEvent.click(option)
    }
    await chooseKind(wag.claude)
    expect(await screen.findByText(wag.claudeHelp)).toBeInTheDocument()
    expect(screen.queryByLabelText(t.trustDomainLabel)).toBeNull()
    expect(screen.queryByText(t.templateLabel)).toBeNull()
    await chooseKind(wag.generic)
    expect(await screen.findByLabelText(wag.identityClaim)).toBeInTheDocument()
    await chooseKind(t.profileOidc)
    expect(await screen.findByLabelText(t.trustDomainLabel)).toBeInTheDocument()
    expect(screen.queryByLabelText(wag.identityClaim)).toBeNull()
  })

  it('registers a SPIFFE bundle without an issuer, which the profile makes optional', async () => {
    const fetchMock = mock((_url: string, _init: RequestInit) =>
      Promise.resolve(response(201, { ...bundle, profile: 'spiffe', issuer: undefined })),
    )
    stubGlobal('fetch', fetchMock)
    stubGlobal('location', { assign: mock(), pathname: '/', search: '' })
    await renderWithRouter(<AdminWorkloadTrustBundleCreatePage csrfToken="csrf" />)

    expect(screen.getByLabelText(t.issuerLabel)).toBeRequired()
    fireEvent.click(screen.getByRole('combobox', { name: t.profileLabel }))
    const option = await screen.findByRole('option', { name: t.profileSpiffe })
    fireEvent.pointerDown(option)
    fireEvent.click(option)
    expect(await screen.findByText(t.issuerSpiffeHelp)).toBeInTheDocument()
    expect(screen.getByLabelText(t.issuerLabel)).not.toBeRequired()
    // SPIFFE のトラストドメインは小文字の英字、数字、`.`、`-`、`_` だけからなる。
    fill(t.trustDomainLabel, 'Example.org')
    expect(screen.getByLabelText(t.trustDomainLabel)).toHaveAccessibleDescription(
      t.trustDomainInvalidError,
    )

    fill(t.nameLabel, 'spire')
    fill(t.trustDomainLabel, 'example.org')
    // SPIFFE では、取得元をバンドルの URL として尋ねる。
    fill(t.spiffeBundleUrlLabel, 'https://spire.example/bundle')
    fill(t.acceptedAudiencesLabel, 'idmagic')
    fireEvent.submit(screen.getByRole('button', { name: t.register }).closest('form')!)

    await screen.findByRole('button', { name: t.register })
    const [, init] = fetchMock.mock.calls[0]
    expect(JSON.parse(String(init.body))).toEqual({
      name: 'spire',
      profile: 'spiffe',
      trust_domain: 'example.org',
      jwks_uri: 'https://spire.example/bundle',
      accepted_audiences: ['idmagic'],
      max_subject_token_ttl_seconds: 3600,
      include_subject_in_tokens: false,
    })
  })

  it('refuses to send an inline JWKS that is not readable as JSON', async () => {
    const fetchMock = mock((_url: string, _init: RequestInit) =>
      Promise.resolve(response(201, bundle)),
    )
    stubGlobal('fetch', fetchMock)
    await renderWithRouter(<AdminWorkloadTrustBundleCreatePage csrfToken="csrf" />)

    fill(t.nameLabel, 'prod-cluster')
    fireEvent.click(screen.getByLabelText(t.keySourcePaste))
    fill(t.jwksLabel, '{not json')
    fireEvent.submit(screen.getByRole('button', { name: t.register }).closest('form')!)

    expect(await screen.findByText(t.jwksInvalidError)).toBeInTheDocument()
    expect(fetchMock).not.toHaveBeenCalled()
  })

  //spec:covers WCAG22-LABELS-ERRORS: サーバーが拒む issuer と、JWKS の取得元がない登録を欄のエラー文で示し、送信しないこと
  it('asks for an https issuer and a JWKS source before registering', async () => {
    const fetchMock = mock(() => Promise.resolve(response(201, bundle)))
    stubGlobal('fetch', fetchMock)
    await renderWithRouter(<AdminWorkloadTrustBundleCreatePage csrfToken="csrf" />)

    fill(t.nameLabel, 'prod-cluster')
    fill(t.trustDomainLabel, 'prod.example')
    fill(t.issuerLabel, 'http://issuer.example')
    fill(t.acceptedAudiencesLabel, 'idmagic')
    expect(screen.getByLabelText(t.issuerLabel)).toHaveAccessibleDescription(t.issuerHttpsError)
    fill(t.issuerLabel, 'https://issuer.example')

    const register = screen.getByRole('button', { name: t.register })
    expect(register).toBeDisabled()
    fireEvent.submit(register.closest('form')!)
    expect(fetchMock).not.toHaveBeenCalled()

    // 貼り付けを選ぶと、URL ではなく JSON を求める。
    fireEvent.click(screen.getByLabelText(t.keySourcePaste))
    expect(screen.queryByLabelText(t.jwksUriLabel)).toBeNull()
    const jwks = screen.getByLabelText(t.jwksLabel)
    fireEvent.blur(jwks)
    expect(jwks).toHaveAccessibleDescription(t.jwksRequiredError)

    fireEvent.click(screen.getByLabelText(t.keySourceUri))
    fill(t.jwksUriLabel, 'https://issuer.example/jwks.json')
    expect(register).toBeEnabled()
  })

  //spec:covers REQ-WORKLOADIDENTITY-008: 鍵の取得元は二者択一で、選んだ取得元だけを送る。
  it('sends only the chosen key source', async () => {
    const fetchMock = mock((_url: string, _init: RequestInit) =>
      Promise.resolve(response(201, bundle)),
    )
    stubGlobal('fetch', fetchMock)
    stubGlobal('location', { assign: mock(), pathname: '/', search: '' })
    await renderWithRouter(<AdminWorkloadTrustBundleCreatePage csrfToken="csrf" />)

    fill(t.nameLabel, 'prod-cluster')
    fill(t.trustDomainLabel, 'prod.example')
    fill(t.issuerLabel, 'https://issuer.example')
    fill(t.acceptedAudiencesLabel, 'idmagic')
    fill(t.jwksUriLabel, 'https://issuer.example/jwks.json')
    fireEvent.click(screen.getByLabelText(t.keySourcePaste))
    fill(t.jwksLabel, '{"keys": []}')
    fireEvent.submit(screen.getByRole('button', { name: t.register }).closest('form')!)

    await screen.findByRole('button', { name: t.register })
    const body = JSON.parse(String(fetchMock.mock.calls[0]![1].body))
    expect(body.jwks).toEqual({ keys: [] })
    expect('jwks_uri' in body).toBe(false)
  })
})

describe('AdminWorkloadTrustBundleEditPage', () => {
  afterEach(() => restoreGlobals())

  it('locks the profile, issuer and trust domain, which the update API cannot change', async () => {
    await renderWithRouter(
      <AdminWorkloadTrustBundleEditPage csrfToken="csrf" trustBundle={bundle} />,
    )

    expect(screen.queryByRole('combobox', { name: t.profileLabel })).toBeNull()
    expect(screen.getByLabelText(t.issuerLabel)).toBeDisabled()
    expect(screen.getByLabelText(t.trustDomainLabel)).toBeDisabled()
    expect(screen.getByLabelText(t.nameLabel)).not.toBeDisabled()
  })

  it('starts from the stored values, with the inline JWKS left blank because it is never returned', async () => {
    await renderWithRouter(
      <AdminWorkloadTrustBundleEditPage
        csrfToken="csrf"
        trustBundle={{ ...bundle, jwks_uri: undefined, has_inline_jwks: true }}
      />,
    )

    expect(screen.getByLabelText(t.acceptedAudiencesLabel)).toHaveValue(
      'idmagic https://idmagic.example',
    )
    expect(screen.getByLabelText(t.maxTtlLabel)).toHaveValue(900)
    expect(screen.getByLabelText(t.keySourcePaste)).toBeChecked()
    expect(screen.getByLabelText(t.jwksLabel)).toHaveValue('')
    expect(screen.getByText(t.jwksKeepHelp)).toBeInTheDocument()
  })

  //spec:covers REQ-WORKLOADIDENTITY-008: 編集は保存済みの主体の記載の選択から始まり、変えた値を送る。
  it('starts from the stored choice to include the subject in tokens and sends the change', async () => {
    const fetchMock = mock((_url: string, _init: RequestInit) =>
      Promise.resolve(response(200, bundle)),
    )
    stubGlobal('fetch', fetchMock)
    stubGlobal('location', { assign: mock(), pathname: '/', search: '' })
    await renderWithRouter(
      <AdminWorkloadTrustBundleEditPage
        csrfToken="csrf"
        trustBundle={{ ...bundle, include_subject_in_tokens: true }}
      />,
    )

    const include = screen.getByRole('checkbox', { name: t.includeSubjectLabel })
    expect(include).toBeChecked()
    expect(include).toHaveAccessibleDescription(t.includeSubjectHelp)
    fireEvent.click(include)
    fireEvent.submit(include.closest('form')!)

    await waitFor(() => expect(fetchMock).toHaveBeenCalled())
    expect(JSON.parse(String(fetchMock.mock.calls[0][1].body)).include_subject_in_tokens).toBe(
      false,
    )
  })

  it('leaves an untouched JWKS URI out of the update, so an inline-only bundle keeps its keys', async () => {
    // Go 側は jwks_uri が非 nil なら空文字でも上書きする。名前だけ直したつもりの更新で
    // インライン JWKS のバンドルから取得元設定が消えないよう、変更が無ければ送らない。
    const fetchMock = mock((_url: string, _init: RequestInit) =>
      Promise.resolve(response(200, bundle)),
    )
    stubGlobal('fetch', fetchMock)
    stubGlobal('location', { assign: mock(), pathname: '/', search: '' })
    await renderWithRouter(
      <AdminWorkloadTrustBundleEditPage
        csrfToken="csrf"
        trustBundle={{ ...bundle, jwks_uri: undefined, has_inline_jwks: true }}
      />,
    )

    fill(t.nameLabel, 'prod-cluster-2')
    fireEvent.submit(screen.getByRole('button', { name: t.update }).closest('form')!)

    await screen.findByRole('button', { name: t.update })
    const [, init] = fetchMock.mock.calls[0]
    expect('jwks_uri' in JSON.parse(String(init.body))).toBe(false)
  })

  //spec:covers REQ-WORKLOADIDENTITY-008: インラインの鍵から URL へ切り替えると、URL だけを送る（サーバーがインラインの鍵を消す）。
  it('switches an inline bundle to a JWKS URL', async () => {
    const fetchMock = mock((_url: string, _init: RequestInit) =>
      Promise.resolve(response(200, bundle)),
    )
    stubGlobal('fetch', fetchMock)
    stubGlobal('location', { assign: mock(), pathname: '/', search: '' })
    await renderWithRouter(
      <AdminWorkloadTrustBundleEditPage
        csrfToken="csrf"
        trustBundle={{ ...bundle, jwks_uri: undefined, has_inline_jwks: true }}
      />,
    )

    fireEvent.click(screen.getByLabelText(t.keySourceUri))
    fill(t.jwksUriLabel, 'https://issuer.example/rotated.json')
    fireEvent.submit(screen.getByRole('button', { name: t.update }).closest('form')!)

    await screen.findByRole('button', { name: t.update })
    const body = JSON.parse(String(fetchMock.mock.calls[0]![1].body))
    expect(body.jwks_uri).toBe('https://issuer.example/rotated.json')
    expect('jwks' in body).toBe(false)
  })

  //spec:covers REQ-WORKLOADIDENTITY-008: URL から貼り付けへ切り替えるときは JSON を求め、JSON だけを送る。
  it('requires pasted keys when switching a URL bundle to a pasted JWKS', async () => {
    const fetchMock = mock((_url: string, _init: RequestInit) =>
      Promise.resolve(response(200, bundle)),
    )
    stubGlobal('fetch', fetchMock)
    stubGlobal('location', { assign: mock(), pathname: '/', search: '' })
    await renderWithRouter(
      <AdminWorkloadTrustBundleEditPage csrfToken="csrf" trustBundle={bundle} />,
    )

    fireEvent.click(screen.getByLabelText(t.keySourcePaste))
    const update = screen.getByRole('button', { name: t.update })
    expect(update).toBeDisabled()
    fill(t.jwksLabel, '{"keys": []}')
    fireEvent.submit(update.closest('form')!)

    await screen.findByRole('button', { name: t.update })
    const body = JSON.parse(String(fetchMock.mock.calls[0]![1].body))
    expect(body.jwks).toEqual({ keys: [] })
    expect('jwks_uri' in body).toBe(false)
  })

  it('omits the inline JWKS from the update when the field was left blank', async () => {
    const fetchMock = mock((_url: string, _init: RequestInit) =>
      Promise.resolve(response(200, bundle)),
    )
    stubGlobal('fetch', fetchMock)
    stubGlobal('location', { assign: mock(), pathname: '/', search: '' })
    await renderWithRouter(
      <AdminWorkloadTrustBundleEditPage csrfToken="csrf" trustBundle={bundle} />,
    )

    fill(t.nameLabel, 'prod-cluster-2')
    fireEvent.submit(screen.getByRole('button', { name: t.update }).closest('form')!)

    await screen.findByRole('button', { name: t.update })
    const [, init] = fetchMock.mock.calls[0]
    const body = JSON.parse(String(init.body))
    expect(body.name).toBe('prod-cluster-2')
    expect('jwks' in body).toBe(false)
  })
})
