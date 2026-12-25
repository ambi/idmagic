import { accountSecurityDictionary } from '../../src/features/account/AccountSecurityPage.i18n'
import { totpPageDictionary } from '../../src/features/auth-flow/TotpPage.i18n'
import { createHash, createHmac } from 'node:crypto'
import { closeSync, openSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { createServer, type Server, type Socket } from 'node:net'
import { spawn, spawnSync, type Subprocess } from 'bun'
import { WebViewCallExpired, withCallDeadlines } from './webview-deadline'
import {
  liveProcesses,
  ownChromeProfiles,
  ownsChromeProcess,
  removeStaleChromeProfiles,
} from './chrome-profiles'
import { createWebViewProcessLease } from './webview-process-lease'
import { POLL_INTERVAL_MS } from './polling'
import { commonDictionary } from '../../src/lib/i18n/common.i18n'
import type { Locale } from '../../src/lib/i18n'

export { POLL_INTERVAL_MS } from './polling'

const here = dirname(fileURLToPath(import.meta.url))
const uiDir = resolve(here, '../..')
const goDir = resolve(here, '../../../backend')

// E2E は `mise run dev` (UI:5173 / API:8081) と衝突しない専用ポートを使い、常に
// 自前のサーバを起動する。dev が並走していても互いに影響しない。
const apiPort = 8082
const uiPort = 5174
export const uiOrigin = `http://localhost:${uiPort}`
export const apiHealth = `http://localhost:${apiPort}/health`
export const callbackPort = 3000

// 実行全体で 1 プロセスなので、この一式は全部の spec が共有する。書き換えると、
// 書き換えた spec より後ろの spec だけが別の値を見ることになる。凍結して禁じる。
export const demo = Object.freeze({
  // seedDemoClientID: external demo client は UUID 識別子を使う。
  clientId: '00000000-0000-4000-8000-000000000021',
  username: 'alice',
  password: 'demo-password-1234',
  email: 'alice@example.com',
  redirectUri: 'http://localhost:3000/callback',
  scope: 'openid profile email offline_access',
  // systemAdminUsername は制御面テナントに所属し system_admin を持つ投入済み利用者。
  // テナント管理だけを持つ demo.username と分けてあるので、システムコンソールへ入れるのは
  // こちらだけである (REQ-SYSTEM-020)。
  systemAdminUsername: 'root',
})

// /authorize は PKCE 必須 (routes_e2e_test.go と同条件)。本スモークは
// 認可コードの token 交換まではせず callback URL の code / iss を見るだけなので、
// 固定 verifier の S256 challenge を載せれば十分。
const verifier = 'idmagic-e2e-pkce-verifier-0123456789abcdefghij'
const codeChallenge = createHash('sha256').update(verifier).digest('base64url')

export function authorizePath(state: string): string {
  const params = new URLSearchParams({
    client_id: demo.clientId,
    redirect_uri: demo.redirectUri,
    response_type: 'code',
    scope: demo.scope,
    state,
    code_challenge: codeChallenge,
    code_challenge_method: 'S256',
  })
  return `/realms/default/authorize?${params.toString()}`
}

let goServer: Subprocess | undefined
let viteServer: Subprocess | undefined
let goBinary: string | undefined
let callback: ReturnType<typeof Bun.serve> | undefined
// entraRealmStub は、API サーバーが Entra のドメインの解除の前に問い合わせる Microsoft のレルム探索の代わりである。
// E2E から外部のサービスを呼ばないため、ENTRA_REALM_DISCOVERY_URL をここへ向ける。答えのないドメインには
// Unknown を返すので、解除は取り込んだ観測で判定される。
let entraRealmStub: ReturnType<typeof Bun.serve> | undefined
const entraRealmAnswers = new Map<string, { NameSpaceType: string; AuthURL?: string }>()

// answerEntraRealm は、レルム探索のスタブがドメインについて答える送り先を決める。null なら Unknown に戻す。
export function answerEntraRealm(
  domain: string,
  realm: { NameSpaceType: string; AuthURL?: string } | null,
): void {
  if (realm) entraRealmAnswers.set(domain.toLowerCase(), realm)
  else entraRealmAnswers.delete(domain.toLowerCase())
}

function startEntraRealmStub(): string {
  entraRealmStub ??= Bun.serve({
    port: 0,
    hostname: '127.0.0.1',
    fetch(request) {
      const login = new URL(request.url).searchParams.get('login') ?? ''
      const domain = login.slice(login.lastIndexOf('@') + 1).toLowerCase()
      return Response.json({
        Login: login,
        DomainName: domain,
        ...(entraRealmAnswers.get(domain) ?? {
          NameSpaceType: 'Unknown', // e2e-wording: data（Entra の応答の値）
        }),
      })
    },
  })
  return `http://127.0.0.1:${entraRealmStub.port}/getuserrealm.srf`
}
let mailSink: Server | undefined
let mailSinkPort = 0
const sentEmails: CapturedEmail[] = []

type CapturedEmail = {
  to: string
  raw: string
  text: string
}

// 起動待ちは HTTP 要求そのものが刻みになるため、画面のポーリングより粗くてよい。
const BOOT_POLL_INTERVAL_MS = 100

export async function isUp(url: string): Promise<boolean> {
  try {
    return (await fetch(url)).ok
  } catch {
    return false
  }
}

export async function waitForUp(url: string, timeoutMs = 120_000): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    if (await isUp(url)) {
      return
    }
    await Bun.sleep(BOOT_POLL_INTERVAL_MS)
  }
  throw new Error(`timeout waiting for ${url}`)
}

// Bun.WebView のバックエンドはプラットフォームで違う。macOS は WKWebView で画面サーバーへの
// 接続を要し、Linux と Windows はインストール済みの Chrome を CDP で駆動して画面サーバーを
// 要しない。成立の条件が違うので、起動方法も 1 つでは足りない。
type LaunchCandidate = {
  // name は失敗メッセージにそのまま出る。
  readonly name: string
  readonly backend?: Bun.WebView.Backend
}

// LAUNCH_CANDIDATES は試す順そのものである。sandbox を保った Chrome を最初に置く。
// macOS の既定の webkit バックエンドは、遷移に追い越された evaluate が返らず view が止まる
// (oven-sh/bun#43412)。この欠陥で実行あたり 0〜2 件が落ち、CI の Chrome とも挙動が揃わない。
// Chrome がないホストでだけ既定のバックエンドへ戻る。Linux では既定も Chrome である。
// --no-sandbox が効くのは、AppArmor が非特権の user namespace を拒む Linux (Ubuntu 23.10 以降の
// 既定、GitHub Actions の ubuntu-latest を含む) やコンテナーのように、それ以外では Chrome が
// 起動できないホストに限られる。argv は既定のフラグの後ろへ足され、重複したスイッチは後勝ち
// なので、--headless は残る。
const LAUNCH_CANDIDATES: readonly LaunchCandidate[] = [
  { name: 'the chrome backend', backend: 'chrome' },
  { name: 'the default backend' },
  {
    name: 'the chrome backend with --no-sandbox',
    backend: { type: 'chrome', argv: ['--no-sandbox', '--disable-dev-shm-usage'] },
  },
]

