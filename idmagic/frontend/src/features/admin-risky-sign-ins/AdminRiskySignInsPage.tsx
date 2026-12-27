import type { IPDataSource, RiskySignIn, RiskySignInState } from '../../types'
import { IconShieldCheck } from '@tabler/icons-react'
import { useEffect, useState } from 'react'
import {
  AuthenticationAPIError,
  confirmRiskySignIn,
  listRiskySignInsPage,
  type RiskySignInPage,
  tenantURL,
} from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { ConfirmActionDialog } from '../../components/ConfirmActionDialog'
import { IPDataAttribution } from '../../components/IPDataAttribution'
import { StepUpCancelledError } from '../../components/StepUpDialog'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Label } from '../../components/ui/label'
import { PageNavigation } from '../../components/ui/page-navigation'
import { Select } from '../../components/ui/select'
import { Toast } from '../../components/ui/toast'
import { shellDictionary } from '../../components/shell.i18n'
import { useDictionary, useFormatters } from '../../lib/i18n'
import { commonDictionary } from '../../lib/i18n/common.i18n'
import { adminRiskySignInsDictionary } from './AdminRiskySignInsPage.i18n'

type Text = (typeof adminRiskySignInsDictionary)['ja']
type Verdict = 'safe' | 'compromised'

const STATE_BADGE: Record<RiskySignInState, string> = {
  unreviewed: 'bg-amber-50 text-amber-700',
  confirmed_safe: 'bg-emerald-50 text-emerald-700',
  confirmed_compromised: 'bg-rose-50 text-rose-700',
}

function stateLabel(state: RiskySignInState, t: Text): string {
  return {
    unreviewed: t.stateUnreviewed,
    confirmed_safe: t.stateConfirmedSafe,
    confirmed_compromised: t.stateConfirmedCompromised,
  }[state]
}

function levelLabel(level: RiskySignIn['risk_level'], t: Text): string {
  return { none: '', low: t.levelLow, medium: t.levelMedium, high: t.levelHigh }[level]
}

function signalLabel(signal: RiskySignIn['risk_signals'][number], t: Text): string {
  return {
    unfamiliar_device: t.signalUnfamiliarDevice,
    unfamiliar_network: t.signalUnfamiliarNetwork,
    account_failure_burst: t.signalAccountFailureBurst,
    ip_failure_burst: t.signalIPFailureBurst,
    unfamiliar_country: t.signalUnfamiliarCountry,
    unfamiliar_asn: t.signalUnfamiliarASN,
    impossible_travel: t.signalImpossibleTravel,
    anonymous_ip: t.signalAnonymousIP,
  }[signal]
}

