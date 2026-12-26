import type { AccessReviewItem } from '../../api/accessReviews'
import { tenantURL } from '../../api/core'
import type { AccessReviewsDictionary } from './accessReviews.i18n'

export type IdentityProps = { csrfToken: string; actorUsername?: string }

// AccessReviewNames は、ユーザーとグループの ID から表示名を引く表である。
export type AccessReviewNames = Record<string, string>

export function planURL(id: string) {
  return tenantURL(`/admin/access-reviews/${encodeURIComponent(id)}`)
}

// outcomeLabel は項目の適用結果を、判断と区別した語で示す。
export function outcomeLabel(t: AccessReviewsDictionary, item: AccessReviewItem) {
  if (item.error_code) return t.applyFailed
  if (item.outcome === 'revoked') return t.revoked
  if (item.outcome === 'retained') return t.retained
  return t.pending
}

export function decisionLabel(t: AccessReviewsDictionary, item: AccessReviewItem) {
  const decision = item.decision ? t[item.decision] : t.unanswered
  return item.defaulted ? `${decision} (${t.defaulted})` : decision
}