// テストの間で Chrome のプロセスは残し、Cookie と全オリジンの保存領域 (localStorage、
// IndexedDB、Service Worker など) だけを CDP で消す。消去は 20 ms 前後で終わる。
// 以前はテストごとにプロセスを閉じて起動し直し、終了を 1 秒待っていたので、50 回の view で
// 実行全体が 40 秒ほど延びていた。
//
// CDP が失敗するか応答しなければ、プロセスごと閉じる従来の方法へ戻る。closeAll は Chrome の
// pipe を同期的に閉じるが、子プロセスの終了は少し遅れて完了する。直後に作ると閉じた pipe を
// 再利用するため、次の view の生成を待たせる。GitHub Actions では 100 ms 待機だと終了前の
// Chrome が蓄積して OOM kill されたので、余裕を 1 秒にする。
const CHROME_STATE_RESET_BUDGET_MS = 2_000
const CHROME_PROCESS_SETTLE_MS = 1_000

async function clearChromeState(view: Bun.WebView): Promise<void> {
  await view.cdp('Storage.clearCookies')
  await view.cdp('Storage.clearDataForOrigin', { origin: '*', storageTypes: 'all' })
}

async function resetChrome(lastView: Bun.WebView): Promise<void> {
  const cleared = await Promise.race([
    clearChromeState(lastView).then(
      () => true,
      () => false,
    ),
    Bun.sleep(CHROME_STATE_RESET_BUDGET_MS).then(() => false),
  ])
  if (cleared) {
    lastView.close()
    return
  }
  Bun.WebView.closeAll()
  await Bun.sleep(CHROME_PROCESS_SETTLE_MS)
}

const chromeProcessLease = createWebViewProcessLease<Bun.WebView>(resetChrome)

// 採用した起動方法。detectWebViewSupport が一度だけ決める。undefined は未判定、null は
// どの候補でも描画できなかったことを表す。
let launch: LaunchCandidate | null | undefined

// 候補ごとの失敗理由。どれも成立しなかったときに、そのまま失敗メッセージへ運ぶ。
const launchFailures: string[] = []

// WEBVIEW_PROBE_TIMEOUT_MS は空白ページを描いて評価を返すまでの猶予。健全なホストでの
// 実測は 0.3 秒未満だが、GitHub Actions では Chrome の初回起動が 5 秒を超え、3 候補とも
// 時間切れになって全 spec が落ちた実行がある。起動の遅さを描画できないことと取り違えない
// よう、猶予を広く取る。届かない環境では候補ごとにこの時間を使うが、1 実行につき 1 回であり、
// spec ごとの 60〜90 秒のタイムアウトとは比べものにならない。
const WEBVIEW_PROBE_TIMEOUT_MS = 20_000

function webViewOptions(
  candidate: LaunchCandidate,
  viewport: { width: number; height: number },
): Bun.WebView.ConstructorOptions {
  return candidate.backend === undefined ? viewport : { ...viewport, backend: candidate.backend }
}

function failureReason(error: unknown): string {
  return error instanceof Error ? error.message : String(error)
}

// webViewUnavailable は候補ごとの失敗をそのまま並べる。原因を 1 つに決め打ちすると、
// 当たらないプラットフォームでは読んでも直せない案内になる。
function webViewUnavailable(): string {
  return [
    'Bun.WebView could not render a blank page. Every launch method failed:',
    ...launchFailures.map((failure) => `  - ${failure}`),
    'Bun.WebView uses WKWebView on macOS, and an installed headless Chrome over CDP elsewhere.',
    'On macOS the usual cause is an OS-level sandbox (Seatbelt) refusing the window server:',
    'run `mise run test-ui-e2e` outside the sandbox.',
    'On Linux the cause is Chrome: install Chrome or Chromium, or set BUN_CHROME_PATH when the',
    'executable lives outside the standard locations.',
    'Specs that only use fetch are unaffected.',
  ].join('\n')
}

// probeLaunch は 1 つの候補で空白ページを描いて評価を 1 つ返せるかを試す。成功なら
// undefined、失敗なら理由を返す。理由を捨てないことが目的である。捨てると、残るのは
// 「描画できなかった」という一文だけになり、Chrome の不在と起動の失敗が区別できない。
async function probeLaunch(candidate: LaunchCandidate): Promise<string | undefined> {
  let view: Bun.WebView
  try {
    view = new Bun.WebView(webViewOptions(candidate, { width: 200, height: 200 }))
  } catch (error) {
    // Chrome が見つからない場合など、コンストラクター自身が投げる。
    return `${candidate.name}: ${failureReason(error)}`
  }
  try {
    const drawn = (async () => {
      await view.navigate('about:blank')
      const answer = await view.evaluate('1 + 1')
      return answer === 2 ? undefined : `the blank page answered 1 + 1 with ${String(answer)}`
    })().catch(failureReason)
    const failure = await Promise.race([
      drawn,
      Bun.sleep(WEBVIEW_PROBE_TIMEOUT_MS).then(
        () => `no answer within ${WEBVIEW_PROBE_TIMEOUT_MS} ms`,
      ),
    ])
    return failure === undefined ? undefined : `${candidate.name}: ${failure}`
  } finally {
    try {
      view.close()
    } catch {
      // 描画できない環境では close 自体も失敗しうる。判定はもう出ている。
    }
  }
}

// detectWebViewSupport は WebView の能力そのものを試す。環境変数やプラットフォーム名で
// ホストを当てにいかないのは、どちらも「描画できるか」に答えないからである。コンテナーや
// WSL のような組み合わせは、名前からは読めない。描けるかどうかは描かせて確かめる。
export async function detectWebViewSupport(): Promise<boolean> {
  if (launch !== undefined) return launch !== null
  for (const candidate of LAUNCH_CANDIDATES) {
    const failure = await probeLaunch(candidate)
    if (failure === undefined) {
      launch = candidate
      // 先の候補を飛ばしたことは黙らない。黙ると、別のバックエンドで走った結果を
      // 意図したバックエンドの結果として読むことになる。
      if (launchFailures.length > 0) {
        console.error(
          `\nBun.WebView fell back to ${candidate.name}:\n${launchFailures.map((one) => `  - ${one}`).join('\n')}\n`,
        )
      }
      return true
    }
    launchFailures.push(failure)
  }
  launch = null
  console.error(`\n${webViewUnavailable()}\n`)
  return false
}

// サーバーの出力を捨てると、テストが止まったときに手掛かりが残らない。Vite の強制リロード、
// Go の panic、遅い要求はここにしか出ない。実行ごとのファイルへ流し、場所は期限切れの本文が
// 述べる。
export const apiLogPath = join(tmpdir(), `idmagic-e2e-api-${process.pid}.log`)
export const uiLogPath = join(tmpdir(), `idmagic-e2e-vite-${process.pid}.log`)
let apiLogFd: number | undefined
let uiLogFd: number | undefined

// ページ側の console は輪バッファーへ残し、期限切れのときだけ本文へ出す。常に流すと 34 本の
// テストの出力へ混ざって読めなくなる。
const PAGE_LOG_LIMIT = 30

