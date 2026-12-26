// ブラウザーを起動せずに、実際の画面を模擬の DOM へ描き、通信だけを実際の Go の API へ送る。
//
// ブラウザーに代わって行うのは、画面の読み込み、リダイレクトの追跡、Cookie の保管である。
// Cookie は名前と経路と期限だけを見る。SameSite、Secure、CSP のように、ブラウザー自身の判断が
// 結果を決めるものは模擬しない。それらを確かめるテストは tests/e2e に置く。
import { createElement, StrictMode } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { RouterProvider } from '@tanstack/react-router'
import viteConfig from '../../vite.config'
import { setBearerTokenProvider } from '../../src/api/core'
import { currentBearer } from '../../src/api/oidc'
import { LocaleProvider } from '../../src/lib/i18n'
import { createAppRouter } from '../../src/router'
import { attachPageDiagnostics } from '../support/actions'
import type { Page } from '../support/page'
import { POLL_INTERVAL_MS } from '../support/polling'
import { apiLogPath, uiOrigin } from '../support/stack'

const sourceRoot = `${import.meta.dir}/../../src/`
const REDIRECT_LIMIT = 20
const CLICK_BUDGET_MS = 10_000

const platformFetch = globalThis.fetch

let apiOrigin = ''

export function connectDomPagesTo(origin: string): void {
  apiOrigin = origin
}

// API が答えるパスは、開発用ゲートウェイの設定から読む。書き写すと、経路を足したときに
// 画面として描くか API へ送るかの判断がずれる。
const apiRoutes = Object.keys(viteConfig.server?.proxy ?? {}).map((key) =>
  key.startsWith('^')
    ? (path: string) => new RegExp(key).test(path)
    : (path: string) => path.startsWith(key),
)

function answersFromAPI(url: URL): boolean {
  return apiRoutes.some((matches) => matches(url.pathname + url.search))
}

// ポータルのアクセストークンはモジュールの変数にあり、ブラウザーでは読み込みのたびに消える。ここでは
// モジュールが残るので、トークンを持たずに始まるポータルの外の画面では、前の画面の値を使わせない。
function forgetBearerOutsidePortals(url: URL): void {
  const portal = /^(\/realms\/[^/]+)?\/(admin|account|system|gateway)(\/|$)/.test(url.pathname)
  setBearerTokenProvider(portal ? currentBearer : () => null)
}

type StoredCookie = { name: string; value: string; path: string; expires: number }

class CookieJar {
  private cookies: StoredCookie[] = []

  header(path: string): string {
    this.cookies = this.cookies.filter((cookie) => cookie.expires > Date.now())
    return this.cookies
      .filter((cookie) => path === cookie.path || path.startsWith(cookie.path.replace(/\/?$/, '/')))
      .map((cookie) => `${cookie.name}=${cookie.value}`)
      .join('; ')
  }

  store(response: Response): void {
    for (const line of response.headers.getSetCookie()) {
      const parsed = Bun.Cookie.parse(line)
      const path = parsed.path ?? '/'
      this.cookies = this.cookies.filter(
        (cookie) => cookie.name !== parsed.name || cookie.path !== path,
      )
      const expires =
        parsed.maxAge !== undefined
          ? Date.now() + parsed.maxAge * 1000
          : parsed.expires
            ? new Date(parsed.expires).getTime()
            : Number.POSITIVE_INFINITY
      // 値は符号化を変えずに送り返すので、解釈した値ではなく元の綴りを保つ。
      const value = line.slice(line.indexOf('=') + 1).split(';', 1)[0]!
      this.cookies.push({ name: parsed.name, value, path, expires })
    }
  }
}

// send は、画面のオリジンへの要求を API へ直接届ける。Host と Origin はブラウザーが送る値にする。
async function send(jar: CookieJar | null, url: URL, init: RequestInit): Promise<Response> {
  const headers = new Headers(init.headers)
  headers.set('Host', new URL(uiOrigin).host)
  if (jar) {
    const cookie = jar.header(url.pathname)
    if (cookie) headers.set('Cookie', cookie)
    if ((init.method ?? 'GET') !== 'GET') headers.set('Origin', uiOrigin)
  }
  const response = await platformFetch(`${apiOrigin}${url.pathname}${url.search}`, {
    ...init,
    headers,
  })
  jar?.store(response)
  return response
}

