import { screen, within } from '@testing-library/react'
import { describe, expect, it } from 'bun:test'
import type {
  AdminAuditEventResponse,
  WagProviderResponse,
  WorkloadTrustBundleResponse,
} from '../../types'
import { renderWithRouter } from '../../test/renderWithRouter'
import { agentsTabsDictionary } from '../../components/AgentsTabs.i18n'
import { adminWorkloadIdentityDictionary } from './AdminWorkloadIdentityPage.i18n'
import { AdminWorkloadTrustBundlesPage } from './AdminWorkloadTrustBundlesPage'
import { wagDictionary } from './Wag.i18n'

const t = adminWorkloadIdentityDictionary.en
const agentsText = agentsTabsDictionary.en

const bundle: WorkloadTrustBundleResponse = {
  id: 'bundle-1',
  tenant_id: 'tenant-a',
  name: 'prod-cluster',
  profile: 'oidc',
  trust_domain: 'example.org',
  issuer: 'https://issuer.example',
  jwks_uri: 'https://issuer.example/keys',
  has_inline_jwks: false,
  accepted_audiences: ['idmagic'],
  max_subject_token_ttl_seconds: 3600,
  include_subject_in_tokens: false,
  status: 'enabled',
  created_at: '2026-08-16T00:00:00Z',
  jwks_cached_at: '2026-08-16T02:00:00Z',
}

const wagProvider: WagProviderResponse = {
  id: 'wag-1',
  name: 'Platform',
  issuer: 'https://platform.example',
  profile: 'wag',
  identity_claim: 'sub',
  enabled: true,
}

const rejection: AdminAuditEventResponse = {
  id: 'event-1',
  tenant_id: 'tenant-a',
  type: 'WorkloadAttestationRejected',
  occurred_at: '2026-08-16T03:00:00Z',
  payload: { tenantId: 'tenant-a', reason: 'invalid_signature', trustBundleId: 'bundle-1' },
}

const renderList = (
  props: Partial<Parameters<typeof AdminWorkloadTrustBundlesPage>[0]> = {},
  options?: Parameters<typeof renderWithRouter>[1],
) =>
  renderWithRouter(
    <AdminWorkloadTrustBundlesPage
      csrfToken="csrf"
      trustBundles={[]}
      wagProviders={[]}
      wagSettings={{ enabled: false }}
      rejectionEvents={[]}
      {...props}
    />,
    options,
  )

describe('AdminWorkloadTrustBundlesPage', () => {
  it('shows the trust domain, issuer, status, and JWKS freshness the operator needs to triage', async () => {
    await renderList({ trustBundles: [bundle] })

    expect(screen.getByRole('heading', { name: t.pageTitle })).toBeInTheDocument()
    expect(screen.getByText('example.org')).toBeInTheDocument()
    expect(screen.getByText('https://issuer.example')).toBeInTheDocument()
    expect(screen.getByText(t.statusEnabled)).toBeInTheDocument()
    // jwks_cached_at はロケール依存の表記なので、未設定を表す em ダッシュでないことだけを見る。
    expect(screen.queryByText('—')).not.toBeInTheDocument()
  })

  //spec:covers REQ-WORKLOADIDENTITY-026: エージェントの一覧と並ぶタブとして開く。
  it('is a tab next to the agents list', async () => {
    await renderList()
    const tabs = within(screen.getByRole('navigation', { name: agentsText.tabsLabel }))
    expect(tabs.getByRole('link', { name: agentsText.agentsTab })).toHaveAttribute(
      'href',
      expect.stringContaining('/admin/agents'),
    )
    expect(tabs.getByRole('link', { name: agentsText.issuersTab })).toHaveAttribute(
      'aria-current',
      'page',
    )
  })

  //spec:covers REQ-WORKLOADIDENTITY-024: 四種類の発行元を種類とともに一つの一覧に示し、テナント全体の WAG の受け入れ状態を表示する。
  it('lists all four kinds of issuers together with the WAG acceptance state', async () => {
    const wag = wagDictionary.en
    await renderList({
      trustBundles: [bundle, { ...bundle, id: 'bundle-2', name: 'spire', profile: 'spiffe' }],
      wagProviders: [
        wagProvider,
        { ...wagProvider, id: 'wag-2', name: 'Claude', profile: 'claude_managed_agents' },
      ],
    })
    const rows = screen
      .getAllByRole('row')
      .slice(1)
      .map((row) => [...row.querySelectorAll('td')].slice(0, 2).map((cell) => cell.textContent))
    expect(rows).toEqual([
      ['prod-cluster', t.profileOidc],
      ['spire', t.profileSpiffe],
      ['Platform', wag.generic],
      ['Claude', wag.claude],
    ])
    expect(document.querySelector('a[href$="/wag-providers/wag-2"]')).not.toBeNull()
    expect(screen.getByRole('button', { name: wag.enableAcceptance })).toBeInTheDocument()
  })

  it('renders in Japanese when explicitly selected', async () => {
    await renderList({ trustBundles: [bundle] }, { locale: 'ja' })
    expect(
      screen.getByRole('heading', { name: adminWorkloadIdentityDictionary.ja.pageTitle }),
    ).toBeInTheDocument()
  })

  it('links registration and details to their dedicated routes', async () => {
    await renderList({ trustBundles: [bundle] })

    expect(screen.getByRole('button', { name: new RegExp(t.registerTrustBundle) })).toHaveAttribute(
      'href',
      '/admin/workload-identity/new',
    )
    expect(screen.getByRole('button', { name: t.detail })).toHaveAttribute(
      'href',
      '/admin/workload-identity/bundle-1',
    )
  })

  it('shows an empty state when nothing is registered', async () => {
    await renderList()
    expect(screen.getByText(t.emptyNotice)).toBeInTheDocument()
  })

  it('presents a rejection with a translated reason and the bundle it was attributed to', async () => {
    await renderList({ trustBundles: [bundle], rejectionEvents: [rejection] })

    expect(screen.getByText(t.reasonInvalidSignature)).toBeInTheDocument()
    expect(screen.getAllByText('prod-cluster').length).toBeGreaterThan(0)
  })

  it('still lists a rejection from an issuer no bundle covers', async () => {
    await renderList({
      trustBundles: [bundle],
      rejectionEvents: [
        { ...rejection, payload: { tenantId: 'tenant-a', reason: 'unregistered_issuer' } },
      ],
    })

    expect(screen.getByText(t.rejectionsUnknownBundle)).toBeInTheDocument()
  })

  it('says the rejection history is unreadable rather than pretending there were none', async () => {
    await renderList({ trustBundles: [bundle], rejectionsUnavailable: true })

    expect(screen.getByText(t.rejectionsLoadFailedError)).toBeInTheDocument()
    expect(screen.queryByText(t.rejectionsEmptyNotice)).not.toBeInTheDocument()
  })
})