function describeConsoleArg(arg: unknown): string {
  if (typeof arg === 'string') return arg
  try {
    return JSON.stringify(arg) ?? String(arg)
  } catch {
    return String(arg)
  }
}

function diagnosticContext(pageLog: readonly string[]): string {
  // 返らない呼び出しの原因はバックエンドで違うので、採った起動方法を必ず添える。
  const lines = [
    `webview: ${launch?.name ?? 'undetected'}`,
    `server logs: ${apiLogPath}, ${uiLogPath}`,
  ]
  if (pageLog.length === 0) {
    lines.push('page console: nothing was logged')
  } else {
    lines.push(`page console (last ${pageLog.length}):`, ...pageLog)
  }
  return lines.join('\n  ')
}

// CALL_BUDGETS は 1 回の呼び出しが応答を返すまでの猶予。待ちを短くするための値ではないので、
// 正常な呼び出しを落とさない大きさを採る。evaluate の実測は 1 回あたり数ミリ秒、click と type は
// Bun 側で要素が操作可能になるまで待つ。テスト自身の上限 60 秒より手前で落ちればよい。
const CALL_BUDGETS = {
  evaluate: 10_000,
  navigate: 20_000,
  click: 20_000,
  type: 20_000,
  press: 20_000,
} as const

// openWebView は WebView を開く唯一の入口。判定が採った起動方法で開き、描画できないと
// 分かっている環境では待たずにその場で失敗する。**待たせないことが目的である。** 待たせると
// 29 本の spec がそれぞれ固有のタイムアウトを報告し、原因を名乗らない失敗が被験コードの
// 回帰と見分けられなくなる。
//
// 返す WebView は期限付きである。返らない 1 回の呼び出しは、bun の「60 秒経った」ではなく
// どの呼び出しが返らなかったかとして落ちる。
export async function openWebView(options: {
  width: number
  height: number
}): Promise<Bun.WebView> {
  if (launch === null) throw new Error(webViewUnavailable())
  const backend = launch?.backend
  const usesChrome =
    backend === 'chrome' || (typeof backend === 'object' && backend.type === 'chrome')
  if (usesChrome) await chromeProcessLease.waitUntilReady()
  const pageLog: string[] = []
  const view = new Bun.WebView({
    ...(launch === undefined ? options : webViewOptions(launch, options)),
    console: (type: string, ...args: unknown[]) => {
      pageLog.push(`[${type}] ${args.map(describeConsoleArg).join(' ')}`.slice(0, 200))
      if (pageLog.length > PAGE_LOG_LIMIT) pageLog.shift()
    },
  })
  if (usesChrome) rememberOwnChromeProfiles()
  const bounded = withCallDeadlines(view, CALL_BUDGETS, () => diagnosticContext(pageLog))
  const opened = usesChrome ? chromeProcessLease.hold(bounded) : bounded
  pageLogs.set(opened, pageLog)
  return opened
}

// pageLogs は openWebView が返した WebView から、そのページの console の輪バッファーを引く。
// 待ちが期限で落ちたときに、その時点の画面と並べて出すために使う。
const pageLogs = new WeakMap<object, readonly string[]>()

// 待ちの失敗に添える本文の長さ。画面の種類とエラー表示を読み取れれば足りる。
const PAGE_TEXT_EXCERPT_LIMIT = 600

// describePageState は、待ちが期限で落ちた時点の画面を説明する。待っていた文言がなかった
// だけでは、条件の誤り、エラー画面、ログイン画面への遷移を見分けられないため、URL、ページの
// 種類、本文の抜粋、ページの console を並べる。画面の読み取り自体の失敗は説明に含めて返す。
async function describePageState(view: Bun.WebView): Promise<string> {
  const lines: string[] = []
  try {
    const state = (await view.evaluate(`({
      url: location.href,
      page: document.querySelector('meta[name="idmagic:page"]')?.getAttribute('content') ?? null,
      text: (document.body?.innerText ?? '').replace(/\\s+/g, ' ').trim(),
    })`)) as { url: string; page: string | null; text: string }
    lines.push(
      `url: ${state.url}`,
      `page: ${state.page ?? 'none'}`,
      `text: ${state.text.slice(0, PAGE_TEXT_EXCERPT_LIMIT)}`,
    )
  } catch (error) {
    lines.push(`page state unavailable: ${String(error)}`)
  }
  lines.push(diagnosticContext(pageLogs.get(view) ?? []))
  return lines.join('\n  ')
}

export async function startE2EEnvironment(): Promise<void> {
  // 専用ポートが既に応答するなら、前の実行の後始末が済んでいない。API と Vite は無条件に
  // spawn されるので、束縛に失敗しても waitForUp は古いサーバーに対して成功してしまう。
  // 古いコードに対してテストが通る形になるより、ここで止まる方がよい。
  for (const [name, url] of [
    ['API', apiHealth],
    ['Vite dev server', uiOrigin],
  ] as const) {
    if (await isUp(url)) {
      throw new Error(`${url} already answers; stop the previous E2E ${name} before running again`)
    }
  }

  if (!(await isUp(`http://localhost:${callbackPort}/health`))) {
    try {
      callback = Bun.serve({ port: callbackPort, fetch: () => new Response('received') })
    } catch {
      // 既存プロセスが redirect_uri の callback port を使っている場合は再利用する。
    }
  }

  await startMailSink()
  const entraRealmDiscoveryURL = startEntraRealmStub()
  apiLogFd = openSync(apiLogPath, 'a')
  uiLogFd = openSync(uiLogPath, 'a')
  goBinary = join(tmpdir(), `idmagic-e2e-${process.pid}`)
  const build = spawnSync(['go', 'build', '-o', goBinary, './cmd/idmagic'], { cwd: goDir })
  if (build.exitCode !== 0) {
    throw new Error(`go build failed: ${build.stderr?.toString() ?? ''}`)
  }
  goServer = spawn([goBinary], {
    cwd: goDir,
    env: {
      ...process.env,
      ADDR: `:${apiPort}`,
      ISSUER: uiOrigin,
      PERSISTENCE: 'memory',
      // マスター鍵は常にプロセスの外から渡す (REQ-DATAKEYS-011)。開発専用の鍵である。
      DATA_KEY_PROVIDER: 'static',
      DATA_MASTER_KEYSET_FILE: join(goDir, '..', 'infra', 'docker', 'data-master-keyset.dev.json'),
      EMAIL_SENDER: 'smtp',
      SMTP_HOST: '127.0.0.1',
      SMTP_PORT: String(mailSinkPort),
      SMTP_FROM: 'noreply@idmagic.test',
      SMTP_TLS: 'none',
      SMTP_TIMEOUT_SECONDS: '2',
      WEBAUTHN_RP_ID: 'localhost',
      WEBAUTHN_RP_ORIGINS: uiOrigin,
      WEBAUTHN_RP_DISPLAY_NAME: 'IdMagic E2E',
      SEED_PROFILE: 'test',
      SEED_ENVIRONMENT: 'test',
      // 全 spec が 1 つのサーバーを共有するので、25 本のテストのサインインが 1 分間に
      // 1 つのアドレスから集中する。既定の上限 (ログイン 20 回/分) はそこで働き、
      // 画面は「Too many requests.」を出す。上限そのものの正しさは Go のテストが持ち、
      // ブラウザー E2E が見ているのは配線であって速度制限ではない。
      RATE_LIMIT_LOGIN_MAX_REQUESTS: '1000',
      RATE_LIMIT_AUTHORIZE_MAX_REQUESTS: '1000',
      RATE_LIMIT_TOKEN_MAX_REQUESTS: '1000',
      RATE_LIMIT_PAR_MAX_REQUESTS: '1000',
      RATE_LIMIT_PASSWORD_RESET_MAX_REQUESTS: '1000',
      // E2E UI は開発既定の5173ではなく5174を使うため、first-party portal の
      // canonical callback を明示する。
      SEED_FIRST_PARTY_REDIRECT_URIS: `${uiOrigin}/realms/default/callback`,
      DEMO_USER_PASSWORD: 'demo-password-1234',
      DEMO_CLIENT_SECRET: 'demo-client-secret',
      ENTRA_REALM_DISCOVERY_URL: entraRealmDiscoveryURL,
    },
    stdout: apiLogFd,
    stderr: apiLogFd,
  })

  // `bun run dev` 越しではなく Vite を直に起動する。package script を挟むと停止時に殺すのが
  // 中間プロセスだけになり、Vite が孫として残る。次の実行は残ったサーバーに当たる。
  // E2E は別のポートを使い、開発サーバーと共存する。Vite は同じプロジェクトの別の開発サーバーを
  // 見つけると起動を拒むので、その検査を外す。
  viteServer = spawn(['bun', './node_modules/vite/bin/vite.js', '--bypass-lock'], {
    cwd: uiDir,
    env: {
      ...process.env,
      VITE_DEV_PORT: String(uiPort),
      VITE_API_TARGET: `http://localhost:${apiPort}`,
    },
    stdout: uiLogFd,
    stderr: uiLogFd,
  })

  await waitForUp(apiHealth)
  await waitForUp(uiOrigin)
}

