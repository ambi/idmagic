import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { afterEach, expect, it, jest, spyOn } from 'bun:test'
import { renderWithRouter } from '../../test/renderWithRouter'
import { accessReviewsDictionary } from './accessReviews.i18n'
import type { AccessReview, AccessReviewItem, AccessReviewPlan } from '../../api/accessReviews'
import type { AdminGroup } from '../../types'
import { AccessReviewPlanEditor } from './AccessReviewPlanEditor'
import { AccessReviewPlanPage } from './AccessReviewPlanPage'
import { AccessReviewPlansPage } from './AccessReviewPlansPage'
import { MyAccessReviewsPage } from './MyAccessReviewsPage'

const t = accessReviewsDictionary.ja

afterEach(() => jest.restoreAllMocks())

const group = (id: string, name: string, extra: Partial<AdminGroup> = {}): AdminGroup => ({
  id,
  tenant_id: 'tenant',
  name,
  roles: [],
  member_count: 1,
  membership_type: 'manual',
  created_at: '2026-11-22T00:00:00Z',
  ...extra,
})
const plan: AccessReviewPlan = {
  id: 'plan',
  revision: 1,
  name: '四半期の見直し',
  target_kind: 'group_membership',
  resource_ids: ['team'],
  reviewer_id: 'reviewer',
  fallback_reviewer_id: 'reviewer',
  default_decision: 'revoke',
  starts_at: '2099-11-22T00:00:12.345678Z',
  duration_days: 14,
  recurrence_days: 30,
  enabled: true,
  last_error: '',
}
const item = (id: string, extra: Partial<AccessReviewItem> = {}): AccessReviewItem => ({
  id,
  resource_id: 'team',
  resource_name: '営業チーム',
  subject_type: 'user',
  subject_id: id,
  subject_name: `利用者 ${id}`,
  reviewer_id: 'reviewer',
  decision: '',
  decided_by: '',
  defaulted: false,
  outcome: '',
  error_code: '',
  ...extra,
})
const review: AccessReview = {
  id: 'review',
  plan_id: 'plan',
  name: plan.name,
  target_kind: 'group_membership',
  default_decision: 'revoke',
  status: 'open',
  started_at: '2026-11-22T00:00:00Z',
  due_at: '2099-12-01T00:00:00Z',
  notification_failed: false,
  items: [item('item')],
}

type Route = (path: string, init?: RequestInit) => Response | undefined

// serve は、画面が呼ぶ API を経路ごとに答える。答えのない経路は空の JSON を返す。
function serve(route: Route) {
  return spyOn(globalThis, 'fetch').mockImplementation(
    Object.assign(
      async (path: RequestInfo | URL, init?: RequestInit) =>
        route(String(path), init) ?? Response.json({}),
      { preconnect: fetch.preconnect },
    ),
  )
}

function planRequests(request: ReturnType<typeof serve>) {
  return request.mock.calls.filter(([path]) => String(path).includes('/access-review-plans'))
}

async function pick(label: string, text: string, option: string) {
  const input = screen.getByRole('combobox', { name: label })
  fireEvent.mouseDown(input)
  fireEvent.change(input, { target: { value: text } })
  fireEvent.click(await screen.findByRole('option', { name: option }))
}

//spec:covers REQ-IDGOVERNANCE-026: 一覧の冒頭に見直しの目的と計画の作成の操作を示す。
it('一覧は冒頭で見直しの目的と次の操作を示す', async () => {
  await renderWithRouter(<AccessReviewPlansPage csrfToken="csrf" plans={[]} />, { locale: 'ja' })

  expect(screen.getByText(t.listIntro)).toBeInTheDocument()
  expect(screen.getByRole('button', { name: t.create })).toHaveAttribute(
    'href',
    '/admin/access-reviews/new',
  )
  expect(screen.getByText(t.emptyPlans)).toBeInTheDocument()
})

