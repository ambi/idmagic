import { useState } from 'react'
import {
  deleteAccessReviewPlan,
  listAccessReviewPlans,
  listAccessReviews,
  updateAccessReviewPlan,
  type AccessReview,
  type AccessReviewPlan,
} from '../../api/accessReviews'
import { AuthenticationAPIError, tenantURL } from '../../api/core'
import { AdminShell } from '../../components/AdminShell'
import { ConfirmActionDialog } from '../../components/ConfirmActionDialog'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Toast } from '../../components/ui/toast'
import { useDictionary, useFormatters } from '../../lib/i18n'
import type { AdminAgent, AdminApplication } from '../../types'
import { accessReviewsDictionary } from './accessReviews.i18n'
import {
  decisionLabel,
  outcomeLabel,
  planURL,
  type AccessReviewNames,
  type IdentityProps,
} from './accessReviewShared'
import { reviewProgress } from './reviewProgress'

export function AccessReviewPlanPage({
  csrfToken,
  actorUsername,
  plan: initial,
  reviews: initialReviews,
  saved = false,
  names = {},
  agents = [],
  applications = [],
}: IdentityProps & {
  plan: AccessReviewPlan
  reviews: AccessReview[]
  saved?: boolean
  names?: AccessReviewNames
  agents?: AdminAgent[]
  applications?: AdminApplication[]
}) {
  const t = useDictionary(accessReviewsDictionary)
  const { formatDateTime } = useFormatters()
  const [plan, setPlan] = useState(initial)
  const [reviews, setReviews] = useState(initialReviews)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState(saved ? t.saved : '')
  const [busy, setBusy] = useState(false)
  const [confirmation, setConfirmation] = useState<'disable' | 'delete' | null>(null)
  const [started, setStarted] = useState(initialReviews.length > 0)
  const catalog =
    plan.target_kind === 'agent'
      ? agents
      : plan.target_kind === 'application_assignment'
        ? applications
        : []
  const nameOf = (id: string) =>
    names[id] ?? catalog.find((resource) => resource.id === id)?.name ?? id
  async function toggle() {
    setBusy(true)
    try {
      setPlan(await updateAccessReviewPlan(csrfToken, plan, { ...plan, enabled: !plan.enabled }))
      setError('')
      setNotice(t.saved)
      setConfirmation(null)
    } catch {
      setError(t.failed)
    } finally {
      setBusy(false)
    }
  }
  async function refresh() {
    setBusy(true)
    try {
      const [plans, results] = await Promise.all([
        listAccessReviewPlans(),
        listAccessReviews(plan.id),
      ])
      const next = plans.find((item) => item.id === plan.id)
      if (next) setPlan(next)
      setReviews(results)
      setStarted(results.length > 0)
      setError('')
    } catch {
      setError(t.failed)
    } finally {
      setBusy(false)
    }
  }
  async function remove() {
    setError('')
    setBusy(true)
    try {
      await deleteAccessReviewPlan(csrfToken, plan)
      window.location.assign(tenantURL('/admin/access-reviews?deleted=1'))
    } catch (cause) {
      if (cause instanceof AuthenticationAPIError && cause.code === 'access_review_plan_started') {
        setStarted(true)
        setConfirmation(null)
        setError(t.startedPlanDeleteError)
      } else {
        setError(t.failed)
      }
      setBusy(false)
    }
  }
  const settings: [string, string][] = [
    [t.kind, t[plan.target_kind]],
    [t.resources, plan.resource_ids.map(nameOf).join(', ')],
    [t.reviewer, plan.target_kind === 'agent' ? t.ownerHelp : nameOf(plan.reviewer_id ?? '')],
    [t.fallback, nameOf(plan.fallback_reviewer_id)],
    [t.starts, formatDateTime(plan.starts_at)],
    [t.duration, String(plan.duration_days)],
    [t.recurrence, String(plan.recurrence_days)],
    [t.defaultDecision, t[plan.default_decision]],
    [t.enabled, plan.enabled ? t.enabledYes : t.enabledNo],
    [
      t.nextStart,
      plan.enabled && plan.next_start_at ? formatDateTime(plan.next_start_at) : t.noNext,
    ],
  ]
  return (
    <AdminShell
      active="access-reviews"
      actorUsername={actorUsername}
      title={plan.name}
      description={t.listIntro}
    >
      <Toast message={notice} onDismiss={() => setNotice('')} />
      {error && <Alert variant="destructive">{error}</Alert>}
      {plan.last_error && <Alert variant="destructive">{t.startFailed}</Alert>}
      <div className="mb-5 flex flex-wrap gap-3">
        <Button
          variant="outline"
          nativeButton={false}
          render={<a href={tenantURL('/admin/access-reviews')} />}
        >
          {t.back}
        </Button>
        <Button
          variant="outline"
          nativeButton={false}
          render={<a href={`${planURL(plan.id)}/edit`} />}
        >
          {t.edit}
        </Button>
        <Button
          variant={plan.enabled ? 'destructive' : 'outline'}
          disabled={busy}
          onClick={() => (plan.enabled ? setConfirmation('disable') : void toggle())}
        >
          {plan.enabled ? t.disable : t.enable}
        </Button>
        {!started && (
          <Button variant="destructive" disabled={busy} onClick={() => setConfirmation('delete')}>
            {t.deletePlan}
          </Button>
        )}
        <Button variant="outline" disabled={busy} onClick={refresh}>
          {busy ? t.working : t.refresh}
        </Button>
      </div>
      <Card className="mb-6 p-5">
        <dl className="grid gap-x-4 gap-y-2 sm:grid-cols-[auto_1fr]">
          {settings.map(([label, value]) => (
            <div className="contents" key={label}>
              <dt className="text-slate-600">{label}</dt>
              <dd className="break-all">{value}</dd>
            </div>
          ))}
        </dl>
      </Card>
      <h2 className="mb-3 text-lg font-semibold">{t.results}</h2>
      {reviews.length === 0 && <p>{t.emptyReviews}</p>}
      <div className="space-y-4">
        {reviews.map((review) => (
          <ReviewResult key={review.id} review={review} reviewerName={nameOf} />
        ))}
      </div>
      {confirmation && (
        <ConfirmActionDialog
          title={confirmation === 'delete' ? t.deletePlan : t.disable}
          target={plan.name}
          description={confirmation === 'delete' ? t.confirmDelete : t.confirmDisable}
          confirmLabel={confirmation === 'delete' ? t.deletePlan : t.confirmStopButton}
          busy={busy}
          error={error}
          onClose={() => setConfirmation(null)}
          onConfirm={() => void (confirmation === 'delete' ? remove() : toggle())}
        />
      )}
    </AdminShell>
  )
}