// releaseChromeProfiles は Chrome を閉じ、その終了を待ってからプロファイルを消す。生きている
// Chrome のプロファイルは引数に名前が出るので消されない。待っても終わらなければ、次の実行の
// 開始時に回収される。
async function releaseChromeProfiles(): Promise<void> {
  rememberOwnChromeProfiles()
  Bun.WebView.closeAll()
  const deadline = Date.now() + CHROME_EXIT_BUDGET_MS
  while (Date.now() < deadline) {
    const processes = liveProcesses()
    if (processes === undefined || !ownsChromeProcess(processes)) break
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  for (const path of ownProfiles) rmSync(path, { recursive: true, force: true })
  ownProfiles.clear()
  removeStaleChromeProfiles(tmpdir())
}

// ownProfiles はこの実行の Chrome が使ったプロファイル。Chrome はテストの間に起動し直される
// ことがあり、終わった直後のプロファイルは猶予の内にあって removeStaleChromeProfiles では
// 消えない。view を開くたびに記録し、終了時に猶予を置かずに消す。
const ownProfiles = new Set<string>()

function rememberOwnChromeProfiles(): void {
  const processes = liveProcesses()
  if (processes === undefined) return
  for (const path of ownChromeProfiles(processes)) ownProfiles.add(path)
}

const CHROME_EXIT_BUDGET_MS = 5_000

// removeLeftoverChromeProfiles は、後始末が走らずに終わった前の実行のプロファイルを回収する。
export function removeLeftoverChromeProfiles(): void {
  removeStaleChromeProfiles(tmpdir())
}

export async function stopE2EEnvironment(): Promise<void> {
  const servers = [goServer, viteServer].filter(
    (server): server is Subprocess => server !== undefined,
  )
  for (const server of servers) server.kill(9)
  await Promise.all(servers.map((server) => server.exited))
  // ポートが空くまで待つ。終了した直後の一瞬はまだ束縛が残ることがあり、続けて起動する
  // 実行がその束縛を「前の実行の残り」として拒否する。
  const deadline = Date.now() + 5_000
  while (Date.now() < deadline && ((await isUp(apiHealth)) || (await isUp(uiOrigin)))) {
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  callback?.stop(true)
  mailSink?.close()
  entraRealmStub?.stop(true)
  entraRealmStub = undefined
  entraRealmAnswers.clear()
  // ログのファイルは消さない。失敗した実行の記録は、実行が終わった後に読むものである。
  // ビルドした実行ファイル (60 MB 前後) は記録ではないので消す。
  for (const fd of [apiLogFd, uiLogFd]) if (fd !== undefined) closeSync(fd)
  if (goBinary !== undefined) rmSync(goBinary, { force: true })
  goBinary = undefined
  await releaseChromeProfiles()
  apiLogFd = undefined
  uiLogFd = undefined
  goServer = undefined
  viteServer = undefined
  callback = undefined
  mailSink = undefined
  mailSinkPort = 0
  sentEmails.length = 0
}

async function startMailSink(): Promise<void> {
  if (mailSink) return
  mailSink = createServer((socket) => handleSMTPConnection(socket))
  await new Promise<void>((resolve, reject) => {
    mailSink?.once('error', reject)
    mailSink?.listen(0, '127.0.0.1', () => {
      mailSink?.off('error', reject)
      const addr = mailSink?.address()
      if (addr && typeof addr === 'object') {
        mailSinkPort = addr.port
        resolve()
        return
      }
      reject(new Error('mail sink did not expose a TCP port'))
    })
  })
}

function handleSMTPConnection(socket: Socket): void {
  let buffer = ''
  let inData = false
  let recipient = ''
  let dataLines: string[] = []

  const write = (line: string) => socket.write(`${line}\r\n`)
  write('220 idmagic-e2e-smtp ready')

  socket.on('data', (chunk) => {
    buffer += chunk.toString('utf8')
    while (buffer.includes('\n')) {
      const index = buffer.indexOf('\n')
      const rawLine = buffer.slice(0, index)
      buffer = buffer.slice(index + 1)
      const line = rawLine.replace(/\r$/, '')

      if (inData) {
        if (line === '.') {
          const raw = dataLines.join('\r\n')
          sentEmails.push({ to: recipient, raw, text: decodeSMTPText(raw) })
          dataLines = []
          inData = false
          write('250 ok')
          continue
        }
        dataLines.push(line)
        continue
      }

      const upper = line.toUpperCase()
      if (upper.startsWith('EHLO') || upper.startsWith('HELO')) {
        write('250-idmagic-e2e-smtp')
        write('250 HELP')
      } else if (upper.startsWith('MAIL FROM')) {
        write('250 ok')
      } else if (upper.startsWith('RCPT TO')) {
        recipient = extractSMTPAddress(line)
        write('250 ok')
      } else if (upper === 'DATA') {
        inData = true
        write('354 end data with <CR><LF>.<CR><LF>')
      } else if (upper === 'QUIT') {
        write('221 bye')
        socket.end()
      } else if (upper === 'NOOP') {
        write('250 ok')
      } else {
        write('250 ok')
      }
    }
  })
}

function extractSMTPAddress(line: string): string {
  const match = line.match(/<([^>]+)>/)
  return match?.[1] ?? ''
}

function decodeSMTPText(raw: string): string {
  const chunks = raw
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => /^[A-Za-z0-9+/=]+$/.test(line))
  if (chunks.length === 0) return raw
  try {
    return Buffer.from(chunks.join(''), 'base64').toString('utf8')
  } catch {
    return raw
  }
}

export async function waitForEmailURL(
  to: string,
  path: string,
  timeoutMs = 10_000,
): Promise<string> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    const found = [...sentEmails]
      .reverse()
      .find((email) => email.to === to && email.text.includes(path))
    if (found) {
      const match = found.text.match(/https?:\/\/\S+/)
      if (match) return match[0]
    }
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`timeout waiting for email url: to=${to} path=${path}`)
}

