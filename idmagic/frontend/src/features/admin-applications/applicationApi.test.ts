import { afterEach, describe, expect, it, mock } from 'bun:test'
import { AuthenticationAPIError, setBearerTokenProvider } from '../../api/core'
import { callOperation, callPagedOperation } from '../../api/operations'
import { commonDictionary } from '../../lib/i18n/common.i18n'
import { getCurrentLocale } from '../../lib/i18n/currentLocale'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import {
  getAdminApplication,
  listAdminApplications,
  listAdminApplicationsPage,
  updateAdminApplication,
} from './applicationApi'

const id = 'app/alpha beta'
const application = { id, name: 'Portal' }

function stubFetch(...responses: Response[]) {
  const fetcher = mock((_url: string, _init?: RequestInit) => Promise.resolve(responses.shift()!))
  stubGlobal('fetch', fetcher)
  return fetcher
}

function openTenant(pathname: string) {
  stubGlobal('location', { ...window.location, origin: 'https://idp.example', pathname })
}

afterEach(() => {
  setBearerTokenProvider(() => null)
  restoreGlobals()
})

describe('アプリケーションの管理 API', () => {
  it('テナントの経路とトークンを付け、ページのリンクと件数を返す', async () => {
    openTenant('/realms/acme/admin/applications')
    setBearerTokenProvider(() => 'access-token')
    const fetcher = stubFetch(
      Response.json(
        { applications: [application] },
        {
          headers: {
            Link: '</api/admin/v1/applications?cursor=before>; rel="prev", </api/admin/v1/applications?cursor=after>; rel="next"',
            'Pagination-Total-Items': '7',
            'Pagination-Total-Pages': '3',
            'Pagination-Current-Page': '2',
            'Pagination-Page-Size': '3',
          },
        },
      ),
    )
    const page = await listAdminApplicationsPage({ cursor: 'a b&c', limit: 3 })
    expect(page).toEqual({
      applications: [application],
      hasFirst: false,
      previousCursor: 'before',
      nextCursor: 'after',
      lastCursor: null,
      totalItems: 7,
      totalPages: 3,
      currentPage: 2,
      pageSize: 3,
    } as never)
    const [url, init] = fetcher.mock.calls[0]
    expect(url).toBe('/realms/acme/api/admin/v1/applications?cursor=a+b%26c&limit=3')
    expect(new Headers(init?.headers).get('Authorization')).toBe('Bearer access-token')
  })

  it('指定のない検索の値を URL に載せない', async () => {
    const fetcher = stubFetch(Response.json({ applications: [application] }))
    expect(await listAdminApplications()).toEqual([application] as never)
    expect(fetcher.mock.calls[0][0]).toEndWith('/api/admin/v1/applications?limit=200')
  })

  it('取得した詳細のタグと CSRF トークンを付けて、基本情報を更新する', async () => {
    const fetcher = stubFetch(
      Response.json({ application }, { headers: { ETag: '"v1"' } }),
      Response.json({ ...application, name: 'Renamed' }, { headers: { ETag: '"v2"' } }),
      Response.json({ ...application, name: 'Again' }),
    )
    const detail = await getAdminApplication(id)
    const saved = await updateAdminApplication('csrf', id, { name: 'Renamed' }, detail.application)
    await updateAdminApplication('csrf', id, { name: 'Again' }, saved)

    const [read, first, second] = fetcher.mock.calls
    expect(read[0]).toEndWith('/api/admin/v1/applications/app%2Falpha%20beta')
    expect(first[0]).toEndWith('/api/admin/v1/applications/app%2Falpha%20beta')
    expect(first[1]?.method).toBe('PATCH')
    expect(first[1]?.body).toBe('{"name":"Renamed"}')
    expect(new Headers(first[1]?.headers).get('X-CSRF-Token')).toBe('csrf')
    expect(new Headers(first[1]?.headers).get('If-Match')).toBe('"v1"')
    expect(new Headers(second[1]?.headers).get('If-Match')).toBe('"v2"')
  })

  it('失敗の応答を共通のエラーへ変換する', async () => {
    stubFetch(
      Response.json({ type: 'urn:idmagic:error:precondition_failed' }, { status: 412 }),
      Response.json({ type: 'urn:idmagic:error:application_not_found' }, { status: 404 }),
    )
    await expect(updateAdminApplication('csrf', id, { name: 'x' })).rejects.toMatchObject({
      status: 412,
      message: commonDictionary[getCurrentLocale()].editConflict,
    })
    const missing = await getAdminApplication(id).catch((cause: unknown) => cause)
    expect(missing).toBeInstanceOf(AuthenticationAPIError)
    expect(missing).toMatchObject({ code: 'application_not_found', status: 404 })
  })
})

// 呼ばずに型だけを検査する。契約に合わない呼び出しが通るようになると、型検査が
// 「使われていない @ts-expect-error」として失敗する。
export function refusedByTypeCheck() {
  const params = { id }
  const csrfToken = 'csrf'
  // @ts-expect-error 契約にない経路
  void callOperation('GET /api/admin/v1/application', {})
  // @ts-expect-error 契約にないメソッド
  void callOperation('PUT /api/admin/v1/applications/{id}', { params })
  // @ts-expect-error 経路の値がない
  void callOperation('GET /api/admin/v1/applications/{id}', {})
  // @ts-expect-error 経路の値の名前が違う
  void callOperation('GET /api/admin/v1/applications/{id}', { params: { application_id: id } })
  // @ts-expect-error 契約にない検索の値
  void callOperation('GET /api/admin/v1/applications', { query: { page: 2 } })
  // @ts-expect-error 検索の値の型が違う
  void callOperation('GET /api/admin/v1/applications', { query: { limit: '3' } })
  void callOperation('PATCH /api/admin/v1/applications/{id}', {
    params,
    csrfToken,
    // @ts-expect-error 契約にない項目
    body: { title: 'x' },
  })
  void callOperation('PATCH /api/admin/v1/applications/{id}', {
    params,
    csrfToken,
    // @ts-expect-error 項目の型が違う
    body: { name: 1 },
  })
  // @ts-expect-error 更新に CSRF トークンがない
  void callOperation('PATCH /api/admin/v1/applications/{id}', { params, body: { name: 'x' } })
  // @ts-expect-error If-Match を受けない操作に編集の基準を渡す
  void callOperation('GET /api/admin/v1/applications/{id}', { params, snapshot: {} })
  // @ts-expect-error ページ分割のない操作
  void callPagedOperation('GET /api/admin/v1/applications/{id}', { params })
  void callOperation('GET /api/admin/v1/applications/{id}', { params }).then((detail) => {
    // @ts-expect-error 応答にない項目
    return detail.title
  })
}
