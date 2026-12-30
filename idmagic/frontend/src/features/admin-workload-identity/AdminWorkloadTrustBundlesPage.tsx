import { IconPlus, IconShieldCheck } from '@tabler/icons-react'
import { useState } from 'react'
import { listWorkloadTrustBundles } from '../../api/admin'
import { getWagSettings, listWagProviders } from '../../api/wag'
import { AdminShell } from '../../components/AdminShell'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { EnabledStatusBadge } from '../../components/EnabledStatusBadge'
import {
  workloadIdentityDetailURL,
  workloadIdentityCreateURL,
  wagProviderDetailURL,
} from '../../lib/workloadIdentityNavigation'
import { AgentsTabs } from '../../components/AgentsTabs'
import { useDictionary, useLocale } from '../../lib/i18n'
import type {
  AdminAuditEventResponse,
  WagProviderResponse,
  WagSettings,
  WorkloadTrustBundleResponse,
} from '../../types'
import { adminWorkloadIdentityDictionary } from './AdminWorkloadIdentityPage.i18n'
import { wagDictionary } from './Wag.i18n'
import { WagAcceptanceCard } from './WagAcceptanceCard'
import { AttestationRejectionsCard } from './AttestationRejectionsCard'
import { attestationRejections, formatDateTime, issuerLabel, profileLabel } from './presentation'

// AdminWorkloadTrustBundlesPage は、信頼バンドル（OIDC、SPIFFE）と WAG の発行元を一つにした参照専用の一覧。登録は専用ルート (new)、
// 状態変更と削除は詳細画面に置く。一覧から直接消せると、カスケードで消えるバインディングを
// 見ないまま操作できてしまう。
export function AdminWorkloadTrustBundlesPage({
  csrfToken,
  actorUsername,
  trustBundles: initial,
  wagProviders: initialProviders,
  wagSettings: initialSettings,
  rejectionEvents,
  rejectionsUnavailable = false,
  rejectionsTruncated = false,
}: {
  csrfToken: string
  actorUsername?: string
  trustBundles: WorkloadTrustBundleResponse[]
  wagProviders: WagProviderResponse[]
  wagSettings: WagSettings
  rejectionEvents: AdminAuditEventResponse[]
  rejectionsUnavailable?: boolean
  rejectionsTruncated?: boolean
}) {
  const t = useDictionary(adminWorkloadIdentityDictionary)
  const wag = useDictionary(wagDictionary)
  const [trustBundles, setTrustBundles] = useState(initial)
  const [wagProviders, setWagProviders] = useState(initialProviders)
  const [wagSettings, setWagSettings] = useState(initialSettings)
  const total = trustBundles.length + wagProviders.length
  async function refresh() {
    const [bundles, providers, settings] = await Promise.all([
      listWorkloadTrustBundles(),
      listWagProviders(),
      getWagSettings(),
    ])
    setTrustBundles(bundles)
    setWagProviders(providers)
    setWagSettings(settings)
  }
  const { locale } = useLocale()
  const rejections = attestationRejections(rejectionEvents)

  return (
    <AdminShell
      active="agents"
      actorUsername={actorUsername}
      title={t.pageTitle}
      description={t.pageDescription}
      list={{
        total,
        displayed: total,
        onRefresh: refresh,
      }}
      actions={
        <Button nativeButton={false} render={<a href={workloadIdentityCreateURL()} />}>
          <IconPlus size={17} aria-hidden="true" />
          {t.registerTrustBundle}
        </Button>
      }
    >
      <AgentsTabs current="issuers" />
      <Card className="overflow-hidden">
        <table className="w-full text-sm">
          <thead className="bg-slate-50 text-left text-xs font-semibold uppercase tracking-wide text-slate-500">
            <tr>
              <th className="px-4 py-3">{t.tableHeaderName}</th>
              <th className="px-4 py-3">{t.tableHeaderProfile}</th>
              <th className="px-4 py-3">{t.tableHeaderTrustDomain}</th>
              <th className="px-4 py-3">{t.tableHeaderIssuer}</th>
              <th className="px-4 py-3">{t.tableHeaderStatus}</th>
              <th className="px-4 py-3">{t.tableHeaderJwksCachedAt}</th>
              <th className="px-4 py-3 text-right" />
            </tr>
          </thead>
          <tbody>
            {trustBundles.map((bundle) => (
              <tr key={bundle.id} className="border-t border-slate-100 hover:bg-slate-50">
                <td className="px-4 py-3 font-semibold text-slate-900">{bundle.name}</td>
                <td className="px-4 py-3 text-slate-600">{profileLabel(bundle, t)}</td>
                <td className="px-4 py-3 text-slate-600">{bundle.trust_domain}</td>
                <td className="break-all px-4 py-3 font-mono text-xs text-slate-600">
                  {issuerLabel(bundle, t)}
                </td>
                <td className="px-4 py-3">
                  <EnabledStatusBadge status={bundle.status} t={t} />
                </td>
                <td className="px-4 py-3 text-xs text-slate-600">
                  {formatDateTime(bundle.jwks_cached_at, locale)}
                </td>
                <td className="px-4 py-3 text-right">
                  <Button
                    variant="outline"
                    nativeButton={false}
                    render={<a href={workloadIdentityDetailURL(bundle.id)} />}
                  >
                    {t.detail}
                  </Button>
                </td>
              </tr>
            ))}
            {wagProviders.map((provider) => (
              <tr key={provider.id} className="border-t border-slate-100 hover:bg-slate-50">
                <td className="px-4 py-3 font-semibold text-slate-900">{provider.name}</td>
                <td className="px-4 py-3 text-slate-600">
                  {provider.profile === 'wag' ? wag.generic : wag.claude}
                </td>
                <td className="px-4 py-3 text-slate-600">—</td>
                <td className="break-all px-4 py-3 font-mono text-xs text-slate-600">
                  {provider.issuer}
                </td>
                <td className="px-4 py-3">
                  <EnabledStatusBadge status={provider.enabled ? 'enabled' : 'disabled'} t={t} />
                </td>
                <td className="px-4 py-3 text-xs text-slate-600">—</td>
                <td className="px-4 py-3 text-right">
                  <Button
                    variant="outline"
                    nativeButton={false}
                    render={<a href={wagProviderDetailURL(provider.id)} />}
                  >
                    {t.detail}
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {total === 0 ? (
          <div className="flex min-h-40 flex-col items-center justify-center px-6 text-center text-sm text-slate-500">
            <IconShieldCheck size={24} className="text-slate-400" aria-hidden="true" />
            <p className="mt-3">{t.emptyNotice}</p>
          </div>
        ) : null}
      </Card>

      <WagAcceptanceCard csrfToken={csrfToken} settings={wagSettings} onChange={setWagSettings} />

      {/* テナント全体の直近の拒否。未登録の発行者による拒否は trustBundleId を持たないため、
          どの詳細画面にも現れない。ここが唯一それを見られる場所になる。 */}
      <AttestationRejectionsCard
        rejections={rejections}
        unavailable={rejectionsUnavailable}
        truncated={rejectionsTruncated}
        trustBundles={trustBundles}
        t={t}
      />
    </AdminShell>
  )
}