// fetchFromOutside は、ブラウザーではないクライアント（RP やデバイス）として API を呼ぶ。
export function fetchFromOutside(path: string, init: RequestInit = {}): Promise<Response> {
  return send(null, new URL(path, uiOrigin), init)
}

function abortable(init: RequestInit): RequestInit {
  // 画面が渡す signal は Happy DOM の実装なので、Bun の fetch が受け取れる signal へ写す。
  const signal = init.signal
  if (!signal) return init
  const controller = new AbortController()
  if (signal.aborted) controller.abort()
  else signal.addEventListener('abort', () => controller.abort())
  return { ...init, signal: controller.signal }
}

// 文書の URL は画面のコードから見えない口で変える。Happy DOM が window に置く操作である。
const { happyDOM } = window as unknown as { happyDOM: { setURL(url: string): void } }

// 開いている画面は一つだけである。模擬の DOM はプロセスに一つしかない。
let current: DomPage | undefined

class DomPage implements Page {
  private readonly jar = new CookieJar()
  private root: Root | undefined
  private external: string | undefined
  // 遷移のたびに増やし、追い越された読み込みに画面を描かせない。
  private generation = 0
  readonly failures: string[] = []

  get url(): string {
    return this.external ?? window.location.href
  }

  // 画面を離れた後に届いた応答は、ブラウザーでは文書とともに捨てられる。返すと、前の画面の続きの
  // 処理が次の画面を遷移させる。本文も読み終えてから返し、続きの処理を待ち時間なしに終わらせる。
  async fetch(input: RequestInfo | URL, init: RequestInit = {}): Promise<Response> {
    const url = new URL(input instanceof Request ? input.url : input, window.location.href)
    if (url.origin !== uiOrigin) throw new TypeError(`cross-origin fetch: ${url}`)
    const generation = this.generation
    const response = await send(this.jar, url, abortable(init))
    const body = await response.arrayBuffer()
    if (generation !== this.generation) return new Promise(() => {})
    const { status, statusText, headers } = response
    return new Response(body.byteLength === 0 ? null : body, { status, statusText, headers })
  }

  async navigate(target: string): Promise<void> {
    const generation = ++this.generation
    let url = new URL(target, this.external ?? window.location.href)
    for (let hop = 0; hop < REDIRECT_LIMIT; hop++) {
      if (url.origin !== uiOrigin) {
        this.unload()
        this.external = url.href
        return
      }
      if (!answersFromAPI(url)) {
        this.load(url)
        return
      }
      const response = await send(this.jar, url, {
        redirect: 'manual',
        headers: { Accept: 'text/html' },
      })
      if (generation !== this.generation) return
      const location = response.headers.get('Location')
      if (location === null || response.status < 300 || response.status >= 400) {
        const body = await response.text()
        this.unload()
        happyDOM.setURL(url.href)
        document.body.textContent = body
        return
      }
      url = new URL(location, url)
    }
    throw new Error(`too many redirects: ${target}`)
  }

  // 画面のコードが始めた遷移は、呼び出しから戻った後に行う。
  follow(target: string): void {
    setTimeout(() => {
      if (current !== this) return
      this.navigate(target).catch((error) => this.failures.push(String(error)))
    }, 0)
  }

  private unload(): void {
    this.external = undefined
    this.root?.unmount()
    this.root = undefined
    document.head.replaceChildren()
    document.body.replaceChildren()
  }

  private load(url: URL): void {
    this.unload()
    happyDOM.setURL(url.href)
    // setURL は履歴の項目を変えないので、戻る操作の行き先になる URL も合わせる。
    window.history.replaceState(null, '', url.href)
    forgetBearerOutsidePortals(url)
    const container = document.createElement('div')
    container.id = 'root'
    document.body.append(container)
    this.root = createRoot(container)
    this.root.render(
      createElement(
        StrictMode,
        null,
        createElement(
          LocaleProvider,
          null,
          createElement(RouterProvider, { router: createAppRouter() }),
        ),
      ),
    )
  }