//spec:covers REQ-IDGOVERNANCE-027: 確認後に削除を要求し、実行開始と競合した場合は今後の予定を停止できると案内する。
it('削除の確認中に見直しが始まった場合は、次回以降の停止を案内する', async () => {
  const request = spyOn(globalThis, 'fetch').mockResolvedValue(
    new Response(JSON.stringify({ type: 'urn:idmagic:error:access_review_plan_started' }), {
      status: 409,
      headers: { 'Content-Type': 'application/problem+json' },
    }),
  )
  await renderWithRouter(<AccessReviewPlanPage csrfToken="csrf" plan={plan} reviews={[]} />, {
    locale: 'ja',
  })

  fireEvent.click(screen.getByRole('button', { name: '計画を削除' }))
  expect(request).not.toHaveBeenCalled()
  const dialog = screen.getByRole('dialog')
  expect(dialog).toHaveTextContent(plan.name)
  fireEvent.click(within(dialog).getByRole('button', { name: '計画を削除' }))

  expect(await screen.findByRole('alert')).toHaveTextContent(
    'すでに開始した回があります。次回以降の実施は停止できます。',
  )
  expect(screen.getByRole('button', { name: '次回以降を停止' })).toBeEnabled()
})

//spec:covers REQ-IDGOVERNANCE-026: 対象、確認担当者、時期、期限後の処置の順に番号を付けた節で指定させる。
//spec:covers REQ-IDGOVERNANCE-026: 動的と上流管理のグループを検索の候補に出さず、未回答時の失効は要約を確認する前に送信しない。拒否しても入力を保つ。
it('計画の対象をサーバーで検索し、未回答時の失効は設定の要約を確認してから保存する', async () => {
  const request = serve((path, init) => {
    if (path.startsWith('/api/admin/v1/groups?')) {
      return Response.json({
        groups: [
          group('team', '営業チーム'),
          group('other', '開発チーム'),
          group('dynamic', '自動の所属', { membership_type: 'dynamic' }),
          group('upstream', '外部の所属', { upstream_managed: true }),
        ],
      })
    }
    if (path.includes('/access-review-plans') && init?.method === 'PUT') {
      return new Response(
        JSON.stringify({ detail: 'Access denied', type: 'urn:idmagic:error:access_denied' }),
        { status: 403, headers: { 'Content-Type': 'application/problem+json' } },
      )
    }
  })
  await renderWithRouter(
    <AccessReviewPlanEditor
      csrfToken="csrf"
      initial={plan}
      agents={[]}
      applications={[]}
      names={{ team: '営業チーム', reviewer: '確認担当' }}
    />,
    { locale: 'ja' },
  )
  const legends = [...document.querySelectorAll('form fieldset > legend')]
  expect(legends.map((legend) => legend.textContent)).toEqual([
    t.sectionTarget,
    t.sectionReviewers,
    t.sectionSchedule,
    t.sectionOutcome,
  ])

  const input = screen.getByRole('combobox', { name: t.resources })
  fireEvent.mouseDown(input)
  fireEvent.change(input, { target: { value: 'チーム' } })
  expect(await screen.findByRole('option', { name: '開発チーム' })).toBeInTheDocument()
  expect(screen.queryByRole('option', { name: '営業チーム' })).not.toBeInTheDocument()
  expect(screen.queryByRole('option', { name: '自動の所属' })).not.toBeInTheDocument()
  expect(screen.queryByRole('option', { name: '外部の所属' })).not.toBeInTheDocument()
  fireEvent.click(screen.getByRole('option', { name: '開発チーム' }))
  expect(screen.getByRole('button', { name: '開発チーム を外す' })).toBeInTheDocument()

  fireEvent.click(screen.getByRole('button', { name: t.save }))
  expect(planRequests(request)).toEqual([])
  const dialog = screen.getByRole('dialog')
  expect(dialog).toHaveTextContent('各回の開始後は処置を変更できません')
  expect(dialog).toHaveTextContent('営業チーム, 開発チーム')
  expect(dialog).toHaveTextContent('確認担当')
  fireEvent.click(within(dialog).getByRole('button', { name: t.confirmSaveButton }))
  await screen.findByRole('alert')
  expect(screen.getByLabelText('名前')).toHaveValue(plan.name)
  expect(planRequests(request)).toHaveLength(1)
  const body = JSON.parse(String(planRequests(request)[0]?.[1]?.body))
  expect(body).toMatchObject({
    resource_ids: ['team', 'other'],
    default_decision: 'revoke',
    expected_revision: 1,
    starts_at: plan.starts_at,
  })
  expect(body).not.toHaveProperty('last_error')
})

