import type { AccessReview, AccessReviewItem } from '../../api/accessReviews'

export type ReviewProgress = {
  total: number
  unanswered: number
  retained: number
  revoked: number
  applyFailed: number
}

// reviewProgress は一回の見直しの件数を数える。維持と失効は判断で数え、期限後に未回答時の
// 処置で確定した項目も含める。適用の失敗は判断と別に数える (REQ-IDGOVERNANCE-026)。
export function reviewProgress(review: AccessReview): ReviewProgress {
  const progress = { total: 0, unanswered: 0, retained: 0, revoked: 0, applyFailed: 0 }
  for (const item of review.items) {
    progress.total += 1
    if (item.decision === 'retain') progress.retained += 1
    else if (item.decision === 'revoke') progress.revoked += 1
    else progress.unanswered += 1
    if (item.error_code) progress.applyFailed += 1
  }
  return progress
}

// unansweredFirst は未回答の項目を先に並べ、同じ区分の中では元の順を保つ。
export function unansweredFirst(items: AccessReviewItem[]): AccessReviewItem[] {
  return [...items.filter((item) => !item.decision), ...items.filter((item) => item.decision)]
}
