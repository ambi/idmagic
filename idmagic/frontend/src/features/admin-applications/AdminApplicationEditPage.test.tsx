import type {
  AdminApplicationDetailResponse,
  AdminApplicationResponse,
  AppSignInPolicyResponse,
} from '../../types'
import { afterEach, beforeEach, describe, it, expect, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { screen, fireEvent, waitFor } from '@testing-library/react'
import { renderWithRouter } from '../../test/renderWithRouter'
import { chooseSelectValue, selectOptionValues } from '../../test/select'
import { signInRiskRuleDictionary } from '../../components/SignInRiskRuleFields.i18n'
import { AdminApplicationEditPage } from './AdminApplicationEditPage'
import { adminApplicationsDictionary } from './AdminApplicationsPage.i18n'
import { commonDictionary } from '../../lib/i18n/common.i18n'
import { ENTRA_REALM } from '../../lib/entraNavigation'

const t = adminApplicationsDictionary.en
const risk = signInRiskRuleDictionary.en

const response = (status: number, body: unknown = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
})

const app: AdminApplicationResponse = {
  id: 'app-1',
  name: 'Payroll',
  kind: 'federated',
  status: 'active',
  protocol: { type: 'oidc', client_id: 'client-1' },
  category_ids: [],
  category_names: [],
  assigned_subject_count: 0,
  sign_in_policy_summary: '',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

const inheritedPolicy: AppSignInPolicyResponse = {
  policy: { application_id: 'app-1', rules: [], created_at: '', updated_at: '' },
  tenant_default: { tenant_id: 'tenant-1', rules: [], created_at: '', updated_at: '' },
  effective_rules: [],
  weaker_than_default: false,
}

const detail: AdminApplicationDetailResponse = {
  application: app,
  sign_in_policy: inheritedPolicy,
}

describe('AdminApplicationEditPage', () => {
  const originalLocation = window.location
  beforeEach(() => {
    stubGlobal(
      'fetch',
      mock().mockResolvedValue(
        response(200, { assignments: [], categories: [], groups: [], users: [] }),
      ),
    )
  })
  afterEach(() => restoreGlobals())

  it('shows an error and keeps the form when saving fails', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(400, { message: 'Could not update the name.' }))),
    )
    await renderWithRouter(<AdminApplicationEditPage csrfToken="csrf" detail={detail} />)

    fireEvent.change(screen.getByLabelText(t.nameFieldLabel), { target: { value: 'Renamed App' } })
    fireEvent.click(screen.getByRole('button', { name: t.save }))

    expect(await screen.findByText('Could not update the name.')).toBeInTheDocument()
    expect(window.location.assign).not.toHaveBeenCalled()
  })

  //spec:covers WCAG22-LABELS-ERRORS: プロトコルの欄が不正なら欄のエラー文で示し、基本情報も含めて何も保存しないこと
  it('saves nothing, not even the name, while a protocol field is invalid', async () => {
    const fetchMock = mock((_url: string, _init?: RequestInit) =>
      Promise.resolve(response(200, { assignments: [], categories: [], groups: [], users: [] })),
    )
    stubGlobal('fetch', fetchMock)
    const oidcDetail: AdminApplicationDetailResponse = {
      sign_in_policy: inheritedPolicy,
      application: app,
      oidc: {
        client_id: 'client-1',
        client_type: 'confidential',
        redirect_uris: ['https://app.example/callback'],
        grant_types: ['authorization_code'],
        response_types: ['code'],
        token_endpoint_auth_method: 'client_secret_basic',
        scope: 'openid',
        require_pushed_authorization_requests: false,
        dpop_bound_access_tokens: false,
        fapi_profile: 'none',
        client_secret_rotatable: false,
        secret_credentials: [],
        sub_source_attribute: '',
        rules: [],
        mcp_entitlement_resource_ids: [],
      },
    }
    await renderWithRouter(<AdminApplicationEditPage csrfToken="csrf" detail={oidcDetail} />)

    fireEvent.change(screen.getByLabelText(t.nameFieldLabel), { target: { value: 'Renamed App' } })
    const redirects = screen.getByLabelText(new RegExp(t.redirectUriFieldLabel))
    fireEvent.change(redirects, { target: { value: 'app.example/callback' } })

    expect(redirects).toHaveAccessibleDescription(
      '"app.example/callback" is not a URL. Include a scheme and a host, such as https://app.example.com.',
    )
    const save = screen.getByRole('button', { name: t.save })
    expect(save).toBeDisabled()
    fireEvent.submit(save.closest('form') as HTMLFormElement)
    const writes = fetchMock.mock.calls.filter(([, init]) => init?.method && init.method !== 'GET')
    expect(writes).toEqual([])
  })

  it('shows the chosen icon file name instead of the native file input text', async () => {
    await renderWithRouter(<AdminApplicationEditPage csrfToken="csrf" detail={detail} />)

    expect(screen.getByText(t.noIconFileChosen)).toBeInTheDocument()

    const pngSignature = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])
    const file = new File([pngSignature], 'logo.png', { type: 'image/png' })
    const fileInput = screen.getByLabelText(t.iconImageFieldLabel) as HTMLInputElement
    fireEvent.change(fileInput, { target: { files: [file] } })

    expect(await screen.findByText('logo.png')).toBeInTheDocument()
    expect(screen.queryByText(t.noIconFileChosen)).not.toBeInTheDocument()
  })

  //spec:covers REQ-APPLICATION-023: OIDC の編集画面で公開する接続先を選択し、保存できる。
  it('saves only the selected MCP entitlement connections', async () => {
    stubGlobal('location', { ...originalLocation, assign: mock() })
    const fetchMock = mock((_url: string, _init?: RequestInit) =>
      Promise.resolve(response(200, { assignments: [], categories: [], groups: [], users: [] })),
    )
    stubGlobal('fetch', fetchMock)
    await renderWithRouter(
      <AdminApplicationEditPage
        csrfToken="csrf"
        detail={{
          sign_in_policy: inheritedPolicy,
          application: app,
          oidc: {
            client_id: 'client-1',
            client_type: 'confidential',
            redirect_uris: ['https://app.example/callback'],
            grant_types: ['authorization_code'],
            response_types: ['code'],
            token_endpoint_auth_method: 'client_secret_basic',
            scope: 'openid',
            require_pushed_authorization_requests: false,
            dpop_bound_access_tokens: false,
            fapi_profile: 'none',
            client_secret_rotatable: false,
            secret_credentials: [],
            sub_source_attribute: 'user_id',
            rules: [],
            mcp_entitlement_resource_ids: ['documents'],
          },
        }}
        entitlementConnections={['documents', 'payments'].map((id) => ({
          tenant_id: 'tenant-1',
          id,
          name: id,
          resource: `https://${id}.example/mcp`,
          scopes: [],
          state: 'active',
          access_token_ttl_seconds: 300,
          dpop_bound_access_tokens_required: false,
          created_at: app.created_at,
          updated_at: app.updated_at,
        }))}
      />,
    )
    const documents = screen.getByRole('checkbox', { name: /documents/ })
    const payments = screen.getByRole('checkbox', { name: /payments/ })
    expect(documents).toBeChecked()
    expect(payments).not.toBeChecked()
    fireEvent.click(documents)
    fireEvent.click(payments)
    fireEvent.click(screen.getByRole('button', { name: t.save }))
    await new Promise((resolve) => setTimeout(resolve, 0))
    const writes = fetchMock.mock.calls.filter(
      ([url, init]) => String(url).endsWith('/oidc-settings') && init?.method === 'PATCH',
    )
    expect(writes).toHaveLength(1)
    expect(JSON.parse(String(writes[0]?.[1]?.body))).toEqual({
      oidc: { mcp_entitlement_resource_ids: ['payments'] },
    })
  })

  it('links to the provisioning settings screen (T019: also reachable from edit, not just detail)', async () => {
    await renderWithRouter(<AdminApplicationEditPage csrfToken="csrf" detail={detail} />)

    expect(screen.getByRole('button', { name: /Provisioning/i })).toHaveAttribute(
      'href',
      '/admin/applications/app-1/provisioning',
    )
  })

  //spec:covers EX-APPLICATION-002-01: 編集画面は `client_id` を通常の OIDC 設定フォームの中に置き、
  // 資格情報の節を同じ保存フォームの外の最上位カードとして分ける。
  it('places client secret management outside the settings form in its own top-level card', async () => {
    const oidcDetail: AdminApplicationDetailResponse = {
      sign_in_policy: inheritedPolicy,
      application: app,
      oidc: {
        client_id: 'client-1',
        client_type: 'confidential',
        redirect_uris: ['https://app.example/callback'],
        grant_types: ['authorization_code'],
        response_types: ['code'],
        token_endpoint_auth_method: 'client_secret_basic',
        scope: 'openid',
        require_pushed_authorization_requests: false,
        dpop_bound_access_tokens: false,
        fapi_profile: 'none',
        client_secret_rotatable: true,
        secret_credentials: [
          {
            credential_id: 'credential-1',
            created_at: '2026-08-01T00:00:00Z',
            status: 'active',
          },
        ],
        sub_source_attribute: '',
        rules: [],
        mcp_entitlement_resource_ids: [],
      },
    }
    await renderWithRouter(<AdminApplicationEditPage csrfToken="csrf" detail={oidcDetail} />)

    const secretRegion = screen.getByRole('region', { name: t.secretManagementHeading })
    const settingsForm = screen.getByRole('button', { name: t.save }).closest('form')
    const clientID = screen.getByText('client-1')

    expect(settingsForm).not.toContainElement(secretRegion)
    expect(clientID.closest('form')).toBe(settingsForm)
    expect(secretRegion).not.toBe(settingsForm?.parentElement)
  })
})

