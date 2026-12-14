import { commonDictionary } from '../lib/i18n/common.i18n'
import { getCurrentLocale } from '../lib/i18n/currentLocale'

export type APIError = {
  [extension: string]: unknown
  error?: string
  message?: string
  error_description?: string
  retry_after_seconds?: number
  type?: string
  title?: string
  status?: number
  detail?: string
  instance?: string
}

const PROBLEM_TYPE_PREFIX = 'urn:idmagic:error:'

export class AuthenticationAPIError extends Error {
  code?: string
  retryAfterSeconds?: number
  // status は失敗応答の HTTP の状態である。本文の status ではなく応答から入れる。本文を返さない
  // プロキシの 502 や 504 も区別するためである。応答のない失敗では未設定のままにする。
  status?: number

  constructor(
    message: string,
    code?: string,
    retryAfterSeconds?: number,
    readonly body?: APIError,
  ) {
    super(message)
    this.name = 'AuthenticationAPIError'
    this.code = code
    this.retryAfterSeconds = retryAfterSeconds
  }
}

export class UnauthenticatedError extends AuthenticationAPIError {
  constructor(message: string, code?: string) {
    super(message, code)
    this.name = 'UnauthenticatedError'
    this.status = 401
  }
}

// NetworkError は、API から応答を得られなかったことを表す。AuthenticationAPIError の子にしない。
// 画面の catch はその型を API が返した失敗として文言を選ぶので、応答のない失敗を混ぜないためである。
export class NetworkError extends Error {
  constructor(options?: { cause?: unknown }) {
    super(commonDictionary[getCurrentLocale()].serverUnreachableTitle, options)
    this.name = 'NetworkError'
  }
}

// StepUpChallenge は、ステップアップ認証を求める応答が示す再認可の条件である。
// RFC 9470 の 401 は WWW-Authenticate に max_age と acr_values を載せる。max_age のない 401 は
// 新しさを求めない（制御面の読み出しのように水準だけを求める）。Cookie の 403 は条件を載せないので、
// デフォルトの経過秒数を使う。
export type StepUpChallenge = { maxAge?: number; acrValues?: string }

const DEFAULT_STEP_UP_MAX_AGE_SECONDS = 300

// StepUpRequiredError は、操作が直近の再認証を求めて拒否されたことを表す。トークンの失効を
// 表す UnauthenticatedError とは別の型にし、ポータルが保持したトークンを捨てないようにする。
export class StepUpRequiredError extends AuthenticationAPIError {
  constructor(
    message: string,
    code: string,
    readonly challenge: StepUpChallenge,
  ) {
    super(message, code)
    this.name = 'StepUpRequiredError'
  }
}

// parseBearerChallenge は WWW-Authenticate の Bearer の認証パラメーターを読む。
export function parseBearerChallenge(header: string | null | undefined): Record<string, string> {
  const params: Record<string, string> = {}
  if (!header) return params
  const pattern = /([A-Za-z_]+)="([^"]*)"/g
  for (const match of header.matchAll(pattern)) params[match[1]] = match[2]
  return params
}

function stepUpChallenge(response: Response): StepUpChallenge {
  const params = parseBearerChallenge(response.headers?.get('WWW-Authenticate'))
  const maxAge = params.max_age === undefined ? Number.NaN : Number(params.max_age)
  const challenge: StepUpChallenge = params.acr_values ? { acrValues: params.acr_values } : {}
  if (Number.isInteger(maxAge) && maxAge >= 0) challenge.maxAge = maxAge
  else if (response.status === 403) challenge.maxAge = DEFAULT_STEP_UP_MAX_AGE_SECONDS
  return challenge
}

// stepUpRequiredError は、失敗応答がステップアップ認証を求めるものなら、その条件を持つ
// エラーを返す。RFC 9470 の 401 と、Cookie の経路の 403 step_up_required の両方を扱う。
function stepUpRequiredError(response: Response, body: APIError): StepUpRequiredError | null {
  const code = apiErrorCode(body)
  const challenged =
    parseBearerChallenge(response.headers?.get('WWW-Authenticate')).error ===
    'insufficient_user_authentication'
  if (
    (response.status === 401 && (challenged || code === 'insufficient_user_authentication')) ||
    (response.status === 403 && code === 'step_up_required')
  ) {
    return new StepUpRequiredError(
      apiErrorMessage(body),
      code ?? 'insufficient_user_authentication',
      stepUpChallenge(response),
    )
  }
  return null
}

