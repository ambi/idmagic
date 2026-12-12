import { afterEach, expect, it, jest, spyOn } from 'bun:test'
import type { AccessReviewPlan } from '../api/accessReviews'
import { accessReviewNames } from './-access-reviews'

afterEach(() => jest.restoreAllMocks())

const plan: AccessReviewPlan = {
  id: 'plan',
  revision: 1,
  name: '四半期の見直し',
  target_kind: 'group_membership',
  resource_ids: ['team', 'gone'],
  reviewer_id: 'reviewer',
  fallback_reviewer_id: 'fallback',
  default_decision: 'retain',
  starts_at: '2099-11-22T00:00:00Z',
  duration_days: 14,
  recurrence_days: 0,
  enabled: true,
  last_error: '',
}

//spec:covers REQ-IDGOVERNANCE-026: 計画が ID で持つグループと担当者の表示名を、全件を読まずに引く。
it('計画のグループと担当者の名前を ID ごとに引き、引けない対象は ID のまま残す', async () => {
  const request = spyOn(globalThis, 'fetch').mockImplementation(
    Object.assign(
      async (path: RequestInfo | URL) => {
        const url = new URL(String(path), 'http://localhost')
        if (url.pathname === '/api/admin/v1/groups') {
          // 検索語は id にも部分一致するので、id を含む別のグループも返る。
          return Response.json({
            groups: [
              { id: 'team-old', name: '旧営業チーム' },
              { id: 'team', name: '営業チーム' },
            ].filter((group) => group.id.includes(url.searchParams.get('query') ?? '')),
          })
        }
        if (url.pathname === '/api/admin/v1/users/reviewer') {
          return Response.json({ id: 'reviewer', preferred_username: '確認担当' })
        }
        return new Response(JSON.stringify({ type: 'urn:idmagic:error:not_found' }), {
          status: 404,
          headers: { 'Content-Type': 'application/problem+json' },
        })
      },
      { preconnect: fetch.preconnect },
    ),
  )

  expect(await accessReviewNames(plan)).toEqual({ team: '営業チーム', reviewer: '確認担当' })
  const groupSearches = request.mock.calls
    .map(([path]) => new URL(String(path), 'http://localhost'))
    .filter((url) => url.pathname === '/api/admin/v1/groups')
  expect(groupSearches.map((url) => url.searchParams.get('limit'))).toEqual(['20', '20'])
})
