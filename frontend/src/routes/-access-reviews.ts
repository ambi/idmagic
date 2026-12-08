import {
  listAdminUsers,
  listAdminGroups,
  listAdminAgents,
  listAdminApplications,
} from '../api/admin'
import { listAccessReviewPlans } from '../api/accessReviews'

// 見直しの画面は選択と名前の表示に全件を使うので、ユーザーとグループの全ページを読む。
// 検索による選択への置き換えは、画面の作り直し (wi-21521) で行う。
export async function accessReviewCatalogs() {
  const [users, groups, agents, applications] = await Promise.all([
    listAdminUsers({ all: true }),
    listAdminGroups({ all: true }),
    listAdminAgents(),
    listAdminApplications(),
  ])
  return { users, groups, agents, applications }
}
export async function accessReviewPlan(id: string) {
  const plan = (await listAccessReviewPlans()).find((item) => item.id === id)
  if (!plan) throw new Error('The review plan was not found.')
  return plan
}