export function metaPage(view: Bun.WebView): Promise<unknown> {
  return view.evaluate(
    'document.querySelector(\'meta[name="idmagic:page"]\')?.getAttribute("content") ?? null',
  )
}

export async function waitForPage(
  view: Bun.WebView,
  kind: string,
  timeoutMs = 15_000,
): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    try {
      if ((await metaPage(view)) === kind) {
        return
      }
    } catch (error) {
      // 遷移中は evaluate が破棄済みの文書に当たって失敗しうる。これはリトライする。
      // 応答が返らなかったこと (WebViewCallExpired) は別である。飲めば、原因を調べずに
      // 再試行で隠したことになる。
      if (error instanceof WebViewCallExpired) throw error
    }
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  const body = await view.evaluate(`document.body.textContent?.slice(0, 500) ?? ''`).catch(() => '')
  throw new Error(`timeout waiting for page kind=${kind}, body=${body}, last url=${view.url}`)
}

export async function waitForUrl(
  view: Bun.WebView,
  pattern: RegExp,
  timeoutMs = 15_000,
): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    if (pattern.test(view.url)) {
      return
    }
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`timeout waiting for url ${pattern}, last=${view.url}`)
}

export async function waitForLocationPath(
  view: Bun.WebView,
  expected: string,
  timeoutMs = 15_000,
): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    if ((await view.evaluate('window.location.pathname')) === expected) {
      return
    }
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`timeout waiting for location.pathname=${expected}`)
}

// view.url は History API 経由の SPA 遷移 (pushState/replaceState) を反映しないため、
// router navigation による URL 同期 は window.location.href を直接ポーリングして検証する。
export async function waitForLocationHref(
  view: Bun.WebView,
  pattern: RegExp,
  timeoutMs = 15_000,
): Promise<string> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    const href = String(await view.evaluate('window.location.href'))
    if (pattern.test(href)) {
      return href
    }
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`timeout waiting for location.href matching ${pattern}`)
}

// 無効なボタンへの click() は何も起こさずに戻り、失敗は次の待機の時間切れとして別の場所に出る。
// 押せない状態で呼ばれたらその場で失敗させる。有効になるのを待つ操作には clickEnabledButtonByText を使う。
function buttonClickError(result: unknown, label: string): Error | undefined {
  if (result === 'clicked') return undefined
  if (result === 'disabled') {
    return new Error(`button is disabled: ${label}; wait with clickEnabledButtonByText`)
  }
  return new Error(`button not found: ${label}`)
}

// ボタンとリンクは名前の完全一致で選ぶ。部分一致では「Add」が「Add role」に、「Delete」が
// 一覧の行の削除ボタンに当たり、意図と違う要素を押しても気づけないためである。
// 名前は aria-label、なければ前後と連続の空白を詰めた表示文字列とする。
const elementNameScript = `(element) =>
  element.getAttribute('aria-label') ?? (element.textContent ?? '').replace(/\\s+/g, ' ').trim()`

export async function clickButtonByText(view: Bun.WebView, text: string): Promise<void> {
  const result = await view.evaluate(`(() => {
    const nameOf = ${elementNameScript}
    const target = [...document.querySelectorAll('button')]
      .find((b) => nameOf(b) === ${JSON.stringify(text)})
    if (!target) return 'missing'
    if (target.disabled) return 'disabled'
    target.click()
    return 'clicked'
  })()`)
  const error = buttonClickError(result, text)
  if (error) throw error
}

// selectDisplayLanguage はヘッダーの言語の切り替えを開き、指定した言語を選ぶ。切り替えの名前は
// 表示言語で替わるので、どちらの辞書の名前で始まるボタンでも受け付ける。
export async function selectDisplayLanguage(view: Bun.WebView, locale: Locale): Promise<void> {
  const labels = [
    commonDictionary.ja.languageSwitcherLabel,
    commonDictionary.en.languageSwitcherLabel,
  ]
  const opened = await view.evaluate(`(() => {
    const trigger = [...document.querySelectorAll('button[aria-haspopup="menu"]')]
      .find((button) => ${JSON.stringify(labels)}.some((label) => (button.getAttribute('aria-label') ?? '').startsWith(label)))
    if (!trigger) return false
    trigger.click()
    return true
  })()`)
  if (opened !== true) throw new Error('language switcher not found')
  const deadline = Date.now() + 10_000
  while (Date.now() < deadline) {
    const chosen = await view.evaluate(`(() => {
      const option = document.querySelector('[role="menuitemradio"][lang=${JSON.stringify(locale)}]')
      if (!option) return false
      option.click()
      return true
    })()`)
    if (chosen === true) return
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`language option not found: ${locale}`)
}

export async function clickEnabledButtonByText(
  view: Bun.WebView,
  text: string,
  timeoutMs = 10_000,
): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    const clicked = await view.evaluate(`(() => {
      const nameOf = ${elementNameScript}
      const target = [...document.querySelectorAll('button')]
        .find((button) => nameOf(button) === ${JSON.stringify(text)} && !button.disabled)
      if (!target) return false
      target.click()
      return true
    })()`)
    if (clicked === true) return
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`enabled button not found: ${text}\n  ${await describePageState(view)}`)
}

// i18n 対象の利用者向け操作は、サポート済み locale のいずれで描画されても同じ振る舞いを
// 検証する。文言の一致そのものではなく、操作可能なボタンがあることを確認する。
export async function clickButtonByAnyText(view: Bun.WebView, texts: string[]): Promise<void> {
  const result = await view.evaluate(`(() => {
    const nameOf = ${elementNameScript}
    const texts = ${JSON.stringify(texts)}
    const target = [...document.querySelectorAll('button')]
      .find((button) => texts.includes(nameOf(button)))
    if (!target) return 'missing'
    if (target.disabled) return 'disabled'
    target.click()
    return 'clicked'
  })()`)
  const error = buttonClickError(result, texts.join(' / '))
  if (error) throw error
}

export async function clickLinkByText(view: Bun.WebView, text: string): Promise<void> {
  const clicked = await view.evaluate(`(() => {
    const nameOf = ${elementNameScript}
    const target = [...document.querySelectorAll('a')]
      .find((link) => nameOf(link) === ${JSON.stringify(text)})
    if (!(target instanceof HTMLElement)) return false
    target.click()
    return true
  })()`)
  if (clicked !== true) {
    throw new Error(`link not found: ${text}`)
  }
}