const oidcDetailOf = (redirectURI: string, name = app.name): AdminApplicationDetailResponse => ({
  sign_in_policy: inheritedPolicy,
  application: { ...app, name },
  oidc: {
    client_id: 'client-1',
    client_type: 'confidential',
    redirect_uris: [redirectURI],
    grant_types: ['authorization_code'],
    response_types: ['code'],
    token_endpoint_auth_method: 'client_secret_basic',
    scope: 'openid',
    require_pushed_authorization_requests: false,
    dpop_bound_access_tokens: false,
    fapi_profile: 'none',
    client_secret_rotatable: false,
    secret_credentials: [],
    sub_source_attribute: 'user_id',
    rules: [],
    mcp_entitlement_resource_ids: [],
  },
})

describe('AdminApplicationEditPage saving an OIDC application', () => {
  const callback = 'https://app.example/callback'
  const next = 'https://next.example/callback'
  const lists = response(200, { assignments: [], categories: [], groups: [], users: [] })
  const writesOf = (fetchMock: ReturnType<typeof mock>) =>
    (fetchMock.mock.calls as [string, RequestInit?][])
      .filter(([, init]) => init?.method && init.method !== 'GET')
      .map(([url, init]) => [init?.method, String(url).replace(/^.*\/applications\/app-1/, '')])

  async function renderAndEdit(save: () => unknown, icon: () => unknown = () => lists) {
    const assign = mock()
    stubGlobal('location', { ...window.location, assign })
    const fetchMock = mock((url: string, init?: RequestInit) => {
      if (url.endsWith('/oidc-settings') && init?.method === 'PATCH') return Promise.resolve(save())
      if (url.endsWith('/icon')) return Promise.resolve(icon())
      return Promise.resolve(lists)
    })
    stubGlobal('fetch', fetchMock)
    await renderWithRouter(
      <AdminApplicationEditPage csrfToken="csrf" detail={oidcDetailOf(callback)} />,
    )
    fireEvent.change(screen.getByLabelText(t.nameFieldLabel), { target: { value: 'Renamed App' } })
    const redirects = screen.getByLabelText(new RegExp(t.redirectUriFieldLabel))
    fireEvent.change(redirects, { target: { value: next } })
    return { assign, fetchMock, redirects }
  }
  const clickSave = () => fireEvent.click(screen.getByRole('button', { name: t.save }))

  afterEach(() => restoreGlobals())

  //spec:covers REQ-APPLICATION-024: 基本情報と OIDC 設定を一つの要求で送ること
  it('sends the name and the redirect URI in one request', async () => {
    const { assign, fetchMock } = await renderAndEdit(() =>
      response(200, oidcDetailOf(next, 'Renamed App')),
    )
    clickSave()
    await waitFor(() => expect(assign).toHaveBeenCalled())
    expect(writesOf(fetchMock)).toEqual([['PATCH', '/oidc-settings']])
    const body = (fetchMock.mock.calls as [string, RequestInit?][]).find(([url]) =>
      url.endsWith('/oidc-settings'),
    )?.[1]?.body
    expect(JSON.parse(String(body))).toEqual({
      application: { name: 'Renamed App' },
      oidc: { redirect_uris: [next] },
    })
  })

  //spec:covers REQ-APPLICATION-024: 拒否された欄を示し、入力を残すこと
  it('marks the refused field and keeps the input', async () => {
    const { assign, redirects } = await renderAndEdit(() =>
      response(400, {
        type: 'urn:idmagic:error:invalid_request',
        detail: 'redirect_uris is refused',
        fields: ['oidc.redirect_uris'],
      }),
    )
    clickSave()
    await waitFor(() => expect(redirects).toHaveAttribute('aria-invalid', 'true'))
    expect(redirects).toHaveAccessibleDescription(
      t.refusedFieldError.replace('{detail}', 'redirect_uris is refused'),
    )
    expect(redirects).toHaveValue(next)
    expect(screen.getByLabelText(t.nameFieldLabel)).toHaveValue('Renamed App')
    expect(assign).not.toHaveBeenCalled()
  })

  //spec:covers REQ-APPLICATION-024: 編集の競合を示し、入力を残すこと
  it('reports an edit conflict and keeps the input', async () => {
    const { assign, redirects } = await renderAndEdit(() =>
      response(412, { type: 'urn:idmagic:error:precondition_failed' }),
    )
    clickSave()
    expect(await screen.findByText(commonDictionary.en.editConflict)).toBeInTheDocument()
    expect(redirects).toHaveValue(next)
    expect(assign).not.toHaveBeenCalled()
  })

  //spec:covers REQ-APPLICATION-024: アイコンだけの失敗を保存済みの変更と分けて示し、再送でほかの変更を送り直さないこと
  it('separates an icon failure from the saved settings and retries only the icon', async () => {
    const { assign, fetchMock } = await renderAndEdit(
      () => response(200, oidcDetailOf(next, 'Renamed App')),
      () => response(400, { type: 'urn:idmagic:error:invalid_icon', detail: 'bad image' }),
    )
    const png = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])
    fireEvent.change(screen.getByLabelText(t.iconImageFieldLabel), {
      target: { files: [new File([png], 'logo.png', { type: 'image/png' })] },
    })
    await screen.findByText('logo.png')
    clickSave()
    const message = t.iconChangeFailedError.replace('{reason}', 'bad image')
    expect(await screen.findByText(message)).toBeInTheDocument()
    clickSave()
    await waitFor(() => expect(writesOf(fetchMock)).toHaveLength(3))
    expect(writesOf(fetchMock)).toEqual([
      ['PATCH', '/oidc-settings'],
      ['POST', '/icon'],
      ['POST', '/icon'],
    ])
    expect(assign).not.toHaveBeenCalled()
  })
})

