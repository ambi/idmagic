import { IconArrowLeft, IconRefresh } from '@tabler/icons-react'
import { useEffect, useState } from 'react'
import {
  AuthenticationAPIError,
  deleteWorkloadTrustBundle,
  disableWorkloadTrustBundle,
  enableWorkloadTrustBundle,
  refreshWorkloadTrustBundleJWKS,
  tenantURL,
} from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Toast } from '../../components/ui/toast'
import { ConfirmDialog } from '../../components/ConfirmDialog'
import { EnabledStatusBadge } from '../../components/EnabledStatusBadge'
import { workloadIdentityListURL } from '../../lib/workloadIdentityNavigation'
import { displayNameForID } from '../../lib/utils'
import { useDictionary, useLocale } from '../../lib/i18n'
import type {
  AdminAuditEventResponse,
  AgentSummaryResponse,
  AgentWorkloadBindingResponse,
  WorkloadTrustBundleResponse,
} from '../../types'
import { adminWorkloadIdentityDictionary } from './AdminWorkloadIdentityPage.i18n'
import { editURL } from './AdminWorkloadIdentityShared'
import { AttestationRejectionsCard } from './AttestationRejectionsCard'
import { takeBundleNotice } from './navigation'
import {
  attestationRejections,
  bundleConfirmation,
  formatDateTime,
  issuerLabel,
  jwksSource,
  multipleCredentialBindings,
  profileLabel,
  rejectionsForTrustBundle,
  type Confirmation,
} from './presentation'

// pendingAction は確認ダイアログが閉じるまで保留する破壊的操作。確認文と実行を 1 つに束ねて
// 持つことで、「確認したものと実行するものがずれる」経路を作らない。
type PendingAction = Confirmation & {
  confirmLabel: string
  run: () => Promise<void>
  success: string
}

