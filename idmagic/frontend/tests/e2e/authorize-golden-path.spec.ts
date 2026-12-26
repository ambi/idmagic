import { consentPageDictionary } from '../../src/features/auth-flow/ConsentPage.i18n'
// SPA E2E スモーク 1 本。golden path (authorize -> login -> consent ->
// callback) を Bun.WebView (macOS: WKWebView / その他: Chrome via CDP) で縛り、
// (a) SPA dispatcher の画面分岐と (b) cross-origin redirect での code / iss 保持
// の 2 領域の回帰を機械検知する。外部のブラウザ自動化フレームワークや別ブラウザの取得は不要。
//
// startE2EEnvironment が dev スタックと衝突しない専用ポートで自前起動する:
//   ADDR=:8082 ISSUER=http://localhost:5174 go run ./idmagic/cmd/idmagic
//   VITE_DEV_PORT=5174 VITE_API_TARGET=http://localhost:8082 bun run dev
// ISSUER を UI origin (5174) に一致させるのはブラウザ origin と揃えて
// CSRF/origin 検査 (verifyBrowserRequest) を通すため。
import { expect, test } from 'bun:test'
import {
  openWebView,
  authorizePath,
  clickButtonByAnyText,
  loginFromCurrentPage,
  uiOrigin,
  waitForPage,
  waitForUrl,
} from './fixtures'

test('authorize golden path: login -> consent -> callback keeps code and iss', async () => {
  const view = await openWebView({ width: 1280, height: 2000 })
  try {
    // 画面遷移の検証を、共有スタックの同意が未保存という前提に依存させない。
    await view.navigate(`${uiOrigin}${authorizePath('e2e-state')}&prompt=consent`)

    // dispatcher 不変条件: ログイン画面が描画される。
    await waitForPage(view, 'login')
    expect(
      await view.evaluate<boolean>('!!document.querySelector(\'input[name="username"]\')'),
    ).toBe(true)
    await loginFromCurrentPage(view)

    // dispatcher 不変条件: 同意画面へ遷移する。
    await waitForPage(view, 'consent')

    await clickButtonByAnyText(view, [
      consentPageDictionary.ja.allow,
      consentPageDictionary.en.allow,
    ])

    // cross-origin redirect (5174 -> 3000) で code / iss が落ちないこと (RFC 9207)。
    await waitForUrl(view, /localhost:3000\/callback/)
    const callbackUrl = new URL(view.url)
    expect(callbackUrl.searchParams.get('code')).toBeTruthy()
    expect(callbackUrl.searchParams.get('iss')).toBeTruthy()
    expect(callbackUrl.searchParams.get('state')).toBe('e2e-state')
  } finally {
    view.close()
  }
}, 60_000)