describe('AdminApplicationEditPage for Microsoft 365', () => {
  beforeEach(() => {
    stubGlobal(
      'fetch',
      mock().mockResolvedValue(
        response(200, { assignments: [], categories: [], groups: [], users: [] }),
      ),
    )
  })
  afterEach(() => restoreGlobals())

  //spec:covers REQ-APPLICATION-019: 削除の保護と無関係に、Microsoft Entra ID のアプリの WS-Fed の設定を編集の画面で変えさせないこと。
  it('does not offer the WS-Fed settings of a Microsoft 365 application without domains', async () => {
    await renderWithRouter(
      <AdminApplicationEditPage
        csrfToken="csrf"
        detail={{
          sign_in_policy: inheritedPolicy,
          application: { ...app, protocol: { type: 'wsfed', wtrealm: ENTRA_REALM } },
          wsfed: {
            wtrealm: ENTRA_REALM,
            reply_urls: [],
          } as unknown as AdminApplicationDetailResponse['wsfed'],
        }}
      />,
    )

    expect(screen.queryByLabelText(t.replyUrlFieldLabel)).not.toBeInTheDocument()
  })

  //spec:covers REQ-WSFEDERATION-004: 本人編集不可で大小文字を区別しない一意属性と委譲認証先を設定する。
  it('saves a WS-Trust identifier using only eligible attributes and connectors', async () => {
    stubGlobal('location', { ...window.location, assign: mock() })
    const fetchMock = mock((_url: string, _init?: RequestInit) =>
      Promise.resolve(response(200, { assignments: [], categories: [], groups: [], users: [] })),
    )
    stubGlobal('fetch', fetchMock)
    const attribute = {
      key: 'ad_upn',
      type: 'string' as const,
      multi_valued: false,
      required: false,
      editable_by_user: false,
      unique: true,
      case_insensitive: true,
      visibility: 'admin_readable' as const,
      pii: true,
    }
    const connector = {
      id: 'ad',
      display_name: 'Corporate AD',
      status: 'active' as const,
      delegated_authentication_enabled: true,
      created_at: '2026-01-01T00:00:00Z',
      accidental_deletion_count_threshold: 10,
      accidental_deletion_percent_threshold: 5,
    }
    await renderWithRouter(
      <AdminApplicationEditPage
        csrfToken="csrf"
        detail={{
          sign_in_policy: inheritedPolicy,
          application: { ...app, protocol: { type: 'wsfed', wtrealm: ENTRA_REALM } },
          wsfed: {
            wtrealm: ENTRA_REALM,
            reply_urls: [],
          } as unknown as AdminApplicationDetailResponse['wsfed'],
        }}
        userAttributes={[attribute, { ...attribute, key: 'editable', editable_by_user: true }]}
        directoryConnectors={[
          connector,
          { ...connector, id: 'disabled', delegated_authentication_enabled: false },
        ]}
      />,
    )
    const attributeControl = screen.getByLabelText(t.usernameTokenAttribute)
    expect(await selectOptionValues(attributeControl)).toEqual(['', 'ad_upn'])
    await chooseSelectValue(attributeControl, 'ad_upn')
    const connectorControl = screen.getByLabelText(t.usernameTokenConnector)
    expect(await selectOptionValues(connectorControl)).toEqual(['ad'])
    await chooseSelectValue(connectorControl, 'ad')
    fireEvent.click(screen.getByRole('button', { name: t.save }))
    await new Promise((resolve) => setTimeout(resolve, 0))
    const writes = fetchMock.mock.calls.filter(
      ([url, init]) => String(url).endsWith('/wsfed') && init?.method === 'PATCH',
    )
    expect(writes).toHaveLength(1)
    expect(JSON.parse(String(writes[0]?.[1]?.body))).toEqual({
      username_token_identifier: { attribute_key: 'ad_upn', connector_id: 'ad' },
    })
  })

  //spec:covers REQ-APPLICATION-009: 上書きのリスクの規則は、基本の規則と並べて表示し、変えずに保存しても失われない。
  it('keeps the sign-in risk rule of an override when nothing changes', async () => {
    stubGlobal('location', { ...window.location, assign: mock() })
    const fetchMock = mock((_url: string, _init?: RequestInit) =>
      Promise.resolve(response(200, { assignments: [], categories: [], groups: [], users: [] })),
    )
    stubGlobal('fetch', fetchMock)
    const policyDetail: AdminApplicationDetailResponse = {
      application: app,
      sign_in_policy: {
        policy: {
          application_id: 'app-1',
          created_at: '2026-01-01T00:00:00Z',
          updated_at: '2026-01-01T00:00:00Z',
          rules: [
            {
              rule_id: 'base',
              name: 'app-override',
              enabled: true,
              required_authn: { strength: 'password' },
              condition: {},
            },
            {
              rule_id: 'risk',
              name: 'sign-in-risk',
              enabled: true,
              required_authn: { strength: 'password' },
              condition: { min_sign_in_risk: 'high' },
              block_access: true,
            },
          ],
        },
        tenant_default: {
          tenant_id: 't',
          rules: [],
          created_at: '2026-01-01T00:00:00Z',
          updated_at: '2026-01-01T00:00:00Z',
        },
        effective_rules: [],
        weaker_than_default: false,
      },
    }
    await renderWithRouter(<AdminApplicationEditPage csrfToken="csrf" detail={policyDetail} />)

    expect(screen.getByLabelText(risk.actionLabel)).toHaveTextContent(risk.actionBlock)
    fireEvent.submit(
      screen.getByRole('button', { name: t.save }).closest('form') as HTMLFormElement,
    )
    await new Promise((resolve) => setTimeout(resolve, 0))
    const policyWrites = fetchMock.mock.calls.filter(
      ([url, init]) =>
        String(url).includes('sign-in-policy') && init?.method && init.method !== 'GET',
    )
    expect(policyWrites).toEqual([])
  })
})