  async evaluate<T = unknown>(script: string): Promise<T> {
    const bundled = script.replaceAll(/import\((['"])\/src\//g, `import($1${sourceRoot}`)
    // ブラウザーでは評価の往復の間に、前の操作が予約した再描画が済む。同じ順序にする。
    await Bun.sleep(0)
    // biome-ignore lint/security/noGlobalEval: 実ブラウザーの evaluate と同じスクリプトを、描いた画面の中で評価する。
    const value = await globalThis.eval(bundled)
    // ブラウザーから返る値と同じく、値だけを写す。要素などの写せないものは返さない。
    if (value === null || typeof value !== 'object') return value as T
    if (value instanceof Node) return undefined as T
    return JSON.parse(JSON.stringify(value)) as T
  }

  private async actionable(selector: string): Promise<HTMLElement> {
    const deadline = Date.now() + CLICK_BUDGET_MS
    while (Date.now() < deadline) {
      const target = document.querySelector<HTMLElement>(selector)
      if (target && !target.matches(':disabled')) return target
      await Bun.sleep(POLL_INTERVAL_MS)
    }
    throw new Error(`element not found or disabled: ${selector}, last url=${this.url}`)
  }

  async click(selector: string): Promise<void> {
    const target = await this.actionable(selector)
    const options = { bubbles: true, cancelable: true, button: 0 }
    target.dispatchEvent(new PointerEvent('pointerdown', options))
    target.dispatchEvent(new MouseEvent('mousedown', options))
    target.focus()
    target.dispatchEvent(new PointerEvent('pointerup', options))
    target.dispatchEvent(new MouseEvent('mouseup', options))
    target.click()
  }

  async type(text: string): Promise<void> {
    const target = document.activeElement
    if (!(target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement))
      throw new Error('no text field has the focus')
    const prototype = Object.getPrototypeOf(target)
    Object.getOwnPropertyDescriptor(prototype, 'value')?.set?.call(target, target.value + text)
    target.dispatchEvent(new InputEvent('input', { bubbles: true, data: text }))
  }

  async press(key: string): Promise<void> {
    const target = document.activeElement ?? document.body
    target.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
    target.dispatchEvent(new KeyboardEvent('keyup', { key, bubbles: true, cancelable: true }))
  }

  close(): void {
    this.generation++
    this.unload()
    window.sessionStorage.clear()
    window.localStorage.clear()
    if (current === this) current = undefined
  }
}

function installBrowserBehaviour(): void {
  globalThis.fetch = Object.assign(
    (input: RequestInfo | URL, init?: RequestInit) =>
      current
        ? current.fetch(input, init)
        : Promise.reject(new Error('no page is open; use fetchFromOutside')),
    { preconnect: platformFetch.preconnect },
  )
  const location = Object.getPrototypeOf(window.location) as Location
  location.assign = (url) => current?.follow(String(url))
  location.replace = (url) => current?.follow(String(url))
  location.reload = () => current?.follow(window.location.href)
  const href = Object.getOwnPropertyDescriptor(location, 'href')!
  Object.defineProperty(location, 'href', {
    ...href,
    set: (url: string) => current?.follow(String(url)),
  })
  // ルーターが引き受けなかったリンクは、ブラウザーでは文書の遷移になる。
  window.addEventListener('click', (event) => {
    if (event.defaultPrevented) return
    const link = (event.target as Element | null)?.closest?.('a[href]')
    if (!link) return
    event.preventDefault()
    current?.follow(link.getAttribute('href')!)
  })
}

installBrowserBehaviour()

// openPage は、ログインしていない新しい画面を開く。前の画面を閉じ忘れていれば、その場で失敗する。
export async function openPage(): Promise<Page> {
  if (current) throw new Error('the previous page is still open')
  // 前の画面が受け取り終えた応答の続きを、新しい画面を置く前に終わらせる。
  await Bun.sleep(0)
  const page = new DomPage()
  current = page
  attachPageDiagnostics(page, () => [`server log: ${apiLogPath}`, ...page.failures].join('\n  '))
  return page
}
