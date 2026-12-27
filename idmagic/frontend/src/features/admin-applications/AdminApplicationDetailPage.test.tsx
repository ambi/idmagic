import type {
  AdminApplicationDetailResponse,
  AdminApplicationResponse,
  AppSignInPolicyResponse,
  ListEntraFederationDomainsHttpResponse,
} from '../../types'
import { afterEach, describe, it, expect, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { screen, fireEvent, within } from '@testing-library/react'
import { renderWithRouter } from '../../test/renderWithRouter'
import { AdminApplicationDetailPage } from './AdminApplicationDetailPage'
import { adminApplicationsDictionary } from './AdminApplicationsPage.i18n'
import { editURL } from './AdminApplicationsShared'
import { ENTRA_REALM, entraDomainURL } from '../admin-entra-federation/entraNavigation'

const t = adminApplicationsDictionary.en

const response = (status: number, body: unknown = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
})

const assignmentFetch = mock((url: string) => {
  if (url.includes('/assignments')) return Promise.resolve(response(200, { assignments: [] }))
  if (url.includes('/users')) return Promise.resolve(response(200, { users: [] }))
  return Promise.resolve(response(200, { groups: [] }))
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

const integrationEndpoints = {
  issuer: 'https://idp.example/realms/acme',
  oauth: {
    openid_configuration: 'https://idp.example/realms/acme/.well-known/openid-configuration',
    oauth_authorization_server:
      'https://idp.example/realms/acme/.well-known/oauth-authorization-server',
    authorization_endpoint: 'https://idp.example/realms/acme/authorize',
    token_endpoint: 'https://idp.example/realms/acme/token',
    userinfo_endpoint: 'https://idp.example/realms/acme/userinfo',
    jwks_uri: 'https://idp.example/realms/acme/jwks',
    revocation_endpoint: 'https://idp.example/realms/acme/revoke',
    introspection_endpoint: 'https://idp.example/realms/acme/introspect',
    end_session_endpoint: 'https://idp.example/realms/acme/end_session',
    registration_endpoint: 'https://idp.example/realms/acme/register',
    pushed_authorization_request_endpoint: 'https://idp.example/realms/acme/par',
    device_authorization_endpoint: 'https://idp.example/realms/acme/device_authorization',
  },
  saml: {
    entity_id: 'https://idp.example/realms/acme',
    metadata_url: 'https://idp.example/realms/acme/saml/metadata',
    sso_url: 'https://idp.example/realms/acme/saml/sso',
    slo_url: 'https://idp.example/realms/acme/saml/slo',
    signing_certificate: {
      download_url: 'https://idp.example/realms/acme/saml/signing-certificate.pem',
      fingerprint_sha256: 'AA:BB:CC',
      not_before: '2026-01-01T00:00:00Z',
      not_after: '2036-01-01T00:00:00Z',
    },
  },
  ws_federation: {
    realm: 'https://idp.example/realms/acme',
    metadata_url:
      'https://idp.example/realms/acme/federationmetadata/2007-06/federationmetadata.xml',
    passive_logon_url: 'https://idp.example/realms/acme/wsfed',
    active_logon_url: 'https://idp.example/realms/acme/trust/usernamemixed',
    metadata_exchange_url: 'https://idp.example/realms/acme/trust/mex',
  },
  apis: {
    management_api_base_url: 'https://idp.example/realms/acme/api/admin',
    scim_base_url: 'https://idp.example/realms/acme/scim/v2',
    account_api_base_url: 'https://idp.example/realms/acme/api/account',
  },
}

describe('AdminApplicationDetailPage', () => {
  afterEach(() => restoreGlobals())

  //spec:covers REQ-APPLICATION-017: 組み込みアプリケーションの詳細から削除を開始できない。
  it('hides deletion for a protected application', async () => {
    stubGlobal('fetch', assignmentFetch)
    await renderWithRouter(
      <AdminApplicationDetailPage
        csrfToken="csrf"
        detail={{ ...detail, application: { ...app, deletion_protected: true } }}
        integrationEndpoints={integrationEndpoints}
      />,
    )
    expect(screen.queryByRole('button', { name: t.delete })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: t.edit })).toBeInTheDocument()
  })

  it('shows an error and keeps the confirmation open when deletion fails', async () => {
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(409, { message: 'Could not delete the application.' }))),
    )
    await renderWithRouter(
      <AdminApplicationDetailPage
        csrfToken="csrf"
        detail={detail}
        integrationEndpoints={integrationEndpoints}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: t.delete }))
    fireEvent.click(screen.getByRole('button', { name: t.confirmDelete }))

    expect(await screen.findByText('Could not delete the application.')).toBeInTheDocument()
  })

  //spec:covers EX-APPLICATION-001-01: OIDC アプリケーションの詳細は、登録済みの RP 設定とは別の見出しで
  // IdMagic の Discovery URL を示し、`client_id` を表示し、クライアントシークレットは表示しない。
  it('shows OIDC RP setup guidance separately from registered application settings', async () => {
    stubGlobal('fetch', assignmentFetch)
    const oidcDetail: AdminApplicationDetailResponse = {
      sign_in_policy: inheritedPolicy,
      application: app,
      oidc: {
        client_id: 'client-1',
        client_type: 'confidential',
        redirect_uris: ['https://rp.example/callback'],
        grant_types: ['authorization_code', 'refresh_token'],
        response_types: ['code'],
        token_endpoint_auth_method: 'client_secret_basic',
        scope: 'openid profile email',
        require_pushed_authorization_requests: false,
        dpop_bound_access_tokens: false,
        fapi_profile: 'none',
        client_secret_rotatable: true,
        secret_credentials: [],
        sub_source_attribute: 'user_id',
        rules: [],
        mcp_entitlement_resource_ids: [],
      },
    }
    await renderWithRouter(
      <AdminApplicationDetailPage
        csrfToken="csrf"
        detail={oidcDetail}
        integrationEndpoints={integrationEndpoints}
      />,
    )
    expect(screen.getByRole('heading', { name: t.idmagicSetupHeading })).toBeInTheDocument()
    expect(screen.getByText(integrationEndpoints.oauth.openid_configuration)).toBeInTheDocument()
    expect(screen.getAllByText('client-1').length).toBeGreaterThan(0)
    expect(screen.queryByText(/client secret/i)).not.toBeInTheDocument()

    // Scope and grant types render as one-per-line (UriList), not space/comma-joined text (T017).
    expect(screen.getByText('openid')).toBeInTheDocument()
    expect(screen.getByText('email')).toBeInTheDocument()
    expect(screen.queryByText('openid profile email')).not.toBeInTheDocument()
    expect(screen.getByText('refresh_token')).toBeInTheDocument()
    expect(screen.queryByText('authorization_code, refresh_token')).not.toBeInTheDocument()
  })

  //spec:covers EX-APPLICATION-001-01: SAML アプリケーションの詳細は、接続先へ設定する IdP メタデータ URL、
  // entityID、SSO URL、SLO URL、署名証明書をそろえて示す。
  it('shows SAML SP setup guidance and certificate download', async () => {
    stubGlobal('fetch', assignmentFetch)
    const samlApp = { ...app, protocol: { type: 'saml' as const, entity_id: 'https://sp.example' } }
    const samlDetail: AdminApplicationDetailResponse = {
      sign_in_policy: inheritedPolicy,
      application: samlApp,
      saml: {
        idp_profile_id: 'default',
        entity_id: 'https://sp.example',
        acs_urls: ['https://sp.example/acs'],
        slo_url: '',
        audience: '',
        name_id_format: 'urn:oasis:names:tc:SAML:2.0:nameid-format:persistent',
        name_id_source: 'user_id',
        sign_assertion: true,
        sign_response: false,
        want_authn_requests_signed: false,
        authn_request_signing_certificate_pem: '',
        rules: [],
      },
    }
    const dedicatedProfile = {
      profile: {
        tenant_id: 'tenant-1',
        profile_id: 'partner',
        name: 'Partner trust',
        mode: 'dedicated' as const,
        is_default: false,
        created_at: '2026-01-01T00:00:00Z',
        updated_at: '2026-01-01T00:00:00Z',
      },
      entity_id: 'https://idp.example/realms/acme/saml/idp/partner',
      metadata_url: 'https://idp.example/realms/acme/saml/idp/partner/metadata',
      sso_url: 'https://idp.example/realms/acme/saml/idp/partner/sso',
      slo_url: 'https://idp.example/realms/acme/saml/idp/partner/slo',
      signing_certificate_url:
        'https://idp.example/realms/acme/saml/idp/partner/signing-certificate.pem',
      signing_certificate_fingerprint_sha256: 'DD:EE:FF',
      service_provider_count: 1,
    }
    samlDetail.saml!.idp_profile_id = dedicatedProfile.profile.profile_id
    await renderWithRouter(
      <AdminApplicationDetailPage
        csrfToken="csrf"
        detail={samlDetail}
        integrationEndpoints={integrationEndpoints}
        samlIDPProfiles={[dedicatedProfile]}
      />,
    )
    expect(screen.getByText(dedicatedProfile.metadata_url)).toBeInTheDocument()
    expect(screen.getByText(dedicatedProfile.entity_id)).toBeInTheDocument()
    expect(screen.getByText(dedicatedProfile.sso_url)).toBeInTheDocument()
    expect(screen.getByText(dedicatedProfile.slo_url)).toBeInTheDocument()
    expect(
      screen.getByText(dedicatedProfile.signing_certificate_fingerprint_sha256),
    ).toBeInTheDocument()
    expect(screen.getByRole('button', { name: t.downloadSigningCertificate })).toHaveAttribute(
      'href',
      dedicatedProfile.signing_certificate_url,
    )
  })
})

