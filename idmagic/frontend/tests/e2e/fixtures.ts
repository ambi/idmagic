// ブラウザー E2E の土台。実際の API に加えて Vite の開発サーバーを起動し、Bun.WebView を開く。
// 画面の操作と API の起動は、ブラウザーなしのシナリオと ../support を共有する。
import { closeSync, openSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { spawn, type Subprocess } from 'bun'
import { attachPageDiagnostics, navigateAndLogin, waitForPage } from '../support/actions'
import { POLL_INTERVAL_MS } from '../support/polling'
import {
  apiLogPath,
  healthURL,
  isUp,
  startAPIStack,
  stopAPIStack,
  uiOrigin,
  uiPort,
  waitForUp,
} from '../support/stack'
import {
  liveProcesses,
  ownChromeProfiles,
  ownsChromeProcess,
  removeStaleChromeProfiles,
} from './chrome-profiles'
import { withCallDeadlines } from './webview-deadline'
import { createWebViewProcessLease } from './webview-process-lease'

export * from '../support/actions'
export { POLL_INTERVAL_MS } from '../support/polling'
export { authorizePath, demo, uiOrigin } from '../support/stack'

const uiDir = resolve(import.meta.dirname, '../..')

const apiPort = 8082
const apiHealth = healthURL(apiPort)
const callbackPort = 3000

let viteServer: Subprocess | undefined
let callback: ReturnType<typeof Bun.serve> | undefined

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

// テストの間で Chrome のプロセスは残し、Cookie と画面のオリジンの保存領域 (localStorage、
// IndexedDB、Service Worker など) だけを CDP で消す。消去は 20 ms 前後で終わる。
// Chrome は `origin: '*'` を拒むので、保存領域を使うオリジンを名指す。
//
// CDP が失敗するか応答しなければ、プロセスごと閉じる方法へ戻る。closeAll は Chrome の
// pipe を同期的に閉じるが、子プロセスの終了は少し遅れて完了する。直後に作ると閉じた pipe を
// 再利用するため、次の view の生成を待たせる。GitHub Actions では 100 ms 待機だと終了前の
// Chrome が蓄積して OOM kill されたので、余裕を 1 秒にする。
// 黙って戻ると、テストごとに 1 秒延びたことに誰も気付かないので、理由を標準エラーへ出す。
const CHROME_STATE_RESET_BUDGET_MS = 2_000
const CHROME_PROCESS_SETTLE_MS = 1_000

async function clearChromeState(view: Bun.WebView): Promise<void> {
  await view.cdp('Storage.clearCookies')
  await view.cdp('Storage.clearDataForOrigin', { origin: uiOrigin, storageTypes: 'all' })
}

async function resetChrome(lastView: Bun.WebView): Promise<void> {
  const failure = await Promise.race([
    clearChromeState(lastView).then(() => undefined, failureReason),
    Bun.sleep(CHROME_STATE_RESET_BUDGET_MS).then(
      () => `no answer within ${CHROME_STATE_RESET_BUDGET_MS} ms`,
    ),
  ])
  if (failure === undefined) {
    lastView.close()
    return
  }
  console.error(`Chrome state was not cleared, restarting Chrome: ${failure}`)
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

// Vite の強制リロードはここにしか出ない。API のログと同じく、場所は期限切れの本文が述べる。
const uiLogPath = join(tmpdir(), `idmagic-e2e-vite-${process.pid}.log`)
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
// spec がそれぞれ固有のタイムアウトを報告し、原因を名乗らない失敗が被験コードの
// 回帰と見分けられなくなる。
//
// 返す WebView は期限付きである。返らない 1 回の呼び出しは、bun の「60 秒経った」ではなく
// どの呼び出しが返らなかったかとして落ちる。
export async function openWebView(options: {
  width: number
  height: number
}): Promise<Bun.WebView> {
  if (launch === null) throw new Error(webViewUnavailable())
  // Chrome は Cookie を共有するので、ログイン済みの画面が開いたままだと、新しい画面もログイン済みになる。
  releaseSignedInView()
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
  attachPageDiagnostics(opened, () => diagnosticContext(pageLog))
  return opened
}

// signedIn は、同じ利用者のテストが続けて使う、ログイン済みの画面である。
let signedIn: Bun.WebView | undefined

function releaseSignedInView(): void {
  signedIn?.close()
  signedIn = undefined
}

// withSignedInView は、demo の利用者でログインした画面で path を開いて body を実行する。前のテストから
// 引き継ぐのはログインの Cookie だけで、保存領域は消してから開き直す。失敗したテストの画面は使い捨てにする。
// ログイン、ログアウト、セッションそのものを確かめるテストでは使わず、openWebView で新しく開く。
export async function withSignedInView(
  target: { width: number; height: number; path: string; page: string },
  body: (view: Bun.WebView) => Promise<void>,
): Promise<void> {
  const { width, height, path, page } = target
  try {
    if (signedIn) {
      await signedIn.resize(width, height)
      await signedIn.evaluate('(localStorage.clear(), sessionStorage.clear())')
      // 前のテストが同じ画面で終わっていても、古い画面を読み込みの完了と取り違えない。
      await signedIn.navigate('about:blank')
      await signedIn.navigate(`${uiOrigin}${path}`)
      await waitForPage(signedIn, page, 30_000)
    } else {
      signedIn = await openWebView({ width, height })
      await navigateAndLogin(signedIn, path, page)
    }
    await body(signedIn)
  } catch (error) {
    releaseSignedInView()
    throw error
  }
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

  uiLogFd = openSync(uiLogPath, 'a')
  await startAPIStack(apiPort)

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
  viteServer?.kill(9)
  await viteServer?.exited
  await stopAPIStack()
  // ポートが空くまで待つ。終了した直後の一瞬はまだ束縛が残ることがあり、続けて起動する
  // 実行がその束縛を「前の実行の残り」として拒否する。
  const deadline = Date.now() + 5_000
  while (Date.now() < deadline && ((await isUp(apiHealth)) || (await isUp(uiOrigin)))) {
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  callback?.stop(true)
  if (uiLogFd !== undefined) closeSync(uiLogFd)
  await releaseChromeProfiles()
  uiLogFd = undefined
  viteServer = undefined
  callback = undefined
}
