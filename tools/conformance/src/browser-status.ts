// 適合試験スイートの API の応答と、Chrome で開いた画面の状態から、駆動の次の操作を決める純粋な部分。
//
// スイートは訪問の通知（POST /api/runner/browser/{id}/visit）を受けると、同期して URL を urls から
// visited へ移す。駆動は訪問の前に通知するので、次の取得で同じ URL を二度選ばない。

export type BrowserStatus = {
  id: string
  urls?: string[]
  visited?: string[]
}

// GET /api/log/{id}/images の要素。スクリーンショットを求める試験は upload にプレースホルダーの名前を置き、
// 画像が届くとスイートが upload を消して img を置く。
export type ImageEntry = {
  upload?: string
  img?: string
  src?: string
}

// login と consent は駆動が操作する画面、idmagic-page はそれ以外の IdMagic の応答（SPA のエラーの画面や、
// SPA を通さない JSON のエラー）、loading は SPA が画面の種類を表明する前である。
export type PageKind =
  | 'login'
  | 'consent'
  | 'idmagic-page'
  | 'loading'
  | 'suite-complete'
  | 'suite-other'

// 画面から読む値。IdMagic の SPA は #root に描画し、meta[name="idmagic:page"] で画面の種類を示す。
export type PageState = {
  href: string
  spa: boolean
  page: string | null
  loginForm: boolean
  complete: boolean
}

export function pendingVisits(status: BrowserStatus): string[] {
  const visited = new Set(status.visited ?? [])
  return (status.urls ?? []).filter((url) => !visited.has(url))
}

export function pendingPlaceholders(entries: ImageEntry[]): string[] {
  return entries.flatMap((entry) => (entry.upload === undefined ? [] : [entry.upload]))
}

export function finishesWithLoginScreenshot(entry: ImageEntry): boolean {
  return (
    entry.upload !== undefined &&
    (entry.src === 'ExpectLoginPageWithLogo' ||
      entry.src === 'ExpectLoginPageWithPolicyLink' ||
      entry.src === 'ExpectLoginPageWithTosLink')
  )
}

export function classifyPage(state: PageState, suiteBaseUrl: string): PageKind {
  // スイートの画面は、IdMagic が応答をリダイレクトで返した先である。
  if (state.href.startsWith(suiteBaseUrl)) return state.complete ? 'suite-complete' : 'suite-other'
  // SPA を通さない応答（認可エラーの JSON など）は、届いた時点で描画が終わっている。
  if (state.href === 'about:blank') return 'loading'
  if (!state.spa) return 'idmagic-page'
  if (state.page === null) return 'loading'
  // SPA は meta を先に出し、フォームを後から描画する。フォームが出るまでは入力しない。
  if (state.page === 'login') return state.loginForm ? 'login' : 'loading'
  if (state.page === 'consent') return 'consent'
  return 'idmagic-page'
}

// スクリーンショットは、利用者が見る画面が描画されてから撮る。同意の画面は試験が求める画面にならない。
export function isScreenshotTarget(kind: PageKind): boolean {
  return kind === 'login' || kind === 'idmagic-page'
}

export type RPSignInOutcome = 'signed-in' | 'rejected'

export function rpSignInOutcome(
  state: { href: string; page: string | null; body: string },
  realmUrl: string,
  accountStatus: number,
  username: string | undefined,
): RPSignInOutcome | undefined {
  const url = new URL(state.href)
  if (url.origin !== new URL(realmUrl).origin) return undefined
  if (
    state.page === 'account-home' &&
    accountStatus === 200 &&
    username === 'user-subject-1234531'
  ) {
    return 'signed-in'
  }
  if (
    url.pathname !== new URL(`${realmUrl}/api/auth/federation/oidc/callback`).pathname ||
    accountStatus !== 401
  ) {
    return undefined
  }
  try {
    const problem = JSON.parse(state.body) as { status?: number; type?: string }
    if (problem?.status === 401 && problem.type === 'urn:idmagic:error:federation_failed')
      return 'rejected'
  } catch {
    // Chrome の通信エラーや中継のエラーは、コールバックの拒否と区別する。
  }
  return undefined
}