//spec:covers REQ-IDGOVERNANCE-026: 確認担当者と代替担当者を有効なユーザーのサーバー検索から選び、保存の前に設定の要約を確認させる。
it('新しい計画の担当者を検索で選び、維持の計画も要約を確認してから作成する', async () => {
  const request = serve((path) => {
    if (path.startsWith('/api/admin/v1/groups?')) {
      return Response.json({ groups: [group('team', '営業チーム')] })
    }
    if (path.startsWith('/api/admin/v1/users?')) {
      return Response.json({
        users: [{ id: 'reviewer', preferred_username: '確認担当', status: 'active' }],
      })
    }
  })
  await renderWithRouter(
    <AccessReviewPlanEditor csrfToken="csrf" agents={[]} applications={[]} />,
    { locale: 'ja' },
  )
  fireEvent.change(screen.getByLabelText('名前'), { target: { value: '月次の見直し' } })
  await pick(t.resources, '営業', '営業チーム')
  await pick(t.reviewer, '確認', '確認担当')
  await pick(t.fallback, '確認', '確認担当')
  const users = request.mock.calls
    .map(([path]) => String(path))
    .filter((path) => path.startsWith('/api/admin/v1/users?'))
  expect(users.length).toBeGreaterThan(0)
  expect(users.every((path) => path.includes('status=active'))).toBe(true)

  fireEvent.click(screen.getByRole('button', { name: t.save }))
  const dialog = screen.getByRole('dialog')
  expect(dialog).toHaveTextContent(t.confirmSaveTitle)
  expect(dialog).toHaveTextContent('営業チーム')
  expect(planRequests(request)).toEqual([])
  fireEvent.click(within(dialog).getByRole('button', { name: t.confirmSaveButton }))
  await waitFor(() => expect(planRequests(request)).toHaveLength(1))
  expect(JSON.parse(String(planRequests(request)[0]?.[1]?.body))).toMatchObject({
    name: '月次の見直し',
    resource_ids: ['team'],
    reviewer_id: 'reviewer',
    fallback_reviewer_id: 'reviewer',
    default_decision: 'retain',
  })
})

//spec:covers REQ-IDGOVERNANCE-026: 失効は対象を確認して送信し、失敗時に未回答を保ち、成功時だけ判断と成功通知を更新する。
it('本人の回答は失敗を成功に見せず、確認後に失効を確定する', async () => {
  let fail = true
  const request = serve((path) => {
    if (path === '/api/branding') return Response.json({})
    return fail
      ? new Response(
          JSON.stringify({
            type: 'urn:idmagic:error:access_review_conflict',
            detail: 'Review expired',
          }),
          { status: 409, headers: { 'Content-Type': 'application/problem+json' } },
        )
      : Response.json({
          ...review,
          items: [{ ...review.items[0]!, decision: 'revoke', decided_by: 'reviewer' }],
        })
  })
  await renderWithRouter(
    <MyAccessReviewsPage csrfToken="csrf" username="確認担当" isAdmin={false} reviews={[review]} />,
    { locale: 'ja' },
  )
  fireEvent.click(screen.getByRole('button', { name: '失効と回答' }))
  expect(screen.getByRole('dialog')).toHaveTextContent('営業チーム / 利用者 item')
  expect(request.mock.calls.filter(([path]) => String(path).includes('/items/'))).toEqual([])
  fireEvent.click(screen.getByRole('button', { name: t.confirmRevokeButton }))
  await waitFor(() => expect(screen.getAllByRole('alert').length).toBeGreaterThan(0))
  expect(screen.queryByRole('status')).not.toBeInTheDocument()
  fail = false
  fireEvent.click(screen.getByRole('button', { name: t.confirmRevokeButton }))
  await screen.findByRole('status')
  expect(screen.queryByRole('button', { name: '失効と回答' })).not.toBeInTheDocument()
  expect(screen.getByText('判断: 失効')).toBeInTheDocument()
})