function ReviewResult({
  review,
  reviewerName,
}: {
  review: AccessReview
  reviewerName: (id: string) => string
}) {
  const t = useDictionary(accessReviewsDictionary)
  const { formatDateTime } = useFormatters()
  const progress = reviewProgress(review)
  const counts: [string, number][] = [
    [t.total, progress.total],
    [t.unanswered, progress.unanswered],
    [t.retain, progress.retained],
    [t.revoke, progress.revoked],
    [t.applyFailedCount, progress.applyFailed],
  ]
  return (
    <Card className="space-y-3 p-5">
      <h3 className="font-semibold">{formatDateTime(review.started_at)}</h3>
      <p>
        {t.status}: {t[review.status]} · {t.due}: {formatDateTime(review.due_at)}
      </p>
      {review.notification_failed && <Alert variant="destructive">{t.notifyFailed}</Alert>}
      <dl className="flex flex-wrap gap-x-6 gap-y-2">
        {counts.map(([label, count]) => (
          <div key={label}>
            <dt className="text-sm text-slate-600">{label}</dt>
            <dd className="text-lg font-semibold">{count}</dd>
          </div>
        ))}
      </dl>
      {review.items.length === 0 ? (
        <p>{t.emptyItems}</p>
      ) : (
        <details>
          <summary className="cursor-pointer">{t.showItems}</summary>
          <div className="overflow-x-auto">
            <table className="mt-3 w-full text-left text-sm">
              <thead>
                <tr>
                  <th>{t.resources}</th>
                  <th>{t.subject}</th>
                  <th>{t.reviewer}</th>
                  <th>{t.decision}</th>
                  <th>{t.outcome}</th>
                </tr>
              </thead>
              <tbody>
                {review.items.map((item) => (
                  <tr key={item.id} className="border-t">
                    <td className="p-2">{item.resource_name}</td>
                    <td>{item.subject_name}</td>
                    <td>{reviewerName(item.reviewer_id)}</td>
                    <td>{decisionLabel(t, item)}</td>
                    <td>{outcomeLabel(t, item)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </details>
      )}
    </Card>
  )
}
