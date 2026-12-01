// 適合試験スイートが利用者に訪問を求める URL を、実物の Chrome で訪問する。
//
// スイートの組み込みブラウザー（HtmlUnit）は ES モジュールを実行しないので、IdMagic の SPA の
// ログイン画面を描画できない。そこで試験の構成に "browser" を書かず、スイートの API
// （GET /api/runner/browser/{id}）が示す URL をこの駆動が訪問し、訪問済みを通知する。
// 利用者が手で試験を進めるときと同じ経路である。
//
// 一つの試験の間は Cookie を保ち（prompt=none などがセッションを前提にする）、試験が変わったら消す。

import {
  type BrowserStatus,
  classifyPage,
  finishesWithLoginScreenshot,
  type ImageEntry,
  isScreenshotTarget,
  type PageKind,
  type PageState,
  pendingPlaceholders,
  pendingVisits,
} from './browser-status'

export type DriverOptions = {
  suiteBaseUrl: string
  username: string
  password: string
  hostResolverRules: string
  shouldStop: () => Promise<boolean>
  log: (line: string) => void
}

const POLL_MS = 500
const VISIT_TIMEOUT_MS = 30_000
const ACTION_TIMEOUT_MS = 10_000

export async function runBrowserDriver(options: DriverOptions): Promise<void> {
  let view: Bun.WebView | undefined
  let currentTest: string | undefined
  try {
    while (!(await options.shouldStop())) {
      const running = await suiteJson<string[]>(options, '/api/runner/running')
      for (const testId of running ?? []) {
        const status = await suiteJson<BrowserStatus>(options, `/api/runner/browser/${testId}`)
        if (status === undefined) continue
        for (const url of pendingVisits(status)) {
          try {
            if (view === undefined || currentTest !== testId) {
              view?.close()
              view = openView(options)
              currentTest = testId
              // Chrome は Bun プロセス内で Cookie を共有する。空のページで CDP を接続し、
              // 試験先を初めて訪問する前に前回の Cookie を消す。
              await view.navigate('about:blank')
              await view.cdp('Network.clearBrowserCookies')
            }
            await visit(options, view, testId, url)
          } catch (error) {
            // 駆動の失敗で計画全体を止めない。スイートはこの試験の訪問を待って時間切れにし、
            // 実行器が未知の失敗として報告する。次の訪問は新しいビューで始める。
            options.log(
              `${testId}: DRIVER FAILED on ${url}: ${error instanceof Error ? error.message : String(error)}`,
            )
            view?.close()
            view = undefined
          }
        }
      }
      await Bun.sleep(POLL_MS)
    }
  } finally {
    view?.close()
  }
}

function openView(options: DriverOptions): Bun.WebView {
  return new Bun.WebView({
    width: 1024,
    height: 768,
    backend: {
      type: 'chrome',
      argv: [
        '--no-sandbox',
        '--disable-dev-shm-usage',
        `--host-resolver-rules=${options.hostResolverRules}`,
        // 使い捨てのスタックの証明書は Caddy の内部 CA が発行し、スイートの証明書は自己署名である。
        '--ignore-certificate-errors',
      ],
    },
  })
}

async function visit(
  options: DriverOptions,
  view: Bun.WebView,
  testId: string,
  url: string,
): Promise<void> {
  options.log(`${testId}: visit ${url}`)
  await suiteFetch(
    options,
    `/api/runner/browser/${testId}/visit?url=${encodeURIComponent(url)}`,
    'POST',
  )
  await view.navigate(url)
  const deadline = Date.now() + VISIT_TIMEOUT_MS
  let lastKind: PageKind | 'navigating' | undefined
  while (Date.now() < deadline) {
    const kind = await pageKind(view, options.suiteBaseUrl)
    if (kind !== lastKind) options.log(`${testId}: page ${kind}`)
    lastKind = kind
    if (kind === 'suite-complete') return
    // スクリーンショットを求める試験（エラーの画面、再ログインの画面）には、操作の前に撮って送る。
    // 画像だけで終わる試験では、次の試験に前のコールバックが届かないよう、訪問を終える。
    if (kind !== 'navigating' && isScreenshotTarget(kind)) {
      if (await uploadScreenshots(options, view, testId, kind)) return
    }
    if (kind === 'login') await login(view, options)
    if (kind === 'consent') await clickAndWait(view, 'button.tenant-primary-cta')
    await Bun.sleep(POLL_MS)
  }
  // IdMagic が要求を拒否してエラーの画面に留まるのは、試験が求める結果のことがある。
  options.log(`${testId}: stayed on ${lastKind} after ${VISIT_TIMEOUT_MS} ms`)
}

