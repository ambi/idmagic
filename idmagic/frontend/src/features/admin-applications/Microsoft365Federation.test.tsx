import { render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'bun:test'
import { entraVerificationStatusDictionary } from '../../components/EntraVerificationStatusBadge.i18n'
import { unassignedEntraWarningDictionary } from '../../components/UnassignedEntraWarning.i18n'
import { LocaleProvider } from '../../lib/i18n'
import { restoreGlobals } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import { Microsoft365Federation } from './Microsoft365Federation'
import { microsoft365FederationDictionary } from './Microsoft365Federation.i18n'

const t = microsoft365FederationDictionary.en
const status = entraVerificationStatusDictionary.en
const warning = unassignedEntraWarningDictionary.en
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
      screen.getByRole('heading', {
        name: microsoft365FederationDictionary.ja.microsoft365Heading,
      }),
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
      screen.getByText(microsoft365FederationDictionary.ja.protocolReasonNotice),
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
    expect(contoso.closest('li')).toHaveTextContent(status.statusUnverified)
    expect(
      screen
        .getByRole('link', { name: t.viewDomainDetail.replace('{domain}', 'fabrikam.com') })
        .closest('li'),
    ).toHaveTextContent(status.statusStale)
    expect(screen.getByText(t.addDomainFederation).closest('a')).toHaveAttribute(
      'href',
      `/admin/applications/${APP}/entra/new`,
    )
    // 解除は切り戻しを確かめるドメインの詳細だけが行う。
    expect(screen.queryByRole('button', { name: 'Disconnect' })).toBeNull()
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
    expect(screen.getByTestId('entra-unassigned-warning')).toHaveTextContent(
      warning.unassignedWarning,
    )
    expect(screen.getByText(warning.openAssignments).closest('a')).toHaveAttribute(
      'href',
      `/admin/applications/${APP}/edit#assignments`,
    )
  })
})
