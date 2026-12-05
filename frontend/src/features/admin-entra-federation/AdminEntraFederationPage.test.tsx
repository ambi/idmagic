import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, describe, expect, it, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { LocaleProvider } from '../../lib/i18n'
import { renderWithRouter } from '../../test/renderWithRouter'
import {
  AdminEntraFederationAddPage,
  AdminEntraFederationEditPage,
  AdminMicrosoft365RegisterPage,
  Microsoft365Federation,
} from './AdminEntraFederationPage'
import { adminEntraFederationDictionary } from './AdminEntraFederationPage.i18n'

const t = adminEntraFederationDictionary.en
const APP = 'app-1'
const ENTRA_TENANT = '0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0'

function renderEn(ui: Parameters<typeof render>[0]) {
  return render(<LocaleProvider initialLocale="en">{ui}</LocaleProvider>)
}

describe('Microsoft365Federation', () => {
  afterEach(() => restoreGlobals())

  it('renders in English by default and in Japanese when selected', async () => {
    const federation = { entra_tenant_id: ENTRA_TENANT, domains: [] }
    const { unmount } = renderEn(
      <Microsoft365Federation applicationID={APP} federation={federation} assigned />,
    )
    expect(screen.getByRole('heading', { name: t.microsoft365Heading })).toBeInTheDocument()
    expect(screen.getByText(t.noFederationsNotice)).toBeInTheDocument()
    unmount()
    await renderWithRouter(
      <Microsoft365Federation applicationID={APP} federation={federation} assigned />,
      {
        locale: 'ja',
      },
    )
    expect(
      screen.getByRole('heading', { name: adminEntraFederationDictionary.ja.microsoft365Heading }),
    ).toBeInTheDocument()
  })

  it('explains why Entra federates over WS-Federation instead of SAML 2.0', async () => {
    const federation = { entra_tenant_id: ENTRA_TENANT, domains: [] }
    const { unmount } = renderEn(
      <Microsoft365Federation applicationID={APP} federation={federation} assigned />,
    )
    expect(screen.getByText(t.protocolReasonNotice)).toBeInTheDocument()
    unmount()
    await renderWithRouter(
      <Microsoft365Federation applicationID={APP} federation={federation} assigned />,
      {
        locale: 'ja',
      },
    )
    expect(
      screen.getByText(adminEntraFederationDictionary.ja.protocolReasonNotice),
    ).toBeInTheDocument()
  })

  //spec:covers REQ-WSFEDERATION-001: アプリの連携の節がドメインごとの確認の状態を示し、照合のないドメインを反映済みとして示さず、アプリの下のドメインの詳細へ案内すること。
  it('shows the Entra tenant and each domain with its verification status', () => {
    renderEn(
      <Microsoft365Federation
        applicationID={APP}
        assigned
        federation={{
          entra_tenant_id: ENTRA_TENANT,
          domains: [
            {
              domain: 'contoso.com',
              issuer_uri: 'urn:contoso',
              verification: { status: 'unverified' },
            },
            {
              domain: 'fabrikam.com',
              issuer_uri: 'urn:fabrikam',
              verification: { status: 'stale' },
            },
          ],
        }}
      />,
    )
    expect(screen.getByText(ENTRA_TENANT)).toBeInTheDocument()
    const contoso = screen.getByRole('link', {
      name: t.viewDomainDetail.replace('{domain}', 'contoso.com'),
    })
    expect(contoso).toHaveAttribute('href', `/admin/applications/${APP}/entra/contoso.com`)
    expect(contoso.closest('li')).toHaveTextContent(t.statusUnverified)
    expect(
      screen
        .getByRole('link', { name: t.viewDomainDetail.replace('{domain}', 'fabrikam.com') })
        .closest('li'),
    ).toHaveTextContent(t.statusStale)
    expect(screen.getByText(t.addDomainFederation).closest('a')).toHaveAttribute(
      'href',
      `/admin/applications/${APP}/entra/new`,
    )
    // 解除は切り戻しを確かめるドメインの詳細だけが行う。
    expect(screen.queryByRole('button', { name: t.removalOpen })).toBeNull()
    // 確認の状態は取り込んだ照合でしか変わらないので、再取得の操作は置かない。
    expect(screen.queryByRole('button', { name: /reload/i })).toBeNull()
    expect(screen.getByRole('link', { name: t.rolloverSigningKey })).toBeInTheDocument()
    expect(screen.queryByTestId('entra-unassigned-warning')).toBeNull()
  })

  //spec:covers REQ-FRONTEND-006: 割り当てのないアプリの連携の節が、適用すると全員がサインインできなくなることと、割り当ての節への入口を示すこと。
  it('warns that applying a domain of an unassigned application locks everyone out', () => {
    renderEn(
      <Microsoft365Federation
        applicationID={APP}
        assigned={false}
        federation={{ entra_tenant_id: ENTRA_TENANT, domains: [] }}
      />,
    )
    expect(screen.getByTestId('entra-unassigned-warning')).toHaveTextContent(t.unassignedWarning)
    expect(screen.getByText(t.openAssignments).closest('a')).toHaveAttribute(
      'href',
      `/admin/applications/${APP}/edit#assignments`,
    )
  })
})