export function AdminWorkloadTrustBundleDetailPage({
  csrfToken,
  actorUsername,
  trustBundle: initialTrustBundle,
  bindings,
  agents,
  rejectionEvents,
  rejectionsUnavailable = false,
  rejectionsTruncated = false,
}: {
  csrfToken: string
  actorUsername?: string
  trustBundle: WorkloadTrustBundleResponse
  bindings: AgentWorkloadBindingResponse[]
  agents: AgentSummaryResponse[]
  rejectionEvents: AdminAuditEventResponse[]
  rejectionsUnavailable?: boolean
  rejectionsTruncated?: boolean
}) {
  const [bundle, setBundle] = useState(initialTrustBundle)
  const [pending, setPending] = useState<PendingAction | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  useEffect(() => {
    const message = takeBundleNotice(initialTrustBundle.id)
    if (message) setNotice(message)
  }, [initialTrustBundle.id])
  const t = useDictionary(adminWorkloadIdentityDictionary)
  const { locale } = useLocale()

  const rejections = rejectionsForTrustBundle(attestationRejections(rejectionEvents), bundle.id)

  async function run(action: () => Promise<void>, success: string) {
    setBusy(true)
    setError('')
    setNotice('')
    try {
      await action()
      setNotice(success)
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.genericActionError)
    } finally {
      setBusy(false)
    }
  }

  // JWKS の再取得だけは成功の文言が結果 (鍵の本数) に依存するため run() を使わない。
  // 到達できなかったことは 200 応答の reachable=false で返るので、エラーとして扱う。
  async function handleRefreshJwks() {
    setBusy(true)
    setError('')
    setNotice('')
    try {
      const result = await refreshWorkloadTrustBundleJWKS(csrfToken, bundle.id)
      if (!result.reachable) {
        setError(t.jwksUnreachableError)
        return
      }
      setBundle((previous) => ({ ...previous, jwks_cached_at: result.jwks_cached_at }))
      // spiffe の信頼設定の鍵の数は、バンドルのうち JWT-SVID の検証に使う鍵だけを数える。
      const refreshedNotice =
        bundle.profile === 'spiffe' ? t.spiffeBundleRefreshedNotice : t.jwksRefreshedNotice
      setNotice(refreshedNotice.replace('{count}', String(result.key_count ?? 0)))
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.genericActionError)
    } finally {
      setBusy(false)
    }
  }

  async function confirmPending() {
    if (!pending) return
    const action = pending
    setPending(null)
    await run(action.run, action.success)
  }

  function askDeleteBundle() {
    setPending({
      ...bundleConfirmation('delete', bundle, bindings.length, t),
      confirmLabel: t.delete,
      success: t.deletedNotice.replace('{name}', bundle.name),
      run: async () => {
        await deleteWorkloadTrustBundle(csrfToken, bundle.id)
        window.location.assign(workloadIdentityListURL())
      },
    })
  }

  function askDisableBundle() {
    setPending({
      ...bundleConfirmation('disable', bundle, bindings.length, t),
      confirmLabel: t.disable,
      success: t.disabledNotice.replace('{name}', bundle.name),
      run: async () => {
        await disableWorkloadTrustBundle(csrfToken, bundle.id)
        setBundle((previous) => ({ ...previous, status: 'disabled' }))
      },
    })
  }

  return (
    <AdminShell
      active="agents"
      actorUsername={actorUsername}
      title={bundle.name}
      description={t.pageDescription}
      actions={
        <>
          <Button
            variant="outline"
            nativeButton={false}
            render={<a href={workloadIdentityListURL()} />}
          >
            <IconArrowLeft size={16} aria-hidden="true" />
            {t.backToList}
          </Button>
          <Button variant="outline" nativeButton={false} render={<a href={editURL(bundle.id)} />}>
            {t.edit}
          </Button>
          <Button variant="outline" disabled={busy} onClick={() => void handleRefreshJwks()}>
            <IconRefresh size={16} aria-hidden="true" />
            {t.refreshJwks}
          </Button>
          {bundle.status === 'enabled' ? (
            <Button
              variant="outline"
              aria-label={t.disableBundleTitle}
              disabled={busy}
              onClick={askDisableBundle}
            >
              {t.disable}
            </Button>
          ) : (
            <Button
              variant="outline"
              aria-label={t.enableBundleAriaLabel}
              disabled={busy}
              onClick={() =>
                run(
                  async () => {
                    await enableWorkloadTrustBundle(csrfToken, bundle.id)
                    setBundle((previous) => ({ ...previous, status: 'enabled' }))
                  },
                  t.enabledNotice.replace('{name}', bundle.name),
                )
              }
            >
              {t.enable}
            </Button>
          )}
          <Button
            variant="destructive"
            aria-label={t.deleteBundleTitle}
            disabled={busy}
            onClick={askDeleteBundle}
          >
            {t.delete}
          </Button>
        </>
      }
    >
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <Toast message={notice} onDismiss={() => setNotice('')} />

      <Card className="p-4">
        <div className="flex items-center gap-2">
          <h2 className="text-sm font-semibold text-slate-900">{bundle.name}</h2>
          <EnabledStatusBadge status={bundle.status} t={t} />
        </div>
        <dl className="mt-4 grid grid-cols-[minmax(0,14rem)_minmax(0,1fr)] gap-y-2 text-sm">
          <dt className="text-slate-500">{t.profileDetailLabel}</dt>
          <dd className="text-slate-800">{profileLabel(bundle, t)}</dd>
          <dt className="text-slate-500">{t.trustDomainDetailLabel}</dt>
          <dd className="text-slate-800">{bundle.trust_domain}</dd>
          <dt className="text-slate-500">{t.issuerDetailLabel}</dt>
          <dd className="break-all font-mono text-xs text-slate-800">{issuerLabel(bundle, t)}</dd>
          <dt className="text-slate-500">{t.jwksSourceLabel}</dt>
          <dd className="break-all font-mono text-xs text-slate-800">{jwksSource(bundle, t)}</dd>
          <dt className="text-slate-500">{t.jwksCachedAtLabel}</dt>
          <dd className="text-slate-800">{formatDateTime(bundle.jwks_cached_at, locale)}</dd>
          <dt className="text-slate-500">{t.acceptedAudiencesDetailLabel}</dt>
          <dd className="text-slate-800">{bundle.accepted_audiences.join(', ')}</dd>
          <dt className="text-slate-500">{t.maxTtlDetailLabel}</dt>
          <dd className="text-slate-800">
            {bundle.max_subject_token_ttl_seconds} {t.seconds}
          </dd>
          <dt className="text-slate-500">{t.includeSubjectDetailLabel}</dt>
          <dd className="text-slate-800">
            {bundle.include_subject_in_tokens ? t.includeSubjectOn : t.includeSubjectOff}
          </dd>
          <dt className="text-slate-500">{t.createdAtLabel}</dt>
          <dd className="text-slate-800">{formatDateTime(bundle.created_at, locale)}</dd>
          <dt className="text-slate-500">{t.updatedAtLabel}</dt>
          <dd className="text-slate-800">{formatDateTime(bundle.updated_at, locale)}</dd>
        </dl>
      </Card>

      <Card className="mt-6 overflow-hidden">
        <div className="border-b border-slate-100 px-4 py-3">
          <h2 className="text-sm font-semibold text-slate-900">{t.bindingsTitle}</h2>
          <p className="mt-1 max-w-[80ch] text-xs leading-5 text-slate-500">
            {t.bindingsDescription}
          </p>
        </div>
        <table className="w-full text-sm">
          <thead className="bg-slate-50 text-left text-xs font-semibold uppercase tracking-wide text-slate-500">
            <tr>
              <th className="px-4 py-3">{t.tableHeaderSubjectPattern}</th>
              <th className="px-4 py-3">{t.tableHeaderAgent}</th>
              <th className="px-4 py-3">{t.tableHeaderStatus}</th>
            </tr>
          </thead>
          <tbody>
            {bindings.map((binding) => (
              <tr key={binding.id} className="border-t border-slate-100">
                <td className="break-all px-4 py-3 font-mono text-xs text-slate-800">
                  {binding.subject_pattern}
                </td>
                <td className="px-4 py-3 text-slate-800">
                  <a
                    className="text-indigo-700 hover:underline"
                    href={tenantURL(
                      `/admin/agents/${encodeURIComponent(binding.agent_id)}/credentials#workload-bindings`,
                    )}
                  >
                    {displayNameForID(binding.agent_id, agents)}
                  </a>
                  {/* 交換は資格情報バインディングの最初の 1 つを採る。規則は決めないが、
                      どれが使われるか定まらない状態そのものは見えるようにする。 */}
                  {multipleCredentialBindings(binding.agent_id, agents) ? (
                    <span className="mt-0.5 block text-xs text-amber-700">
                      {t.multipleCredentialsWarning}
                    </span>
                  ) : null}
                </td>
                <td className="px-4 py-3">
                  <EnabledStatusBadge status={binding.status} t={t} />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {bindings.length === 0 ? (
          <p className="px-4 py-6 text-center text-sm text-slate-500">{t.bindingsEmptyNotice}</p>
        ) : null}
      </Card>

      <AttestationRejectionsCard
        rejections={rejections}
        unavailable={rejectionsUnavailable}
        truncated={rejectionsTruncated}
        t={t}
      />

      {pending ? (
        <ConfirmDialog
          title={pending.title}
          message={pending.message}
          confirmLabel={pending.confirmLabel}
          cancelLabel={t.cancel}
          onCancel={() => setPending(null)}
          onConfirm={() => void confirmPending()}
          busy={busy}
        />
      ) : null}
    </AdminShell>
  )
}