// 埋まっていないプレースホルダーのすべてへ、今の画面の画像を送る。訪問を終えるかを返す。
// 画像を受けた試験の結果は REVIEW になり、スクリーンショットの内容は人が結果の zip で確かめる。
async function uploadScreenshots(
  options: DriverOptions,
  view: Bun.WebView,
  testId: string,
  kind: PageKind,
): Promise<boolean> {
  const entries = (await suiteJson<ImageEntry[]>(options, `/api/log/${testId}/images`)) ?? []
  const placeholders = pendingPlaceholders(entries)
  if (placeholders.length === 0) return false
  const image = `data:image/png;base64,${await view.screenshot({ encoding: 'base64', format: 'png' })}`
  for (const placeholder of placeholders) {
    options.log(`${testId}: upload screenshot to ${placeholder}`)
    const response = await suiteFetch(
      options,
      `/api/log/${testId}/images/${placeholder}`,
      'POST',
      image,
    )
    if (!response?.ok)
      throw new Error(
        `screenshot upload to ${placeholder} failed: ${response?.status ?? 'no response'}`,
      )
  }
  return kind === 'idmagic-page' || entries.some(finishesWithLoginScreenshot)
}

async function login(view: Bun.WebView, options: DriverOptions): Promise<void> {
  await clickVisible(view, 'input[name="username"]')
  await view.type(options.username)
  await clickVisible(view, 'input[name="password"]')
  await view.type(options.password)
  await clickAndWait(view, 'button[type="submit"]')
}

// click は要素が表示領域の中にあることを待つが、表示領域へ動かさない。同意の画面の許可のボタンは、
// 同意の内容の下にあって最初の表示領域の外に出ることがあるので、先に動かす。
async function clickVisible(view: Bun.WebView, selector: string): Promise<void> {
  await view.scrollTo(selector, { timeout: ACTION_TIMEOUT_MS })
  await view.click(selector, { timeout: ACTION_TIMEOUT_MS })
}

// 送信の後、遷移する前の同じ画面へ再び入力しない。
async function clickAndWait(view: Bun.WebView, selector: string): Promise<void> {
  await clickVisible(view, selector)
  await Bun.sleep(1_000)
}

async function pageKind(view: Bun.WebView, suiteBaseUrl: string): Promise<PageKind | 'navigating'> {
  try {
    const result = await view.evaluate(`JSON.stringify({
      href: location.href,
      spa: document.getElementById('root') !== null,
      page: document.querySelector('meta[name="idmagic:page"]')?.getAttribute('content') ?? null,
      loginForm: document.querySelector('input[name="username"]') !== null,
      complete: document.getElementById('submission_complete') !== null,
    })`)
    return classifyPage(JSON.parse(String(result)) as PageState, suiteBaseUrl)
  } catch {
    // 遷移中は破棄済みの文書に当たって失敗する。次の周回で読み直す。
    return 'navigating'
  }
}

async function suiteJson<T>(options: DriverOptions, path: string): Promise<T | undefined> {
  const response = await suiteFetch(options, path, 'GET')
  if (response === undefined || !response.ok) return undefined
  return (await response.json()) as T
}

async function suiteFetch(
  options: DriverOptions,
  path: string,
  method: 'GET' | 'POST',
  body?: string,
): Promise<Response | undefined> {
  try {
    return await fetch(new URL(path, options.suiteBaseUrl), {
      method,
      body,
      headers: body === undefined ? undefined : { 'content-type': 'text/plain' },
      tls: { rejectUnauthorized: false },
    })
  } catch {
    // スイートの起動前と終了後は接続できない。
    return undefined
  }
}