describe('保存の後の遷移', () => {
  const originalLocation = window.location
  afterEach(() => restoreGlobals())

  //spec:covers REQ-WSFEDERATION-001: 保存に成功したらアプリの連携へドメインを送り、アプリの下のドメインの詳細へ移ること。
  it('saves the domain on the application and moves to its detail', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const fetch = mock(
      async (_input: RequestInfo | URL, _init?: RequestInit) =>
        new Response('{}', { status: 201, headers: { 'Content-Type': 'application/json' } }),
    )
    stubGlobal('fetch', fetch)
    await renderWithRouter(<AdminEntraFederationAddPage csrfToken="csrf" applicationID={APP} />)
    expect(screen.queryByLabelText(t.entraTenantIdLabel)).toBeNull()
    fireEvent.change(screen.getByLabelText(t.verifiedDomainLabel), {
      target: { value: 'Contoso.com' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.save }))
    await waitFor(() =>
      expect(window.location.assign).toHaveBeenCalledWith(
        `/admin/applications/${APP}/entra/contoso.com`,
      ),
    )
    expect(String(fetch.mock.calls[0][0])).toContain(
      `/api/admin/v1/wsfed/entra-federations/${APP}/domains`,
    )
    const body = JSON.parse(String(fetch.mock.calls[0][1]?.body))
    expect(body.domain).toBe('contoso.com')
    expect(body.source_anchor_attribute).toBe('on_premises_immutable_id')
    expect(body.entra_tenant_id).toBeUndefined()
  })

  it('starts a further domain with the configured sourceAnchor attribute', async () => {
    await renderWithRouter(
      <AdminEntraFederationAddPage
        csrfToken="csrf"
        applicationID={APP}
        sourceAnchorAttribute="object_guid"
      />,
    )
    expect(screen.getByLabelText(t.immutableIdStorageLabel)).toHaveValue('object_guid')
  })
})

describe('Microsoft Entra ID の登録', () => {
  const originalLocation = window.location
  afterEach(() => restoreGlobals())

  async function fillAndSubmit(tenantID: string) {
    fireEvent.change(screen.getByLabelText(t.entraTenantIdLabel), { target: { value: tenantID } })
    fireEvent.click(screen.getByRole('button', { name: t.confirmRegistration }))
  }

  //spec:covers REQ-WSFEDERATION-001: Entra のテナント ID だけを送って Microsoft Entra ID のアプリを登録し、そのアプリの詳細へ移ること。
  //spec:covers REQ-FRONTEND-006: 登録の画面が割り当ての選択を求めず、Entra のテナント ID だけで登録できること。
  it('registers the Entra tenant without choosing assignments and opens the application', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const fetch = mock(
      async (_input: RequestInfo | URL, _init?: RequestInit) =>
        new Response(JSON.stringify({ application_id: 'app-9' }), {
          status: 201,
          headers: { 'Content-Type': 'application/json' },
        }),
    )
    stubGlobal('fetch', fetch)
    await renderWithRouter(<AdminMicrosoft365RegisterPage csrfToken="csrf" />)
    await fillAndSubmit(ENTRA_TENANT.toUpperCase())
    await waitFor(() =>
      expect(window.location.assign).toHaveBeenCalledWith('/admin/applications/app-9'),
    )
    const body = JSON.parse(String(fetch.mock.calls[0][1]?.body))
    expect(body).toEqual({ entra_tenant_id: ENTRA_TENANT })
    expect(screen.queryByRole('combobox')).toBeNull()
  })

  it('rejects a tenant ID that is not a GUID without registering', async () => {
    const fetch = mock(() => Promise.resolve(new Response('{}')))
    stubGlobal('fetch', fetch)
    await renderWithRouter(<AdminMicrosoft365RegisterPage csrfToken="csrf" />)
    const tenant = screen.getByLabelText(t.entraTenantIdLabel)
    fireEvent.change(tenant, { target: { value: 'contoso' } })
    expect(tenant).toHaveAccessibleDescription(t.entraTenantIdInvalidError)
    expect(screen.getByRole('button', { name: t.confirmRegistration })).toBeDisabled()
    expect(fetch).not.toHaveBeenCalled()
  })

  //spec:covers REQ-WSFEDERATION-001: 同じ Entra のテナントのアプリがあれば、既存のアプリへドメインを追加するよう案内すること。
  it('explains that the Entra tenant already has an application', async () => {
    stubGlobal(
      'fetch',
      mock(
        async () =>
          new Response(
            JSON.stringify({
              type: 'urn:idmagic:error:entra_tenant_in_use',
              status: 409,
              detail: 'Internal English detail must not be shown',
            }),
            { status: 409, headers: { 'Content-Type': 'application/problem+json' } },
          ),
      ),
    )
    await renderWithRouter(<AdminMicrosoft365RegisterPage csrfToken="csrf" />)
    await fillAndSubmit(ENTRA_TENANT)
    await waitFor(() =>
      expect(screen.getByRole('alert')).toHaveTextContent(t.entraTenantInUseError),
    )
  })
})