//spec:covers REQ-IDGOVERNANCE-026: 確認担当者の画面は期限後に適用されることを説明し、判断済みの件数を示して未回答の項目を先に並べる。
it('本人の画面は判断済みの件数を示し、未回答の項目を先に並べる', async () => {
  await renderWithRouter(
    <MyAccessReviewsPage
      csrfToken="csrf"
      username="確認担当"
      isAdmin={false}
      reviews={[
        {
          ...review,
          items: [item('decided', { decision: 'retain', decided_by: 'reviewer' }), item('waiting')],
        },
      ]}
    />,
    { locale: 'ja' },
  )

  expect(screen.getByText(t.reviewerIntro)).toBeInTheDocument()
  expect(screen.getByText('1 / 2 件を判断済み')).toBeInTheDocument()
  const subjects = screen.getAllByText(/^営業チーム \/ 利用者/).map((node) => node.textContent)
  expect(subjects).toEqual(['営業チーム / 利用者 waiting', '営業チーム / 利用者 decided'])
})

//spec:covers REQ-IDGOVERNANCE-026: 計画の詳細を読み取り専用にし、回ごとに状態、期限と件数を示し、判断と適用を別に表示する。
it('詳細は回ごとの件数を数え、未回答時の判断と適用結果を区別する', async () => {
  await renderWithRouter(
    <AccessReviewPlanPage
      csrfToken="csrf"
      plan={plan}
      names={{ team: '営業チーム', reviewer: '確認担当' }}
      reviews={[
        {
          ...review,
          status: 'completed',
          items: [
            item('kept', { decision: 'retain', outcome: 'retained' }),
            item('lapsed', { decision: 'revoke', defaulted: true, outcome: 'revoked' }),
            item('stuck', { decision: 'revoke', error_code: 'apply_failed' }),
          ],
        },
      ]}
    />,
    { locale: 'ja' },
  )
  expect(screen.queryByLabelText('名前')).not.toBeInTheDocument()
  expect(screen.getByRole('button', { name: t.edit })).toHaveAttribute(
    'href',
    '/admin/access-reviews/plan/edit',
  )
  const count = (label: string) =>
    screen.getByText(label, { selector: 'dt' }).nextSibling?.textContent
  expect(count(t.total)).toBe('3')
  expect(count(t.unanswered)).toBe('0')
  expect(count(t.retain)).toBe('1')
  expect(count(t.revoke)).toBe('2')
  expect(count(t.applyFailedCount)).toBe('1')
  expect(screen.getByText(`${t.status}: ${t.completed}`, { exact: false })).toBeInTheDocument()
  expect(screen.getByText('失効済み')).toBeInTheDocument()
  expect(screen.getByText(`失効 (${t.defaulted})`)).toBeInTheDocument()
  expect(screen.getAllByText('確認担当').length).toBeGreaterThan(0)
  expect(screen.getByRole('columnheader', { name: '判断' })).toBeInTheDocument()
  expect(screen.getByRole('columnheader', { name: '適用結果' })).toBeInTheDocument()
})