export function apiErrorCode(body: APIError): string | undefined {
  if (body.error) return body.error
  if (!body.type?.startsWith(PROBLEM_TYPE_PREFIX)) return undefined
  const code = body.type.slice(PROBLEM_TYPE_PREFIX.length)
  return code || undefined
}

export function apiErrorMessage(
  body: APIError,
  fallback = commonDictionary[getCurrentLocale()].networkError,
): string {
  if (apiErrorCode(body) === 'precondition_failed') {
    return commonDictionary[getCurrentLocale()].editConflict
  }
  return body.message ?? body.error_description ?? body.detail ?? body.title ?? fallback
}

export function authenticationAPIError(body: APIError, fallback?: string): AuthenticationAPIError {
  return new AuthenticationAPIError(
    apiErrorMessage(body, fallback),
    apiErrorCode(body),
    body.retry_after_seconds,
    body,
  )
}

export async function responseAPIError(
  response: Response,
  fallback?: string,
): Promise<AuthenticationAPIError> {
  const body = await readErrorBody(response)
  return withStatus(
    stepUpRequiredError(response, body) ?? authenticationAPIError(body, fallback),
    response,
  )
}

function withStatus<E extends AuthenticationAPIError>(error: E, response: Response): E {
  error.status = response.status
  return error
}

// 失敗応答の本文は表示する文を探すためだけに読むので、読めなければ代わりの文へ落とす。
async function readErrorBody(response: Response): Promise<APIError> {
  return (await response.json().catch(() => ({}))) as APIError
}

// 本文の欠落は状態コードと Content-Length で判定する。読めない本文は空の結果ではなく
// 失敗として返し、画面が空の一覧や詳細を正常に受け取ったものとして描画しないようにする。
async function readSuccessBody(response: Response): Promise<unknown> {
  if (
    response.status === 204 ||
    response.status === 205 ||
    response.headers?.get('Content-Length') === '0'
  ) {
    return undefined
  }
  try {
    return await response.json()
  } catch {
    throw authenticationAPIError({})
  }
}

// bearerTokenProvider は OIDC RP モジュール (api/oidc) が登録する access token 取得関数。
// core → oidc の循環 import を避けるため、依存方向を逆 (oidc が core に登録) にする。
let bearerTokenProvider: () => string | null = () => null

export function setBearerTokenProvider(provider: () => string | null) {
  bearerTokenProvider = provider
}

async function doFetch<T>(
  url: string,
  init?: RequestInit,
): Promise<{ body: T; response: Response }> {
  const token = bearerTokenProvider()
  const headers = token
    ? { ...(init?.headers ?? {}), Authorization: `Bearer ${token}` }
    : init?.headers
  const response = await fetch(tenantURL(url), {
    credentials: 'same-origin',
    cache: 'no-store',
    ...init,
    ...(headers ? { headers } : {}),
  }).catch((cause: unknown) => {
    throw new NetworkError({ cause })
  })
  if (!response.ok) {
    const body = await readErrorBody(response)
    // 再認証を求める 401 をトークンの失効として扱うと、ポータルが保持したトークンを捨てて
    // 画面をログインからやり直させる。先に区別する。
    const stepUp = stepUpRequiredError(response, body)
    if (stepUp) throw withStatus(stepUp, response)
    if (response.status === 401) {
      throw new UnauthenticatedError(apiErrorMessage(body), apiErrorCode(body))
    }
    throw withStatus(authenticationAPIError(body), response)
  }
  // 応答の形は検証しない。本文のない成功は undefined になり、結果を使わない操作だけが受け取る。
  return { body: (await readSuccessBody(response)) as T, response }
}

export async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const { body, response } = await doFetch<T>(url, init)
  const tag = response.headers?.get('ETag')
  if (tag) rememberETag(body, tag)
  return body
}

