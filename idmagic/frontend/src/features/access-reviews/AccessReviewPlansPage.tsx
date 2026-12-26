import { useState } from 'react'
import { listAccessReviewPlans, type AccessReviewPlan } from '../../api/accessReviews'
import { tenantURL } from '../../api/core'
import { AdminShell } from '../../components/AdminShell'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Toast } from '../../components/ui/toast'
import { useDictionary, useFormatters } from '../../lib/i18n'
import { accessReviewsDictionary } from './accessReviews.i18n'
import { planURL, type IdentityProps } from './accessReviewShared'

export function AccessReviewPlansPage({
  actorUsername,
  plans: initial,
  deleted = false,
}: IdentityProps & { plans: AccessReviewPlan[]; deleted?: boolean }) {
  const t = useDictionary(accessReviewsDictionary)
  const { formatDateTime } = useFormatters()
  const [plans, setPlans] = useState(initial)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState(deleted ? t.deleted : '')
  async function refresh() {
    setBusy(true)
    try {
      setPlans(await listAccessReviewPlans())
      setError('')
    } catch {
      setError(t.failed)
    } finally {
      setBusy(false)
    }
  }
  return (
    <AdminShell
      active="access-reviews"
      actorUsername={actorUsername}
      title={t.title}
      description={t.description}
    >
      <Toast message={notice} onDismiss={() => setNotice('')} />
      {error && <Alert variant="destructive">{error}</Alert>}
      <Card className="mb-5 space-y-3 p-5">
        <p>{t.listIntro}</p>
        <p className="text-sm text-slate-600">{t.listNextStep}</p>
        <div className="flex flex-wrap gap-3">
          <Button nativeButton={false} render={<a href={tenantURL('/admin/access-reviews/new')} />}>
            {t.create}
          </Button>
          <Button variant="outline" disabled={busy} onClick={refresh}>
            {busy ? t.working : t.refresh}
          </Button>
        </div>
      </Card>
      <h2 className="mb-3 text-lg font-semibold">{t.plans}</h2>
      {plans.length === 0 ? (
        <p>{t.emptyPlans}</p>
      ) : (
        <div className="space-y-3">
          {plans.map((plan) => (
            <Card className="flex flex-wrap items-center justify-between gap-3 p-5" key={plan.id}>
              <div className="space-y-1">
                <h3 className="font-semibold">{plan.name}</h3>
                <p>
                  {t.kind}: {t[plan.target_kind]}
                </p>
                <p>
                  {t.enabled}: {plan.enabled ? t.enabledYes : t.enabledNo}
                </p>
                <p>
                  {t.nextStart}:{' '}
                  {plan.enabled && plan.next_start_at
                    ? formatDateTime(plan.next_start_at)
                    : t.noNext}
                </p>
                {plan.last_error && <Alert variant="destructive">{t.startFailed}</Alert>}
              </div>
              <Button variant="outline" nativeButton={false} render={<a href={planURL(plan.id)} />}>
                {t.detail}
              </Button>
            </Card>
          ))}
        </div>
      )}
    </AdminShell>
  )
}