// clickLinkByHrefSuffix は、href がその接尾辞で終わるリンクが描かれるまで待ってから押す。
// ページの種類が切り替わった直後は、一覧の取得や表示言語の切り替えでリンクがまだ無いことがある。
export async function clickLinkByHrefSuffix(
  view: Bun.WebView,
  suffix: string,
  timeoutMs = 10_000,
): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    const clicked = await view.evaluate(`(() => {
      const target = [...document.links]
        .find((link) => link.getAttribute('href')?.endsWith(${JSON.stringify(suffix)}))
      if (!target) return false
      target.click()
      return true
    })()`)
    if (clicked === true) return
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(
    `timeout waiting for a link ending with: ${suffix}\n  ${await describePageState(view)}`,
  )
}

export async function hasText(view: Bun.WebView, text: string): Promise<boolean> {
  return view.evaluate(
    `document.body.textContent?.includes(${JSON.stringify(text)}) ?? false`,
  ) as Promise<boolean>
}

export async function waitForText(
  view: Bun.WebView,
  text: string,
  timeoutMs = 10_000,
): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    if (await hasText(view, text)) {
      return
    }
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`timeout waiting for text: ${text}\n  ${await describePageState(view)}`)
}

export async function waitForInputValue(
  view: Bun.WebView,
  value: string,
  timeoutMs = 10_000,
): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    const found = await view.evaluate(`(() => [...document.querySelectorAll('input, textarea')]
      .some((input) => input.value === ${JSON.stringify(value)}))()`)
    if (found === true) return
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`timeout waiting for input value: ${value}`)
}

export async function setInputValue(
  view: Bun.WebView,
  selector: string,
  value: string,
  timeoutMs = 10_000,
): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    try {
      const changed = await view.evaluate(`(() => {
        const input = document.querySelector(${JSON.stringify(selector)})
        if (!(input instanceof HTMLInputElement || input instanceof HTMLTextAreaElement)) return false
        input.focus()
        const prototype = input instanceof HTMLInputElement
          ? HTMLInputElement.prototype
          : HTMLTextAreaElement.prototype
        const descriptor = Object.getOwnPropertyDescriptor(prototype, 'value')
        descriptor?.set?.call(input, ${JSON.stringify(value)})
        input.dispatchEvent(new InputEvent('input', {
          bubbles: true,
          inputType: 'insertReplacementText',
          data: ${JSON.stringify(value)},
        }))
        input.dispatchEvent(new Event('change', { bubbles: true }))
        return true
      })()`)
      if (changed === true) return
    } catch (error) {
      // クライアント側の画面遷移中は evaluate が破棄済みの文書に当たりうるため、描画完了まで再試行する。
      // 応答が返らなかったことは別であり、飲まずに投げる。
      if (error instanceof WebViewCallExpired) throw error
    }
    await Bun.sleep(POLL_INTERVAL_MS)
  }

  const body = await view.evaluate(`document.body.textContent?.slice(0, 500) ?? ''`).catch(() => '')
  throw new Error(`timeout waiting for input ${selector}, body=${body}, last url=${view.url}`)
}

// selectedOptionLabel は、共通の選択部品のトリガーが表示する選択中の項目名を返す。トリガーは
// 開閉の記号も持つので、値の表示部分だけを読む。
export async function selectedOptionLabel(view: Bun.WebView, selector: string): Promise<string> {
  return view.evaluate<string>(
    `document.querySelector(${JSON.stringify(`${selector} [data-slot="select-value"]`)})?.textContent?.trim() ?? ''`,
  )
}

export async function setSelectValue(
  view: Bun.WebView,
  selector: string,
  value: string,
): Promise<void> {
  await setSelectValueAt(view, selector, 0, value)
}

// setSelectValueAt は selector に複数マッチする場合に index 番目 (0 始まり) の
// select を対象にする。複数の select が並ぶ検索条件行 UI 向け。
export async function setSelectValueAt(
  view: Bun.WebView,
  selector: string,
  index: number,
  value: string,
): Promise<void> {
  await chooseSelectOption(view, selector, index, value, 'value')
}

export function selectOptionByLabel(
  view: Bun.WebView,
  selector: string,
  label: string,
): Promise<string> {
  return chooseSelectOption(view, selector, 0, label, 'label')
}

async function chooseSelectOption(
  view: Bun.WebView,
  selector: string,
  index: number,
  expected: string,
  match: 'label' | 'value',
): Promise<string> {
  const opened = await view.evaluate(`(() => {
    const trigger = document.querySelectorAll(${JSON.stringify(selector)})[${index}]
    if (!(trigger instanceof HTMLButtonElement) || trigger.disabled) return false
    trigger.click()
    return true
  })()`)
  if (!opened) {
    throw new Error(`select not found at index ${index}: ${selector}`)
  }
  const deadline = Date.now() + 10000
  while (Date.now() < deadline) {
    const selected = await view.evaluate<string | null>(`(() => {
      const trigger = document.querySelectorAll(${JSON.stringify(selector)})[${index}]
      const list = document.getElementById(trigger?.getAttribute('aria-controls') ?? '')
      const option = [...(list?.querySelectorAll('[role="option"][data-value]') ?? [])]
        .find((item) => ${match === 'label' ? 'item.textContent.trim()' : 'item.dataset.value'} === ${JSON.stringify(expected)})
      if (!(option instanceof HTMLElement)) return null
      option.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0 }))
      option.click()
      return option.dataset.value
    })()`)
    if (typeof selected === 'string') return selected
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`select option ${JSON.stringify(expected)} not found: ${selector}`)
}

