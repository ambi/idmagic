// 適合試験スイートが利用者に訪問を求める URL を、実物の Chrome で訪問する。
//
// スイートの組み込みブラウザー（HtmlUnit）は ES モジュールを実行しないので、IdMagic の SPA の
// ログイン画面を描画できない。そこで試験の構成に "browser" を書かず、スイートの API
// （GET /api/runner/browser/{id}）が示す URL をこの駆動が訪問し、訪問済みを通知する。
// 利用者が手で試験を進めるときと同じ経路である。
//
// 一つの試験の間は Cookie を保ち（prompt=none などがセッションを前提にする）、試験が変わったら消す。

import rpConfig from '../../../infra/conformance/oidcc-rp-config.json'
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
  type RPSignInOutcome,
  rpSignInOutcome,
} from './browser-status'

export type DriverOptions = {
  suiteBaseUrl: string
  username: string
  password: string
  clientSecret: string
  resultsDir: string
  hostResolverRules: string
  shouldStop: () => Promise<boolean>
  log: (line: string) => void
}

const POLL_MS = 500
const VISIT_TIMEOUT_MS = 30_000
const ACTION_TIMEOUT_MS = 10_000
const realmUrl = new URL('/realms/default', rpConfig.client.redirect_uri).href
const realmPath = new URL(realmUrl).pathname
const callbackPath = new URL(rpConfig.client.redirect_uri).pathname
const accountPath = `${realmPath}/api/auth/account`
const rpModulesWaitingForUserInfo = new Set([
  'oidcc-client-test',
  'oidcc-client-test-kid-absent-single-jwks',
  'oidcc-client-test-idtoken-sig-rs256',
  'oidcc-client-test-userinfo-invalid-sub',
  'oidcc-client-test-scope-userinfo-claims',
  'oidcc-client-test-client-secret-basic',
])

type TestInfo = { alias?: string; status: string; testName: string }