describe('Entra の構成の拒否', () => {
  afterEach(() => restoreGlobals())

  //spec:covers REQ-SYSTEM-011: Entra の構成のエラーコードを辞書の文言へ対応付け、内部の英語を表示しないこと。
  //spec:covers REQ-WSFEDERATION-001: sourceAnchor の値の問題について、応答の件数とユーザー名を表示すること。
  for (const locale of ['ja', 'en'] as const) {
    for (const code of [
      'source_anchor_missing',
      'source_anchor_invalid',
      'source_anchor_not_unique',
      'source_anchor_editable',
      'invalid_request',
      'unexpected_error',
    ]) {
      it(`${locale}: ${code} を翻訳し、値の問題の詳細を示す`, async () => {
        stubGlobal(
          'fetch',
          mock(
            async () =>
              new Response(
                JSON.stringify({
                  type: `urn:idmagic:error:${code}`,
                  status: 422,
                  detail: 'Internal English detail must not be shown',
                  user_count: 7,
                  sample_usernames: ['ann@contoso.com', 'bob@contoso.com'],
                }),
                { status: 422, headers: { 'Content-Type': 'application/problem+json' } },
              ),
          ),
        )
        await renderWithRouter(
          <AdminEntraFederationAddPage csrfToken="csrf" applicationID={APP} />,
          { locale },
        )
        fireEvent.change(
          screen.getByLabelText(adminEntraFederationDictionary[locale].verifiedDomainLabel),
          { target: { value: 'contoso.com' } },
        )
        fireEvent.click(
          screen.getByRole('button', { name: adminEntraFederationDictionary[locale].save }),
        )
        await waitFor(() => expect(screen.getByRole('alert')).toBeInTheDocument())
        const alert = screen.getByRole('alert')
        const dictionary = adminEntraFederationDictionary[locale]
        if (code === 'source_anchor_not_unique')
          expect(alert).toHaveTextContent(dictionary.sourceAnchorNotUniqueError)
        if (code === 'source_anchor_editable')
          expect(alert).toHaveTextContent(dictionary.sourceAnchorEditableError)
        if (code === 'source_anchor_missing')
          expect(alert).toHaveTextContent(
            dictionary.sourceAnchorMissingError.replace('{count}', '7'),
          )
        if (code === 'source_anchor_invalid')
          expect(alert).toHaveTextContent(
            dictionary.sourceAnchorInvalidError.replace('{count}', '7'),
          )
        if (code === 'unexpected_error') {
          expect(alert).toHaveTextContent('Internal English detail')
        } else {
          expect(alert).not.toHaveTextContent('Internal English detail')
        }
        if (code === 'source_anchor_missing' || code === 'source_anchor_invalid') {
          expect(alert).toHaveTextContent('7')
          expect(alert).toHaveTextContent('ann@contoso.com')
          expect(alert).toHaveTextContent('bob@contoso.com')
          expect(alert).toHaveTextContent(
            dictionary.sourceAnchorRepairHint.replace('{attribute}', 'on_premises_immutable_id'),
          )
        } else {
          expect(alert).not.toHaveTextContent('ann@contoso.com')
        }
      })
    }
  }
})