// トリガーは Base UI の Select/DropdownMenu どちらも <button> を描画する。項目は Select が
// role="option" (ARIA listbox パターン)、DropdownMenu が role="menuitem" なので両方を対象にする。
export async function selectDropdownOption(
  view: Bun.WebView,
  triggerText: string,
  optionText: string,
): Promise<void> {
  const openDeadline = Date.now() + 10_000
  let opened = false
  while (Date.now() < openDeadline) {
    opened = Boolean(
      await view.evaluate(`(() => {
        const target = [...document.querySelectorAll('button')]
          .find((button) => (button.textContent ?? '').includes(${JSON.stringify(triggerText)}) && !button.disabled)
        if (!(target instanceof HTMLElement)) return false
        target.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0 }))
        target.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 }))
        target.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }))
        target.dispatchEvent(new MouseEvent('mouseup', { bubbles: true, button: 0 }))
        target.click()
        return true
      })()`),
    )
    if (opened) break
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  if (!opened) {
    throw new Error(`dropdown trigger not found: ${triggerText}`)
  }

  const deadline = Date.now() + 10_000
  while (Date.now() < deadline) {
    const selected = await view.evaluate(`(() => {
      const target = [...document.querySelectorAll('[role="option"], [role="menuitem"]')]
        .find((item) => (item.textContent ?? '').includes(${JSON.stringify(optionText)}))
      if (!(target instanceof HTMLElement)) return false
      target.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0 }))
      target.click()
      return true
    })()`)
    if (selected === true) return
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  const available =
    await view.evaluate(`(() => [...document.querySelectorAll('[role="option"], [role="menuitem"]')]
    .map((item) => item.textContent?.trim() ?? '')
    .filter(Boolean)
    .join(' | '))()`)
  throw new Error(`dropdown option not found: ${optionText}; available=${available}`)
}

// chooseSearchOption はサーバー検索の選択部品（role="combobox" の入力欄）に検索語を入れ、
// 候補から optionText を含む項目を選ぶ。入力欄は名前の完全一致で選び、候補はテストデータ
// （利用者名やメールアドレス）を含む表示なので部分一致で選ぶ。
export async function chooseSearchOption(
  view: Bun.WebView,
  inputName: string,
  query: string,
  optionText: string,
): Promise<void> {
  const deadline = Date.now() + 10_000
  let typed = false
  while (Date.now() < deadline && !typed) {
    typed = Boolean(
      await view.evaluate(`(() => {
        const input = [...document.querySelectorAll('input[role="combobox"]')]
          .find((node) => [node.getAttribute('aria-label'), '#' + node.id].includes(${JSON.stringify(inputName)}))
        if (!(input instanceof HTMLInputElement) || input.disabled) return false
        input.focus()
        input.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 }))
        Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set?.call(input, ${JSON.stringify(query)})
        input.dispatchEvent(new InputEvent('input', { bubbles: true, inputType: 'insertText', data: ${JSON.stringify(query)} }))
        return true
      })()`),
    )
    if (!typed) await Bun.sleep(POLL_INTERVAL_MS)
  }
  if (!typed)
    throw new Error(`search input not found: ${inputName}\n  ${await describePageState(view)}`)
  while (Date.now() < deadline) {
    // 直前に選んだ別の入力欄の候補は、閉じるまで DOM に残る。この入力欄が開いた一覧の中だけを探す。
    const selected = await view.evaluate(`(() => {
      const input = [...document.querySelectorAll('input[role="combobox"]')]
        .find((node) => [node.getAttribute('aria-label'), '#' + node.id].includes(${JSON.stringify(inputName)}))
      const list = document.getElementById(input?.getAttribute('aria-controls') ?? '')
      const target = [...(list?.querySelectorAll('[role="option"]') ?? [])]
        .find((item) => (item.textContent ?? '').includes(${JSON.stringify(optionText)}))
      if (!(target instanceof HTMLElement)) return false
      target.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0 }))
      target.click()
      return true
    })()`)
    if (selected === true) return
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`search option not found: ${optionText}\n  ${await describePageState(view)}`)
}

export async function clickMenuItemByText(view: Bun.WebView, text: string): Promise<void> {
  const deadline = Date.now() + 10_000
  while (Date.now() < deadline) {
    const clicked = await view.evaluate(`(() => {
      const target = [...document.querySelectorAll('[role="menuitem"]')]
        .find((item) => (item.textContent ?? '').includes(${JSON.stringify(text)}))
      if (!(target instanceof HTMLElement)) return false
      target.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0 }))
      target.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 }))
      target.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }))
      target.dispatchEvent(new MouseEvent('mouseup', { bubbles: true, button: 0 }))
      target.click()
      return true
    })()`)
    if (clicked === true) return
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`menu item not found: ${text}`)
}

export async function clickSummaryByText(view: Bun.WebView, text: string): Promise<void> {
  const clicked = await view.evaluate(`(() => {
    const target = [...document.querySelectorAll('summary')]
      .find((summary) => (summary.textContent ?? '').includes(${JSON.stringify(text)}))
    if (!(target instanceof HTMLElement)) return false
    target.click()
    return true
  })()`)
  if (clicked !== true) {
    throw new Error(`summary not found: ${text}`)
  }
}

export async function setCheckboxValue(
  view: Bun.WebView,
  selector: string,
  checked: boolean,
): Promise<void> {
  const changed = await view.evaluate(`(() => {
    const input = document.querySelector(${JSON.stringify(selector)})
    if (!(input instanceof HTMLInputElement) || input.type !== 'checkbox') return false
    input.checked = ${checked ? 'true' : 'false'}
    input.dispatchEvent(new Event('input', { bubbles: true }))
    input.dispatchEvent(new Event('change', { bubbles: true }))
    return true
  })()`)
  if (changed !== true) {
    throw new Error(`checkbox not found: ${selector}`)
  }
}

// 描画を待たずに querySelector(...).click() すると、要素がまだないときに null の click として
// 失敗し、どの要素だったかを名乗らない。出現を待って押し、見つからなければセレクターを示す。
export async function clickSelector(
  view: Bun.WebView,
  selector: string,
  timeoutMs = 10_000,
): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    const clicked = await view.evaluate(`(() => {
      const target = document.querySelector(${JSON.stringify(selector)})
      if (!(target instanceof HTMLElement)) return false
      target.click()
      return true
    })()`)
    if (clicked === true) return
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`element not found: ${selector}, last url=${view.url}`)
}

export async function clickElementByAriaLabel(view: Bun.WebView, label: string): Promise<void> {
  const clicked = await view.evaluate(`(() => {
    const target = document.querySelector(${JSON.stringify(`[aria-label="${label}"]`)})
    if (!(target instanceof HTMLElement)) return false
    target.click()
    return true
  })()`)
  if (clicked !== true) {
    throw new Error(`element not found by aria-label: ${label}`)
  }
}

export async function clickNavLinkByText(
  view: Bun.WebView,
  navLabel: string,
  text: string,
): Promise<void> {
  const clicked = await view.evaluate(`(() => {
    const nav = document.querySelector(${JSON.stringify(`nav[aria-label="${navLabel}"]`)})
    if (!nav) return false
    const target = [...nav.querySelectorAll('a')]
      .find((a) => (a.textContent ?? '').trim() === ${JSON.stringify(text)})
    if (!target) return false
    target.click()
    return true
  })()`)
  if (clicked !== true) {
    throw new Error(`nav link not found: ${navLabel} / ${text}`)
  }
}

export async function clickNavLinkByAnyText(
  view: Bun.WebView,
  navLabels: string[],
  texts: string[],
): Promise<void> {
  const clicked = await view.evaluate(`(() => {
    const navLabels = ${JSON.stringify(navLabels)}
    const texts = ${JSON.stringify(texts)}
    const nav = [...document.querySelectorAll('nav')]
      .find((candidate) => navLabels.includes(candidate.getAttribute('aria-label') ?? ''))
    if (!nav) return false
    const target = [...nav.querySelectorAll('a')]
      .find((link) => texts.includes((link.textContent ?? '').trim()))
    if (!target) return false
    target.click()
    return true
  })()`)
  if (clicked !== true) {
    throw new Error(`nav link not found: ${navLabels.join(' / ')} / ${texts.join(' / ')}`)
  }
}

export async function waitForAnyText(
  view: Bun.WebView,
  texts: string[],
  timeoutMs = 10_000,
): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    for (const candidate of texts) {
      if (await hasText(view, candidate)) return
    }
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`timeout waiting for text: ${texts.join(' / ')}`)
}