export async function runBrowserDriver(options: DriverOptions): Promise<void> {
  let view: Bun.WebView | undefined
  let currentTest: string | undefined
  let providerId: string | undefined
  const checkedTests = new Set<string>()
  let rpFailures = 0
  try {
    while (!(await options.shouldStop())) {
      const running = await suiteJson<string[]>(options, '/api/runner/running')
      for (const testId of running ?? []) {
        if (!checkedTests.has(testId)) {
          const info = await suiteJson<TestInfo>(options, `/api/info/${testId}`)
          if (info?.alias === rpConfig.alias && info.status === 'WAITING') {
            checkedTests.add(testId)
            view?.close()
            view = openView(options)
            currentTest = testId
            try {
              providerId ??= await createRPConnection(options, view)
              await resetBrowser(view)
              await view.cdp('Storage.clearDataForOrigin', {
                origin: new URL(realmUrl).origin,
                storageTypes: 'local_storage',
              })
              const outcome = await rpSignIn(view, providerId)
              const waitsForUserInfo = rpModulesWaitingForUserInfo.has(info.testName)
              const knownFailure = Object.hasOwn(rpConfig.browser_expected_failures, info.testName)
              const expected = waitsForUserInfo || knownFailure ? 'signed-in' : 'rejected'
              options.log(
                `${testId}: ${info.testName} RP browser ${outcome}${knownFailure && outcome === expected ? ' (expected failure)' : ''}`,
              )
              if (outcome !== expected)
                throw new Error(`expected RP browser ${expected}, got ${outcome}`)
              if (waitsForUserInfo) {
                await Bun.write(`${options.resultsDir}/${testId}.rp-userinfo-skip`, info.testName)
                const stopped = await suiteFetch(options, `/api/runner/${testId}`, 'DELETE')
                if (!stopped?.ok) throw new Error('could not stop the test waiting for UserInfo')
              }
            } catch (error) {
              const message = `${testId}: RP DRIVER FAILED: ${error instanceof Error ? error.message : String(error)}`
              options.log(message)
              rpFailures++
              await suiteFetch(options, `/api/runner/${testId}`, 'DELETE')
            }
            continue
          }
          if (
            info !== undefined &&
            (info.alias !== rpConfig.alias ||
              info.status === 'FINISHED' ||
              info.status === 'INTERRUPTED')
          ) {
            checkedTests.add(testId)
          }
        }
        const status = await suiteJson<BrowserStatus>(options, `/api/runner/browser/${testId}`)
        if (status === undefined) continue
        for (const url of pendingVisits(status)) {
          try {
            if (view === undefined || currentTest !== testId) {
              view?.close()
              view = openView(options)
              currentTest = testId
              await resetBrowser(view)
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
  if (rpFailures > 0) throw new Error(`${rpFailures} RP browser test(s) failed`)
}

async function resetBrowser(view: Bun.WebView): Promise<void> {
  // Chrome は Bun プロセス内で Cookie を共有する。空のページで CDP を接続して Cookie を消す。
  await view.navigate('about:blank')
  await view.cdp('Network.clearBrowserCookies')
}

async function createRPConnection(options: DriverOptions, view: Bun.WebView): Promise<string> {
  await resetBrowser(view)
  await view.navigate(`${realmUrl}/login`)

  const issuer = new URL(`test/a/${rpConfig.alias}/`, options.suiteBaseUrl).href
  const input = {
    display_name: 'OpenID Foundation Conformance',
    protocol: 'oidc',
    issuer,
    client_id: rpConfig.client.client_id,
    secret_reference: options.clientSecret,
    authorization_endpoint: new URL('authorize', issuer).href,
    token_endpoint: new URL('token', issuer).href,
    jwks_uri: new URL('jwks', issuer).href,
    claim_mapping: { subject: 'sub', username: 'sub' },
    linking_policy: 'none',
    jit_provisioning: true,
  }
  const result = (await view.evaluate(`(async () => {
    const transaction = await fetch('${realmPath}/api/auth/transaction?return_to=${encodeURIComponent(`${realmPath}/admin`)}')
    if (!transaction.ok) return { error: 'open admin login HTTP ' + transaction.status }
    const login = await fetch('${realmPath}/api/auth/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': (await transaction.json()).csrf_token },
      body: ${JSON.stringify(
        JSON.stringify({
          username: options.username,
          password: options.password,
          return_to: `${realmPath}/admin`,
        }),
      )},
    })
    if (!login.ok) return { error: 'admin login HTTP ' + login.status }
    const account = await fetch('${accountPath}')
    if (!account.ok) return { error: 'admin session HTTP ' + account.status }
    const { csrf_token } = await account.json()
    const headers = { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf_token }
    const path = '${realmPath}/api/admin/v1/identity-providers'
    const created = await fetch(path, { method: 'POST', headers, body: ${JSON.stringify(JSON.stringify(input))} })
    if (!created.ok) return { error: 'create identity provider HTTP ' + created.status }
    const { id } = await created.json()
    const activated = await fetch(path + '/' + encodeURIComponent(id) + '/activate', { method: 'POST', headers })
    return activated.ok ? { id } : { error: 'activate identity provider HTTP ' + activated.status }
  })()`)) as { id?: string; error?: string }
  if (result.id === undefined) throw new Error(result.error ?? 'identity provider ID missing')
  return result.id
}

async function rpSignIn(view: Bun.WebView, providerId: string): Promise<RPSignInOutcome> {
  await view.navigate(`${realmUrl}/account`)
  const selector = `a[href^="${realmPath}/api/auth/federation/start?provider_id=${providerId}"]`
  const loginDeadline = Date.now() + ACTION_TIMEOUT_MS
  while (Date.now() < loginDeadline) {
    const ready = await view
      .evaluate(`document.querySelector(${JSON.stringify(selector)}) !== null`)
      .catch(() => false)
    if (ready) break
    await Bun.sleep(POLL_MS)
  }
  await clickVisible(view, selector)
  const deadline = Date.now() + VISIT_TIMEOUT_MS
  while (Date.now() < deadline) {
    const state = (await view
      .evaluate(`(() => {
      const page = document.querySelector('meta[name="idmagic:page"]')?.getAttribute('content') ?? null
      const callback = location.pathname === '${callbackPath}'
      return { href: location.href, page, body: callback ? (document.body?.textContent ?? '') : '' }
    })()`)
      .catch(() => undefined)) as { href: string; page: string | null; body: string } | undefined
    if (state?.body && new URL(state.href).pathname === callbackPath) {
      // コールバックの JSON 文書の CSP は fetch を許さない。アカウント API へ移動し、
      // その同じブラウザーの Cookie で得たステータスを読む。
      await view.navigate(new URL(accountPath, realmUrl).href)
      const status = Number(
        await view.evaluate("performance.getEntriesByType('navigation')[0]?.responseStatus"),
      )
      const outcome = rpSignInOutcome(state, realmUrl, status, undefined)
      if (outcome === undefined)
        throw new Error(`unexpected OIDC callback (account HTTP ${status})`)
      return outcome
    }
    if (state?.page === 'account-home') {
      const account = (await view.evaluate(`(async () => {
        const response = await fetch('${accountPath}')
        return { status: response.status, username: response.ok ? (await response.json()).preferred_username : undefined }
      })()`)) as { status: number; username?: string }
      const outcome = rpSignInOutcome(state, realmUrl, account.status, account.username)
      if (outcome === undefined) throw new Error(`unexpected RP account (HTTP ${account.status})`)
      return outcome
    }
    if (state?.page === 'consent') await clickAndWait(view, 'button.tenant-primary-cta')
    await Bun.sleep(POLL_MS)
  }
  throw new Error('no authenticated account or refused OIDC callback')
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
  method: 'GET' | 'POST' | 'DELETE',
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
