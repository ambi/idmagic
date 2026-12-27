// 画面のテストが使う実際の Go の API と PostgreSQL、その外側にある相手（SMTP の受信先、Entra のレルム探索）を
// 起動して止める。ブラウザーを使う E2E と、ブラウザーなしのシナリオが同じ起動を共有する。
import { createHash } from 'node:crypto'
import { closeSync, openSync, rmSync } from 'node:fs'
import { createServer, type Server, type Socket } from 'node:net'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { spawn, spawnSync, type Subprocess } from 'bun'
import { POLL_INTERVAL_MS } from './polling'

const goDir = resolve(import.meta.dirname, '../../..')

// ブラウザーなしのシナリオは、画面のために fetch を差し替える。起動の確認は画面の通信ではないので、
// 差し替えの前の実装を使う。
const platformFetch = globalThis.fetch

// uiOrigin は画面のオリジンであり、API の ISSUER でもある。E2E では Vite がここで待ち受け、
// ブラウザーなしのシナリオでは、模擬の画面がこのオリジンに居るものとして API へ直接送る。
// `mise run dev` (5173) とは別のポートにする。
export const uiPort = 5174
export const uiOrigin = `http://localhost:${uiPort}`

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
let goBinary: string | undefined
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
    return (await platformFetch(url)).ok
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

// サーバーの出力を捨てると、テストが止まったときに手掛かりが残らない。Go の panic と遅い要求は
// ここにしか出ない。実行ごとのファイルへ流し、場所は待ちの失敗の本文が述べる。
export const apiLogPath = join(tmpdir(), `idmagic-e2e-api-${process.pid}.log`)
let apiLogFd: number | undefined
let database: Subprocess | undefined

export const healthURL = (apiPort: number) => `http://localhost:${apiPort}/health`

// startAPIStack は PostgreSQL を起動し、API をビルドして、初期データを入れて apiPort で起動する。応答を待つのは呼び出し側である。
export async function startAPIStack(apiPort: number): Promise<void> {
  await startMailSink()
  const entraRealmDiscoveryURL = startEntraRealmStub()
  apiLogFd = openSync(apiLogPath, 'a')
  goBinary = join(tmpdir(), `idmagic-e2e-${process.pid}`)
  const build = spawnSync(['go', 'build', '-o', goBinary, './cmd/idmagic'], { cwd: goDir })
  if (build.exitCode !== 0) {
    throw new Error(`go build failed: ${build.stderr?.toString() ?? ''}`)
  }
  const databaseURL = await startDatabase()
  goServer = spawn([goBinary], {
    cwd: goDir,
    env: {
      ...process.env,
      ADDR: `:${apiPort}`,
      ISSUER: uiOrigin,
      PERSISTENCE: 'postgres',
      DATABASE_URL: databaseURL,
      KEY_PROVIDER: 'local',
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
}

export async function stopAPIStack(): Promise<void> {
  goServer?.kill(9)
  await goServer?.exited
  // PostgreSQL は、SIGTERM を受けると止まり、データのディレクトリも消す。
  database?.kill('SIGTERM')
  await database?.exited
  database = undefined
  mailSink?.close()
  entraRealmStub?.stop(true)
  entraRealmStub = undefined
  entraRealmAnswers.clear()
  // ログのファイルは消さない。失敗した実行の記録は、実行が終わった後に読むものである。
  // ビルドした実行ファイル (60 MB 前後) は記録ではないので消す。
  if (apiLogFd !== undefined) closeSync(apiLogFd)
  if (goBinary !== undefined) rmSync(goBinary, { force: true })
  goBinary = undefined
  apiLogFd = undefined
  goServer = undefined
  mailSink = undefined
  mailSinkPort = 0
  sentEmails.length = 0
}

// startDatabase は、スキーマだけを入れた PostgreSQL を空いているポートで起動し、接続先を返す。
async function startDatabase(): Promise<string> {
  const binary = `${goBinary}-dev-infra`
  const readyFile = `${goBinary}-dev-infra.json`
  const build = spawnSync(['go', 'build', '-o', binary, './cmd/idmagic-dev-infra'], { cwd: goDir })
  if (build.exitCode !== 0) {
    throw new Error(`go build failed: ${build.stderr?.toString() ?? ''}`)
  }
  const server = spawn([binary, '-postgres-port', '0', '-ready-file', readyFile], {
    cwd: resolve(goDir, '..'),
    stdout: apiLogFd,
    stderr: apiLogFd,
  })
  database = server
  try {
    // 初めて動かす環境では PostgreSQL の取得から始まるので、期限は長く取る。
    const deadline = Date.now() + 120_000
    while (!(await Bun.file(readyFile).exists())) {
      if (server.exitCode !== null || Date.now() > deadline) {
        throw new Error(`PostgreSQL did not start; see ${apiLogPath}`)
      }
      await Bun.sleep(BOOT_POLL_INTERVAL_MS)
    }
    return (await Bun.file(readyFile).json()).database_url
  } finally {
    rmSync(binary, { force: true })
  }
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
