import { consentPageDictionary } from '../../src/features/auth-flow/ConsentPage.i18n'
// wi-79907: フロントチャネルのログアウト (REQ-OAUTH2-023、OIDC Front-Channel Logout 1.0) を、
// 強制モードの CSP を実際に適用するブラウザーで確かめる。HTML の内容を読む Go のテストは、
// CSP が iframe や遷移のスクリプトを拒む応答も通してしまう。ここでは RP が通知を受け取り、
// その後にブラウザーが戻り先へ遷移したことを、RP 側で観測する。
//
// 通知先と戻り先は HTTPS に限られる (REQ-OAUTH2-016)。RP は自己署名の証明書で立て、
// 証明書の誤りはこの WebView でだけ CDP で無視する。共有の Chrome の起動引数は変えない。
import { expect, test } from 'bun:test'
import { createHash, randomBytes } from 'node:crypto'
import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import {
  clickButtonByAnyText,
  loginFromCurrentPage,
  openWebView,
  uiOrigin,
  waitForPage,
  waitForUrl,
} from './fixtures'

type RecordedRequest = { path: string; query: URLSearchParams }

function selfSignedLocalhostCertificate(): { cert: string; key: string } {
  const dir = mkdtempSync(join(tmpdir(), 'idmagic-e2e-rp-tls-'))
  try {
    const result = Bun.spawnSync([
      'openssl',
      'req',
      '-x509',
      '-newkey',
      'rsa:2048',
      '-nodes',
      '-days',
      '1',
      '-subj',
      '/CN=localhost',
      '-addext',
      'subjectAltName=DNS:localhost',
      '-keyout',
      join(dir, 'key.pem'),
      '-out',
      join(dir, 'cert.pem'),
    ])
    if (result.exitCode !== 0) {
      throw new Error(`openssl could not create the RP certificate: ${result.stderr.toString()}`)
    }
    return {
      cert: readFileSync(join(dir, 'cert.pem'), 'utf8'),
      key: readFileSync(join(dir, 'key.pem'), 'utf8'),
    }
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
}

function startRelyingParty(): { origin: string; requests: RecordedRequest[]; stop: () => void } {
  const requests: RecordedRequest[] = []
  const server = Bun.serve({
    port: 0,
    hostname: 'localhost',
    tls: selfSignedLocalhostCertificate(),
    fetch(request) {
      const url = new URL(request.url)
      requests.push({ path: url.pathname, query: url.searchParams })
      return new Response(`<!doctype html><title>RP ${url.pathname}</title>`, {
        headers: { 'content-type': 'text/html' },
      })
    },
  })
  return { origin: `https://localhost:${server.port}`, requests, stop: () => server.stop(true) }
}

async function registerClient(rpOrigin: string): Promise<string> {
  const response = await fetch(`${uiOrigin}/realms/default/register`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({
      client_name: 'Front-channel logout RP',
      client_type: 'public',
      redirect_uris: [`${rpOrigin}/callback`],
      post_logout_redirect_uris: [`${rpOrigin}/logged-out`],
      frontchannel_logout_uri: `${rpOrigin}/frontchannel-logout`,
      frontchannel_logout_session_required: true,
      scope: 'openid',
    }),
  })
  const body = (await response.json()) as { client_id?: string }
  if (response.status !== 201 || !body.client_id) {
    throw new Error(`registration failed: ${response.status} ${JSON.stringify(body)}`)
  }
  return body.client_id
}

async function waitForRequest(
  requests: RecordedRequest[],
  path: string,
  timeoutMs = 15_000,
): Promise<RecordedRequest> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    const found = requests.find((request) => request.path === path)
    if (found) return found
    await Bun.sleep(50)
  }
  throw new Error(
    `the RP never received ${path}; received ${requests.map((r) => r.path).join(', ')}`,
  )
}

test('front-channel logout reaches the RP and the post-logout redirect under the enforced CSP', async () => {
  const rp = startRelyingParty()
  const view = await openWebView({ width: 1280, height: 1600 })
  try {
    if (typeof view.cdp !== 'function') {
      throw new Error('this spec needs the Chrome backend to ignore the RP self-signed certificate')
    }
    // CDP のセッションは最初の遷移で作られる。
    await view.navigate('about:blank')
    await view.cdp('Security.setIgnoreCertificateErrors', { ignore: true })
    const clientId = await registerClient(rp.origin)

    // クライアントセッションは認可コードの交換で sid と関連付く。フロントチャネルの対象にするため、
    // ブラウザーでログインと同意を終え、受け取ったコードを交換する。
    const verifier = randomBytes(32).toString('base64url')
    const authorize = new URLSearchParams({
      client_id: clientId,
      redirect_uri: `${rp.origin}/callback`,
      response_type: 'code',
      scope: 'openid',
      state: 'login',
      nonce: 'front-channel-nonce',
      code_challenge: createHash('sha256').update(verifier).digest('base64url'),
      code_challenge_method: 'S256',
    })
    await view.navigate(`${uiOrigin}/realms/default/authorize?${authorize}`)
    await loginFromCurrentPage(view)
    await waitForPage(view, 'consent')
    await clickButtonByAnyText(view, [
      consentPageDictionary.ja.allow,
      consentPageDictionary.en.allow,
    ])
    const callback = await waitForRequest(rp.requests, '/callback')
    const code = callback.query.get('code')
    expect(code).toBeTruthy()
    const token = await fetch(`${uiOrigin}/realms/default/token`, {
      method: 'POST',
      headers: { 'content-type': 'application/x-www-form-urlencoded' },
      body: new URLSearchParams({
        grant_type: 'authorization_code',
        code: code ?? '',
        redirect_uri: `${rp.origin}/callback`,
        client_id: clientId,
        code_verifier: verifier,
      }),
    })
    expect(token.status).toBe(200)

    const endSession = new URLSearchParams({
      client_id: clientId,
      post_logout_redirect_uri: `${rp.origin}/logged-out`,
      state: 'bye',
    })
    await view.navigate(`${uiOrigin}/realms/default/end_session?${endSession}`)

    await waitForUrl(view, /\/logged-out\?state=bye$/)
    const notified = await waitForRequest(rp.requests, '/frontchannel-logout')
    expect(notified.query.get('iss')).toBe(`${uiOrigin}/realms/default`)
    expect(notified.query.get('sid')).toBeTruthy()
    // 遷移は iframe の読み込みの後に起きる。戻り先より先に通知が届いていなければならない。
    const paths = rp.requests.map((request) => request.path)
    expect(paths.indexOf('/frontchannel-logout')).toBeLessThan(paths.indexOf('/logged-out'))
  } finally {
    view.close()
    rp.stop()
  }
}, 90_000)
