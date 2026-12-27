import type { AdminUserResponse, UserRisk } from '../../types'
import { IconAlertTriangle, IconClock } from '@tabler/icons-react'
import { useState } from 'react'
import { AuthenticationAPIError, clearUserRisk } from '../../api'
import { ConfirmActionDialog } from '../../components/ConfirmActionDialog'
import { StepUpCancelledError } from '../../components/StepUpDialog'
import { Button } from '../../components/ui/button'
import { Toast } from '../../components/ui/toast'
import { useDictionary, useLocale } from '../../lib/i18n'
import { DetailRow, formatDateTime } from './AdminUsersPrimitives'
import { userRiskDictionary } from './UserRiskSection.i18n'

// UserRiskSection は解消していない利用者のリスクを示し、管理者に解除させる (REQ-AUTHENTICATION-054)。
export function UserRiskSection({
  user,
  csrfToken,
  initial,
}: {
  user: AdminUserResponse
  csrfToken: string
  initial: UserRisk
}) {
  const t = useDictionary(userRiskDictionary)
  const { locale } = useLocale()
  const [risk, setRisk] = useState(initial)
  const [confirming, setConfirming] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')

  async function clear() {
    setBusy(true)
    setError('')
    try {
      setRisk(await clearUserRisk(csrfToken, user.id))
      setConfirming(false)
      setNotice(t.cleared)
    } catch (cause) {
      if (!(cause instanceof StepUpCancelledError)) {
        setError(cause instanceof AuthenticationAPIError ? cause.message : t.clearFailed)
      }
    } finally {
      setBusy(false)
    }
  }

  const level = {
    none: t.levelNone,
    low: t.levelLow,
    medium: t.levelMedium,
    high: t.levelHigh,
  }[risk.level]
  return (
    <section aria-labelledby="user-risk-heading">
      <h3
        id="user-risk-heading"
        className="text-xs font-bold uppercase tracking-[0.1em] text-slate-400"
      >
        {t.heading}
      </h3>
      <p
        className={`mt-3 flex items-center gap-2 text-sm font-semibold ${risk.level === 'none' ? 'text-slate-700' : 'text-red-700'}`}
      >
        {risk.level === 'none' ? null : <IconAlertTriangle size={17} aria-hidden="true" />}
        {level}
      </p>
      {risk.level === 'none' ? null : (
        <>
          <ul className="mt-2 grid list-disc gap-1 pl-5 text-sm text-slate-700">
            {risk.reasons.map((reason) => (
              <li key={reason}>
                {
                  {
                    leaked_credentials: t.reasonLeakedCredentials,
                    admin_confirmed_compromised: t.reasonAdminConfirmedCompromised,
                  }[reason]
                }
              </li>
            ))}
          </ul>
          {risk.updated_at ? (
            <dl className="mt-3 text-sm">
              <DetailRow
                icon={IconClock}
                label={t.updatedAt}
                value={formatDateTime(risk.updated_at, locale)}
              />
            </dl>
          ) : null}
          <p className="mt-3 text-xs text-slate-500">{t.remediationHelp}</p>
          <Button
            type="button"
            variant="outline"
            className="mt-3"
            onClick={() => {
              setError('')
              setConfirming(true)
            }}
          >
            {t.clear}
          </Button>
        </>
      )}
      {confirming ? (
        <ConfirmActionDialog
          title={t.clear}
          target={user.preferred_username}
          description={t.clearDescription}
          confirmLabel={t.clear}
          busy={busy}
          error={error}
          onClose={() => setConfirming(false)}
          onConfirm={() => void clear()}
        />
      ) : null}
      <Toast message={notice} onDismiss={() => setNotice('')} />
    </section>
  )
}
