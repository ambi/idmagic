import { useState } from 'react'
import {
  decideAccessReview,
  listMyAccessReviews,
  type AccessReview,
  type ReviewDecision,
} from '../../api/accessReviews'
import { AuthenticationAPIError } from '../../api/core'
import { AccountShell } from '../../components/AccountShell'
import { ConfirmActionDialog } from '../../components/ConfirmActionDialog'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Toast } from '../../components/ui/toast'
import { useDictionary, useFormatters } from '../../lib/i18n'
import { accessReviewsDictionary } from './accessReviews.i18n'
import { outcomeLabel } from './accessReviewShared'
import { reviewProgress, unansweredFirst } from './reviewProgress'

export function MyAccessReviewsPage({
  csrfToken,
  username,
  isAdmin,
  reviews: initial,
}: {
  csrfToken: string
  username: string
  isAdmin: boolean
  reviews: AccessReview[]
}) {
  const t = useDictionary(accessReviewsDictionary)
  const { formatDateTime } = useFormatters()
  const [reviews, setReviews] = useState(initial)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [busy, setBusy] = useState(false)
  const [confirming, setConfirming] = useState<{
    review: AccessReview
    itemID: string
    name: string
  } | null>(null)
  async function answer(review: AccessReview, itemID: string, decision: ReviewDecision) {
    setBusy(true)
    try {
      const updated = await decideAccessReview(csrfToken, review.id, itemID, decision)
      setReviews((current) => current.map((item) => (item.id === updated.id ? updated : item)))
      setError('')
      setNotice(t.answered)
      setConfirming(null)
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.failed)
    } finally {
      setBusy(false)
    }
  }
  async function refresh() {
    setBusy(true)
    try {
      setReviews(await listMyAccessReviews())
      setError('')
    } catch {
      setError(t.failed)
    } finally {
      setBusy(false)
    }
  }
  return (
    <AccountShell
      active="access-reviews"
      username={username}
      isAdmin={isAdmin}
      title={t.title}
      description={t.reviewerIntro}
    >
      <Toast message={notice} onDismiss={() => setNotice('')} />
      {error && <Alert variant="destructive">{error}</Alert>}
      <Button variant="outline" disabled={busy} onClick={refresh}>
        {busy ? t.working : t.refresh}
      </Button>
      {reviews.length === 0 && <p className="mt-5">{t.emptyTasks}</p>}
      <div className="mt-5 space-y-4">
        {reviews.map((review) => {
          const progress = reviewProgress(review)
          const open = review.status === 'open' && Date.now() < Date.parse(review.due_at)
          return (
            <Card className="space-y-3 p-5" key={review.id}>
              <h2 className="font-semibold">{review.name}</h2>
              <p>
                {t.due}: {formatDateTime(review.due_at)}
              </p>
              <p>
                {t.defaultDecision}: {t[review.default_decision]}
              </p>
              <p>
                {t.progressAnswered
                  .replace('{answered}', String(progress.total - progress.unanswered))
                  .replace('{total}', String(progress.total))}
              </p>
              {review.target_kind === 'application_assignment' && (
                <p className="text-sm">{t.appHelp}</p>
              )}
              {unansweredFirst(review.items).map((item) => (
                <div
                  key={item.id}
                  className="flex flex-wrap items-center justify-between gap-3 border-t py-3"
                >
                  <div>
                    <p>
                      {item.resource_name} / {item.subject_name}
                    </p>
                    <p>
                      {t.decision}: {item.decision ? t[item.decision] : t.unanswered}
                    </p>
                    <p>
                      {t.outcome}: {outcomeLabel(t, item)}
                    </p>
                  </div>
                  {open && !item.decision && (
                    <div className="flex gap-2">
                      <Button
                        variant="outline"
                        disabled={busy}
                        onClick={() => void answer(review, item.id, 'retain')}
                      >
                        {t.chooseRetain}
                      </Button>
                      <Button
                        variant="destructive"
                        disabled={busy}
                        onClick={() => {
                          setError('')
                          setConfirming({
                            review,
                            itemID: item.id,
                            name: `${item.resource_name} / ${item.subject_name}`,
                          })
                        }}
                      >
                        {t.chooseRevoke}
                      </Button>
                    </div>
                  )}
                </div>
              ))}
            </Card>
          )
        })}
      </div>
      {confirming && (
        <ConfirmActionDialog
          title={t.confirmTitle}
          target={confirming.name}
          description={t.confirmRevoke}
          confirmLabel={t.confirmRevokeButton}
          busy={busy}
          error={error}
          onClose={() => setConfirming(null)}
          onConfirm={() => void answer(confirming.review, confirming.itemID, 'revoke')}
        />
      )}
    </AccountShell>
  )
}