describe('Entra の構成の入力', () => {
  afterEach(() => restoreGlobals())

  //spec:covers REQ-WSFEDERATION-001: 通常操作では内部属性の入力を求めず、既存の独自属性を読み取り専用で示して保存すること。
  it('既存の独自属性は詳細設定を開かずに保持して保存する', async () => {
    const fetch = mock(
      async (_input: RequestInfo | URL, _init?: RequestInit) =>
        new Response('{}', { status: 200, headers: { 'Content-Type': 'application/json' } }),
    )
    stubGlobal('fetch', fetch)
    stubGlobal('location', { ...window.location, assign: mock() })
    await renderWithRouter(
      <AdminEntraFederationEditPage
        csrfToken="csrf"
        applicationID={APP}
        domain={{ domain: 'contoso.com', issuer_uri: 'urn:contoso' }}
        sourceAnchorAttribute="legacy_anchor"
        replyURL="https://login.microsoftonline.com/login.srf"
      />,
    )
    const storage = screen.getByLabelText(t.immutableIdStorageLabel)
    expect(storage).toHaveValue('legacy_anchor')
    expect(storage).toHaveAttribute('readonly')
    fireEvent.change(screen.getByLabelText(t.issuerUriLabel), {
      target: { value: 'urn:contoso:updated' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.save }))
    await waitFor(() => expect(fetch).toHaveBeenCalled())
    const body = JSON.parse(String(fetch.mock.calls[0][1]?.body))
    expect(body.source_anchor_attribute).toBe('legacy_anchor')
    expect(body.issuer_uri).toBe('urn:contoso:updated')
  })

  //spec:covers REQ-WSFEDERATION-001: 明示的な変更の操作の後にだけ保存先を編集でき、一意性と本人の編集禁止の説明を表示して、変更した値を保存すること。
  it('詳細設定で明示的に変更した属性を保存する', async () => {
    const fetch = mock(
      async (_input: RequestInfo | URL, _init?: RequestInit) =>
        new Response('{}', { status: 201, headers: { 'Content-Type': 'application/json' } }),
    )
    stubGlobal('fetch', fetch)
    stubGlobal('location', { ...window.location, assign: mock() })
    await renderWithRouter(<AdminEntraFederationAddPage csrfToken="csrf" applicationID={APP} />)
    fireEvent.click(screen.getByText(t.advancedSettings, { selector: 'summary' }))
    const storage = screen.getByLabelText(t.immutableIdStorageLabel)
    expect(storage).toHaveAttribute('readonly')
    expect(screen.queryByText(t.sourceAnchorAdvancedHint)).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: t.sourceAnchorChange }))
    expect(storage).not.toHaveAttribute('readonly')
    expect(screen.getByText(t.sourceAnchorAdvancedHint)).toBeInTheDocument()
    fireEvent.change(storage, { target: { value: 'custom_anchor' } })
    fireEvent.change(screen.getByLabelText(t.verifiedDomainLabel), {
      target: { value: 'contoso.com' },
    })
    fireEvent.click(screen.getByRole('button', { name: t.save }))
    await waitFor(() => expect(fetch).toHaveBeenCalled())
    expect(JSON.parse(String(fetch.mock.calls[0][1]?.body)).source_anchor_attribute).toBe(
      'custom_anchor',
    )
  })

  //spec:covers REQ-WSFEDERATION-001: ImmutableID の保存先を、ほかの詳細設定と同じラベルと説明の付いた入力欄として読み取り専用で示し、確認手順を開いた範囲を枠で示すこと。
  it('shows the ImmutableID storage as a locked field beside the other settings', async () => {
    await renderWithRouter(<AdminEntraFederationAddPage csrfToken="csrf" applicationID={APP} />)
    fireEvent.click(screen.getByText(t.advancedSettings, { selector: 'summary' }))
    const storage = screen.getByLabelText(t.immutableIdStorageLabel)
    expect(storage.tagName).toBe('INPUT')
    expect(storage).toHaveValue('on_premises_immutable_id')
    expect(storage).toHaveAttribute('readonly')
    expect(screen.getByText(t.immutableIdStorageHint)).toBeInTheDocument()
    const guide = screen.getByText(t.identityGuide, { selector: 'summary' }).closest('details')
    expect(guide?.className).toContain('border')
  })

  //spec:covers WCAG22-LABELS-ERRORS: サーバーが拒む domain と reply URL を欄のエラー文で示し、保存しないこと
  it('rejects a domain written as a URL and a reply URL without a host', async () => {
    const fetchMock = mock(() => Promise.resolve(new Response('{}')))
    stubGlobal('fetch', fetchMock)
    await renderWithRouter(<AdminEntraFederationAddPage csrfToken="csrf" applicationID={APP} />)

    const domain = screen.getByLabelText(t.verifiedDomainLabel)
    fireEvent.change(domain, { target: { value: 'https://contoso.com' } })
    expect(domain).toHaveAccessibleDescription(t.domainNotUrlError)
    fireEvent.change(domain, { target: { value: 'contoso.com' } })

    const reply = screen.getByLabelText(t.replyUrlLabel)
    fireEvent.change(reply, { target: { value: 'login.srf' } })
    expect(reply.getAttribute('aria-invalid')).toBe('true')
    const save = screen.getByRole('button', { name: t.save })
    expect(save).toBeDisabled()
    fireEvent.submit(save.closest('form') as HTMLFormElement)
    expect(fetchMock).not.toHaveBeenCalled()
  })
})
