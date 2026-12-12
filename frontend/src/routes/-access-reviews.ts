import {
  getAdminUser,
  listAdminAgents,
  listAdminApplications,
  searchAdminGroupOptions,
} from '../api/admin'
import {
  listAccessReviewPlans,
  type AccessReview,
  type AccessReviewPlan,
} from '../api/accessReviews'
import { REMOTE_SEARCH_LIMIT } from '../components/ui/combobox'
import type { AccessReviewNames } from '../features/access-reviews/accessReviewShared'

// エージェントとアプリケーションは一覧 API の全件から選ぶ。ユーザーとグループは全件を
// 読まず、画面でサーバーに検索させる (REQ-FRONTEND-007)。
export async function accessReviewCatalogs() {
  const [agents, applications] = await Promise.all([listAdminAgents(), listAdminApplications()])
  return { agents, applications }
}

export async function accessReviewPlan(id: string) {
  const plan = (await listAccessReviewPlans()).find((item) => item.id === id)
  if (!plan) throw new Error('The review plan was not found.')
  return plan
}

// accessReviewNames は、計画と各回が ID で持つユーザーとグループの表示名を引く。
// 消えた対象や読めない対象は名前を持たず、画面は ID を表示する。
export async function accessReviewNames(
  plan: AccessReviewPlan,
  reviews: AccessReview[] = [],
): Promise<AccessReviewNames> {
  const users = new Set([plan.reviewer_id ?? '', plan.fallback_reviewer_id])
  for (const review of reviews) for (const item of review.items) users.add(item.reviewer_id)
  users.delete('')
  const groups = plan.target_kind === 'group_membership' ? plan.resource_ids : []
  const entries = await Promise.all(
    [
      ...[...users].map(async (id) => [id, (await getAdminUser(id)).preferred_username] as const),
      ...groups.map(async (id) => {
        // グループの検索語は id にも部分一致するので、一致した候補から同じ id を選ぶ。
        const options = await searchAdminGroupOptions(id, REMOTE_SEARCH_LIMIT)
        const found = options.find((option) => option.value === id)
        if (!found) throw new Error('The group was not found.')
        return [id, found.label] as const
      }),
    ].map((lookup) => lookup.catch(() => undefined)),
  )
  return Object.fromEntries(entries.filter((entry) => entry !== undefined))
}