// タグは取得した本文に結び付ける。別の GET で進んだタグを、古い編集へ流用しない。
const resourceTags = new WeakMap<object, string>()

function rememberETag(value: unknown, tag: string) {
  if (value === null || typeof value !== 'object') return
  resourceTags.set(value, tag)
  for (const child of Object.values(value)) rememberETag(child, tag)
}

export function conditionalAdminRequest(
  csrfToken: string,
  method: string,
  body: unknown,
  snapshot?: object,
): RequestInit {
  const init = adminRequest(csrfToken, method, body)
  const tag = snapshot && resourceTags.get(snapshot)
  if (tag) init.headers = { ...init.headers, 'If-Match': tag }
  return init
}

// 変換する PUT は検証子を返さない。読み直した本文とタグを一緒に編集の基準にする。
export async function replaceResource<T>(
  url: string,
  csrfToken: string,
  body: unknown,
  snapshot?: object,
): Promise<T> {
  await request(url, conditionalAdminRequest(csrfToken, 'PUT', body, snapshot))
  return refreshSavedResource<T>(url)
}

export async function refreshSavedResource<T>(url: string): Promise<T> {
  try {
    return await request<T>(url)
  } catch {
    throw new AuthenticationAPIError(commonDictionary[getCurrentLocale()].savedRefreshFailed)
  }
}

// 一覧の行から削除する場合も、削除の直前の単一リソースを条件にする。
export async function readSnapshotIfNeeded(
  url: string,
  snapshot?: object,
): Promise<object | undefined> {
  return snapshot && resourceTags.has(snapshot) ? snapshot : request<object>(url)
}

// Page ラップは cursor pagination の応答: body は素のドメインデータのまま、
// 前後ページの有無・cursor は Link レスポンスヘッダにだけ出てくる。
export type Page<T> = {
  body: T
  hasFirst: boolean
  previousCursor: string | null
  nextCursor: string | null
  lastCursor: string | null
  totalItems: number
  totalPages: number
  currentPage: number
  pageSize: number
}

// requestPage は request() と同じ fetch/エラー処理を共有しつつ、Link ヘッダから
// rel="prev" / rel="next" の cursor query param を抜き出して返す。
export async function requestPage<T>(url: string, init?: RequestInit): Promise<Page<T>> {
  const { body, response } = await doFetch<T>(url, init)
  const link = response.headers.get('Link')
  return {
    body,
    hasFirst: hasLinkRel(link, 'first'),
    previousCursor: parseCursorForRel(link, 'prev'),
    nextCursor: parseCursorForRel(link, 'next'),
    lastCursor: parseCursorForRel(link, 'last'),
    totalItems: parsePaginationHeader(response, 'Pagination-Total-Items'),
    totalPages: parsePaginationHeader(response, 'Pagination-Total-Pages'),
    currentPage: parsePaginationHeader(response, 'Pagination-Current-Page'),
    pageSize: parsePaginationHeader(response, 'Pagination-Page-Size'),
  }
}

// CursorPage は総件数を持たないキーセット一覧の応答: cursor だけが Link ヘッダに出て、
// Pagination-* ヘッダは契約に含まれない。
export type CursorPage<T> = {
  body: T
  previousCursor: string | null
  nextCursor: string | null
}

export async function requestCursorPage<T>(
  url: string,
  init?: RequestInit,
): Promise<CursorPage<T>> {
  const { body, response } = await doFetch<T>(url, init)
  const link = response.headers?.get('Link') ?? null
  return {
    body,
    previousCursor: parseCursorForRel(link, 'prev'),
    nextCursor: parseCursorForRel(link, 'next'),
  }
}

type PageRel = 'first' | 'prev' | 'next' | 'last'

function linkURLForRel(link: string | null, rel: PageRel): URL | null {
  if (!link) return null
  for (const entry of link.split(/,\s*(?=<)/)) {
    const target = entry.match(/^\s*<([^>]+)>/)
    const relation = entry.match(/(?:^|;)\s*rel\s*=\s*(?:"([^"]*)"|([^;\s,]+))/i)
    if (!target || !(relation?.[1] ?? relation?.[2] ?? '').split(/\s+/).includes(rel)) continue
    try {
      return new URL(target[1], window.location.origin)
    } catch {
      return null
    }
  }
  return null
}