describe('AdminApplicationDetailPage for Microsoft 365', () => {
  afterEach(() => restoreGlobals())

  const microsoft365: AdminApplicationDetailResponse = {
    sign_in_policy: inheritedPolicy,
    application: {
      ...app,
      id: 'm365-app',
      name: 'Microsoft 365',
      protocol: { type: 'wsfed', wtrealm: ENTRA_REALM },
    },
    wsfed: { wtrealm: ENTRA_REALM } as AdminApplicationDetailResponse['wsfed'],
  }
  const contoso: ListEntraFederationDomainsHttpResponse['domains'][number] = {
    domain: 'contoso.com',
    issuer_uri: 'urn:contoso',
    verification: { status: 'matched' },
  }

  //spec:covers REQ-APPLICATION-019: 連携したドメインが残る間に削除を選ぶと、削除を要求せず、ドメインの解除の入口と無効化の案内を表示すること。
  it('explains why a Microsoft 365 application with domains cannot be deleted', async () => {
    const fetch = mock((url: string, _init?: RequestInit) => assignmentFetch(url))
    stubGlobal('fetch', fetch)
    await renderWithRouter(
      <AdminApplicationDetailPage
        csrfToken="csrf"
        detail={microsoft365}
        integrationEndpoints={integrationEndpoints}
        entraFederation={{ entra_tenant_id: 'tenant', domains: [contoso] }}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: t.delete }))

    const guidance = screen.getByTestId('microsoft-365-deletion-blocked')
    expect(guidance).toHaveTextContent(t.microsoft365DeletionBlocked)
    expect(guidance).toHaveTextContent(t.microsoft365DisableInstead)
    expect(within(guidance).getByRole('link', { name: 'contoso.com' })).toHaveAttribute(
      'href',
      entraDomainURL('m365-app', 'contoso.com'),
    )
    expect(within(guidance).getByRole('link', { name: t.edit })).toHaveAttribute(
      'href',
      editURL('m365-app'),
    )
    expect(screen.queryByRole('button', { name: t.confirmDelete })).not.toBeInTheDocument()
    expect(fetch.mock.calls.some(([, init]) => init?.method === 'DELETE')).toBe(false)
  })

  //spec:covers REQ-APPLICATION-019: 削除が entra_relying_party で拒否されたら、同じ案内を表示し、連携したドメインを取り直すこと。
  it('shows the same guidance and reloads the domains when the deletion is refused', async () => {
    stubGlobal(
      'fetch',
      mock((url: string, init?: RequestInit) => {
        if (init?.method === 'DELETE') {
          return Promise.resolve(
            response(409, {
              type: 'urn:idmagic:error:entra_relying_party',
              title: 'Entra relying party',
              status: 409,
            }),
          )
        }
        if (url.includes('/domains')) {
          return Promise.resolve(response(200, { entra_tenant_id: 'tenant', domains: [contoso] }))
        }
        if (url.endsWith('/applications/m365-app')) {
          return Promise.resolve(response(200, { application: microsoft365.application }))
        }
        return assignmentFetch(url)
      }),
    )
    await renderWithRouter(
      <AdminApplicationDetailPage
        csrfToken="csrf"
        detail={microsoft365}
        integrationEndpoints={integrationEndpoints}
        entraFederation={{ entra_tenant_id: 'tenant', domains: [] }}
      />,
    )

    fireEvent.click(screen.getByRole('button', { name: t.delete }))
    fireEvent.click(screen.getByRole('button', { name: t.confirmDelete }))

    const guidance = await screen.findByTestId('microsoft-365-deletion-blocked')
    expect(await within(guidance).findByRole('link', { name: 'contoso.com' })).toBeInTheDocument()
    expect(screen.getByTestId('microsoft-365-federation')).toHaveTextContent('contoso.com')
  })
})