export function AdminRiskySignInsPage({
  csrfToken,
  actorUsername,
  initial,
  ipDataSources = [],
  state,
  cursor,
  cursorReset = false,
  onNavigate,
}: {
  csrfToken: string
  actorUsername?: string
  initial: RiskySignInPage
  ipDataSources?: IPDataSource[]
  state?: RiskySignInState
  cursor?: string
  cursorReset?: boolean
  onNavigate: (search: { state?: RiskySignInState; cursor?: string }) => void
}) {
  const t = useDictionary(adminRiskySignInsDictionary)
  const tShell = useDictionary(shellDictionary)
  const tCommon = useDictionary(commonDictionary)
  const { formatCountry, formatDateTime } = useFormatters()
  const [page, setPage] = useState(initial)
  const [target, setTarget] = useState<{ signIn: RiskySignIn; verdict: Verdict } | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  // 侵害の確認の後に必要なパスワードの変更へ案内する。読み終えるまで消えないよう Toast にしない。
  const [compromised, setCompromised] = useState<RiskySignIn | null>(null)

  useEffect(() => {
    if (cursorReset) setNotice(tCommon.cursorResetNotice)
  }, [cursorReset, tCommon.cursorResetNotice])

  function open(signIn: RiskySignIn, verdict: Verdict) {
    setError('')
    setTarget({ signIn, verdict })
  }

  async function confirm(signIn: RiskySignIn, verdict: Verdict) {
    setBusy(true)
    setError('')
    try {
      const reviewed = await confirmRiskySignIn(csrfToken, signIn.id, verdict)
      setPage((current) => ({
        ...current,
        signIns: current.signIns.map((row) => (row.id === reviewed.id ? reviewed : row)),
      }))
      setCompromised(verdict === 'compromised' ? reviewed : null)
      if (verdict === 'safe') setNotice(t.safeConfirmed)
      setTarget(null)
    } catch (cause) {
      if (cause instanceof StepUpCancelledError) return
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.confirmFailed)
    } finally {
      setBusy(false)
    }
  }

  const nameOf = (signIn: RiskySignIn) => signIn.preferred_username ?? t.deletedUser
  const userHref = (signIn: RiskySignIn) =>
    tenantURL(`/admin/users/${encodeURIComponent(signIn.user_id)}`)

  return (
    <AdminShell
      active="risky-sign-ins"
      actorUsername={actorUsername}
      title={tShell.riskySignIns}
      description={t.pageDescription}
      list={{
        total: page.totalItems,
        displayed: page.signIns.length,
        busy,
        onRefresh: async () => setPage(await listRiskySignInsPage({ state, cursor })),
      }}
    >
      <Toast message={notice} onDismiss={() => setNotice('')} />
      {compromised ? (
        <Alert variant="success">
          <p>{t.compromisedConfirmed}</p>
          <a className="mt-2 inline-block font-semibold underline" href={userHref(compromised)}>
            {t.openUser}
          </a>
        </Alert>
      ) : null}
      {target ? (
        <ConfirmActionDialog
          title={target.verdict === 'safe' ? t.confirmSafe : t.confirmCompromised}
          target={[
            nameOf(target.signIn),
            formatDateTime(target.signIn.detected_at),
            target.signIn.ip,
          ]
            .filter(Boolean)
            .join(' / ')}
          description={
            target.verdict === 'safe' ? t.confirmSafeDescription : t.confirmCompromisedDescription
          }
          confirmLabel={target.verdict === 'safe' ? t.confirmSafe : t.confirmCompromised}
          confirmVariant={target.verdict === 'safe' ? 'default' : 'destructive'}
          busy={busy}
          error={error}
          onClose={() => setTarget(null)}
          onConfirm={() => void confirm(target.signIn, target.verdict)}
        />
      ) : null}

      <Card className="p-5">
        <div className="max-w-xs space-y-1.5">
          <Label>{t.stateFilterLabel}</Label>
          <Select
            aria-label={t.stateFilterLabel}
            value={state ?? ''}
            onValueChange={(next) => onNavigate(next ? { state: next as RiskySignInState } : {})}
            options={[
              { value: '', label: t.anyState },
              ...(['unreviewed', 'confirmed_safe', 'confirmed_compromised'] as const).map(
                (value) => ({ value, label: stateLabel(value, t) }),
              ),
            ]}
          />
        </div>
      </Card>

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead className="bg-slate-50 text-left text-xs font-semibold uppercase tracking-wide text-slate-500">
              <tr>
                <th className="px-4 py-3">{t.headerUser}</th>
                <th className="px-4 py-3">{t.headerRisk}</th>
                <th className="px-4 py-3">{t.headerSource}</th>
                <th className="px-4 py-3">{t.headerDetectedAt}</th>
                <th className="px-4 py-3">{t.headerState}</th>
                <th className="px-4 py-3">{t.headerActions}</th>
              </tr>
            </thead>
            <tbody>
              {page.signIns.map((signIn) => (
                <tr key={signIn.id} className="border-t border-slate-100 align-top">
                  <td className="px-4 py-3 font-semibold">
                    {signIn.preferred_username ? (
                      <a className="underline" href={userHref(signIn)}>
                        {signIn.preferred_username}
                      </a>
                    ) : (
                      t.deletedUser
                    )}
                  </td>
                  <td className="px-4 py-3">
                    <div className="font-semibold">{levelLabel(signIn.risk_level, t)}</div>
                    <ul className="text-xs text-slate-600">
                      {signIn.risk_signals.map((signal) => (
                        <li key={signal}>{signalLabel(signal, t)}</li>
                      ))}
                    </ul>
                  </td>
                  <td className="max-w-xs px-4 py-3">
                    <div>{signIn.ip}</div>
                    {signIn.country_code ? <div>{formatCountry(signIn.country_code)}</div> : null}
                    <div className="break-words text-xs text-slate-500">{signIn.user_agent}</div>
                  </td>
                  <td className="whitespace-nowrap px-4 py-3">
                    {formatDateTime(signIn.detected_at)}
                  </td>
                  <td className="px-4 py-3">
                    <span
                      className={`whitespace-nowrap rounded px-2 py-0.5 text-xs font-semibold ${STATE_BADGE[signIn.state]}`}
                    >
                      {stateLabel(signIn.state, t)}
                    </span>
                    {signIn.reviewed_at ? (
                      <div className="mt-1 whitespace-nowrap text-xs text-slate-500">
                        {formatDateTime(signIn.reviewed_at)}
                      </div>
                    ) : null}
                  </td>
                  <td className="px-4 py-3">
                    <div className="flex flex-wrap gap-2">
                      {signIn.state !== 'confirmed_safe' ? (
                        <Button
                          variant="outline"
                          disabled={busy}
                          onClick={() => open(signIn, 'safe')}
                        >
                          {t.confirmSafe}
                        </Button>
                      ) : null}
                      {signIn.state !== 'confirmed_compromised' ? (
                        <Button
                          variant="destructive"
                          disabled={busy}
                          onClick={() => open(signIn, 'compromised')}
                        >
                          {t.confirmCompromised}
                        </Button>
                      ) : null}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {page.signIns.length === 0 ? (
          <div className="flex min-h-40 flex-col items-center justify-center px-6 text-center text-sm text-slate-500">
            <IconShieldCheck size={24} className="text-slate-400" aria-hidden="true" />
            <p className="mt-3">{t.empty}</p>
          </div>
        ) : null}
        <PageNavigation
          {...page}
          onNavigate={(next) =>
            onNavigate({ ...(state ? { state } : {}), ...(next ? { cursor: next } : {}) })
          }
        />
      </Card>
      <IPDataAttribution sources={ipDataSources} />
    </AdminShell>
  )
}