function hasLinkRel(link: string | null, rel: PageRel): boolean {
  return linkURLForRel(link, rel) !== null
}

function parseCursorForRel(link: string | null, rel: PageRel): string | null {
  return linkURLForRel(link, rel)?.searchParams.get('cursor') ?? null
}

function parsePaginationHeader(response: Response, name: string): number {
  const value = response.headers.get(name)
  if (value === null || !/^\d+$/.test(value)) {
    throw new Error(`Missing or invalid ${name} response header`)
  }
  const parsed = Number(value)
  if (!Number.isSafeInteger(parsed)) throw new Error(`Invalid ${name} response header`)
  return parsed
}

export function adminRequest(csrfToken: string, method: string, body?: unknown): RequestInit {
  return {
    method,
    headers: {
      'Content-Type': 'application/json',
      'X-CSRF-Token': csrfToken,
    },
    ...(body === undefined ? {} : { body: JSON.stringify(body) }),
  }
}

export function tenantBasePath(path = window.location.pathname): string {
  const match = path.match(/^\/realms\/([a-z0-9][a-z0-9-]{0,62})(?:\/|$)/)
  return match ? `/realms/${match[1]}` : ''
}

export function tenantLocalPath(): string {
  const base = tenantBasePath()
  const path = window.location.pathname.slice(base.length)
  return path === '' ? '/' : path
}

// TanStack Router はテナント基底を basepath として別管理するため、Link には
// tenantURL が生成した URL 自身から基底を除いたローカルパスを渡す。
export function tenantRouterPath(path: string): string {
  const base = tenantBasePath(path)
  const localPath = path.slice(base.length)
  return localPath === '' ? '/' : localPath
}

// ローカル開発でこの補完を必要とする既知の bare origin: Vite dev server (5173)、
// E2E 専用ルート (5174)、docker-compose の frontend (8080)。ユニットテストなどの
// 他 localhost ポートへこの補完を広げない。
const LOCAL_DEFAULT_TENANT_PORTS = new Set(['5173', '5174', '8080'])

export function tenantURL(path: string): string {
  const base = tenantBasePath()
  // バックエンドの bare route は fail-closed のまま、クライアント生成 URL のみ補完する。
  const localDefaultTenant =
    base === '' &&
    window.location.hostname === 'localhost' &&
    LOCAL_DEFAULT_TENANT_PORTS.has(window.location.port)
  return `${localDefaultTenant ? '/realms/default' : base}${path}`
}

// validReturnTo は login 後に戻ってよい同一オリジンの内部パスかを判定する。
// 管理 UI (/admin 配下) と WS-Federation passive エンドポイント (/wsfed と、Microsoft Entra ID のアプリの
// /wsfed/entra/<アプリ>) を許可する。
export function validReturnTo(returnTo: string): boolean {
  if (!returnTo.startsWith('/') || returnTo.includes('\\')) return false
  const parsed = new URL(returnTo, window.location.origin)
  if (parsed.origin !== window.location.origin) return false
  const adminRoot = tenantURL('/admin')
  const wsfedPath = tenantURL('/wsfed')
  return (
    parsed.pathname === adminRoot ||
    parsed.pathname.startsWith(`${adminRoot}/`) ||
    parsed.pathname === wsfedPath ||
    isEntraApplicationPath(parsed.pathname, `${wsfedPath}/entra/`)
  )
}

// isEntraApplicationPath は、pathname が prefix の直下の 1 階層（アプリの ID）であるかを返す。
function isEntraApplicationPath(pathname: string, prefix: string): boolean {
  if (!pathname.startsWith(prefix)) return false
  const application = pathname.slice(prefix.length)
  return application !== '' && !application.includes('/')
}

export function base64URL(value: Uint8Array) {
  let binary = ''
  for (const byte of value) {
    binary += String.fromCharCode(byte)
  }
  return btoa(binary).replaceAll('+', '-').replaceAll('/', '_').replaceAll('=', '')
}