// username を渡せるのは、制御面のシナリオが system_admin を持つ別の投入済み利用者を
// 要するためである。投入した利用者はいずれも同じ user_password を共有する。
export async function loginFromCurrentPage(
  view: Bun.WebView,
  username: string = demo.username,
): Promise<void> {
  await waitForPage(view, 'login')
  await view.click('input[name="username"]')
  await view.type(username)
  await view.click('input[name="password"]')
  await view.type(demo.password)
  await view.click('button[type="submit"]')
}

export async function navigateAndLogin(
  view: Bun.WebView,
  path: string,
  expectedPage: string,
  username: string = demo.username,
): Promise<void> {
  await view.navigate(`${uiOrigin}${path}`)
  await loginFromCurrentPage(view, username)
  await waitForPage(view, expectedPage, 30_000)
}

// totpCode は RFC 6238 の 30 秒刻み、6 桁、SHA-1 のコードを secret から作る。
export function totpCode(secret: string, now = Date.now()): string {
  const counter = Math.floor(now / 1000 / 30)
  const key = decodeBase32(secret.replace(/\s+/g, ''))
  const message = Buffer.alloc(8)
  message.writeBigUInt64BE(BigInt(counter))
  const digest = createHmac('sha1', key).update(message).digest()
  const offset = digest[digest.length - 1] & 0x0f
  const binary =
    ((digest[offset] & 0x7f) << 24) |
    ((digest[offset + 1] & 0xff) << 16) |
    ((digest[offset + 2] & 0xff) << 8) |
    (digest[offset + 3] & 0xff)
  return String(binary % 1_000_000).padStart(6, '0')
}

function decodeBase32(value: string): Buffer {
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'
  let bits = ''
  for (const char of value.toUpperCase().replace(/=+$/, '')) {
    const index = alphabet.indexOf(char)
    if (index < 0) continue
    bits += index.toString(2).padStart(5, '0')
  }
  const bytes: number[] = []
  for (let i = 0; i + 8 <= bits.length; i += 8) {
    bytes.push(Number.parseInt(bits.slice(i, i + 8), 2))
  }
  return Buffer.from(bytes)
}

// systemAdminTotpSecret は、システム管理者が最初のシステムコンソールの spec で登録した TOTP の
// secret である。実行全体でサーバーは一つなので、登録は一度だけ行い、以降の spec はこの値でコードを作る。
let systemAdminTotpSecret: string | undefined

// navigateAndLoginAsSystemAdmin は、システム管理者として MFA で認証してシステムコンソールの path を開く。
// 制御面の操作は MFA で成立した認証を求める (REQ-SYSTEM-033)。TOTP がまだなければアカウントの
// セキュリティで登録し、パスワードの後に求められる TOTP、または MFA を求める再認可に答える。
export async function navigateAndLoginAsSystemAdmin(
  view: Bun.WebView,
  path: string,
  expectedPage: string,
): Promise<void> {
  if (systemAdminTotpSecret === undefined) {
    await navigateAndLogin(view, '/account/security', 'account-security', demo.systemAdminUsername)
    await clickButtonByText(view, accountSecurityDictionary.en.setUpTotp)
    await waitForText(view, accountSecurityDictionary.en.setupKey)
    const secret = String(
      await view.evaluate('document.querySelector("#totp-secret")?.value ?? ""'),
    )
    if (secret === '') throw new Error('the TOTP enrollment showed no setup key')
    await setInputValue(view, '#totp-code', totpCode(secret))
    await clickButtonByText(view, accountSecurityDictionary.en.completeEnrollment)
    await waitForText(view, accountSecurityDictionary.en.totpEnrolled)
    systemAdminTotpSecret = secret
  }
  const secret = systemAdminTotpSecret
  await view.navigate(`${uiOrigin}${path}`)
  const deadline = Date.now() + 30_000
  while (Date.now() < deadline) {
    let page: unknown
    try {
      page = await metaPage(view)
    } catch {
      // 遷移中は evaluate が破棄済みの文書に当たって失敗しうる。これはリトライする。
    }
    if (page === expectedPage) return
    if (page === 'login') {
      await loginFromCurrentPage(view, demo.systemAdminUsername)
      await waitForPageToLeave(view, 'login')
    } else if (page === 'totp') {
      await setInputValue(view, '#code', totpCode(secret))
      await clickEnabledButtonByText(view, totpPageDictionary.en.verifyCode)
      await waitForPageToLeave(view, 'totp')
    } else {
      await Bun.sleep(POLL_INTERVAL_MS)
    }
  }
  throw new Error(`timeout waiting for page kind=${expectedPage} as the system administrator`)
}

async function waitForPageToLeave(view: Bun.WebView, kind: string): Promise<void> {
  const deadline = Date.now() + 15_000
  while (Date.now() < deadline) {
    try {
      if ((await metaPage(view)) !== kind) return
    } catch {
      return
    }
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`timeout leaving page kind=${kind}`)
}

// registerMicrosoft365InPage は、ページの中で評価して Microsoft Entra ID のアプリを登録し、その ID を返す式を
// 作る。`api` と `account` を宣言した非同期の関数の中に埋め込む。Entra の連携はアプリが所有するので、
// ドメインを構成する spec はまずアプリを登録する。登録は割り当てを求めないので、続けて管理者自身を割り当てる。
export function registerMicrosoft365InPage(entraTenantID: string): string {
  return `await (async () => {
    const id = (await api.registerMicrosoft365Application(account.csrf_token, ${JSON.stringify(entraTenantID)})).application_id
    await api.assignApplication(account.csrf_token, id, { subject_type: 'user', subject_id: account.id })
    return id
  })()`
}

// removeEntraFederationInPage は、ページの中で評価する後始末の文である。`api` と `account` を宣言した
// 非同期の関数の中に埋め込む。Microsoft Entra ID のアプリごとに、構成したドメインへ Managed への切り戻しの
// 観測を取り込んでから解除し、ドメインがなくなったアプリを削除する。レルム探索のスタブは答えのないドメインに
// Unknown を返すので、解除はこの観測で判定される。スタブへ答えを与えた spec は、後始末の前に
// answerEntraRealm で戻す。
export const removeEntraFederationInPage = `
  const entraApplications = (await api.listWsFedRelyingParties())
    .filter(rp => rp.entra_profile && rp.application_id)
  for (const rp of entraApplications) {
    for (const configured of rp.entra_profile.domains) {
      await api.recordEntraFederationObservation(account.csrf_token, rp.application_id, configured.domain, {
        format: 'idmagic.entra-federation-observation.v1',
        entra_tenant_id: rp.entra_profile.entra_tenant_id,
        domain: configured.domain,
        authentication_type: 'Managed', // e2e-wording: data（Entra の応答の値）
        retrieved_at: new Date().toISOString(),
        federation_configurations: [],
      })
      await api.removeEntraFederationDomain(account.csrf_token, rp.application_id, configured.domain)
    }
    await api.deleteAdminApplication(account.csrf_token, rp.application_id)
  }
`
