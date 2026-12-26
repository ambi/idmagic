// 管理の構成の MCP Gateway を、実際の実行ファイルと PostgreSQL で起動する。
// IdMagic は起動せず、ログインに使う IdP と、登録する MCP サーバーだけをこのプロセスが演じる。
import { generateKeyPairSync, sign } from 'node:crypto'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import type { Subprocess } from 'bun'

const root = resolve(import.meta.dirname, '../../../..')
const startupTimeout = 120_000

export type Gateway = {
  /** 管理画面の URL である。 */
  admin: string
  /** ツールを二つ返す MCP サーバーの URL である。 */
  mcpServer: string
  stop: () => Promise<void>
}

export async function startGateway(): Promise<Gateway> {
  const dir = mkdtempSync(join(tmpdir(), 'mcp-gateway-ui-e2e-'))
  const processes: Subprocess[] = []
  const partner = startPartner()
  const stop = async () => {
    // 組み込み PostgreSQL は、起動した idmagic-dev-infra が終わるときに止める。
    for (const process of processes.toReversed()) {
      process.kill()
      await process.exited
    }
    await partner.server.stop(true)
    rmSync(dir, { recursive: true, force: true })
  }
  try {
    const build = Bun.spawnSync(
      [
        'go',
        'build',
        '-o',
        `${dir}/`,
        './idmagic/cmd/idmagic-dev-infra',
        './mcpgateway/cmd/idmagic-mcp-gateway',
      ],
      { cwd: root },
    )
    if (build.exitCode !== 0) throw new Error(`go build failed: ${build.stderr}`)

    const schemas = [
      'mcpgateway/internal/upstreamoauth/selfhost/schema.sql',
      'mcpgateway/internal/upstreamoauth/selfhost/connectors.sql',
      'mcpgateway/schema.sql',
    ].map((path) => Bun.file(join(root, path)).text())
    await Bun.write(join(dir, 'schema.sql'), (await Promise.all(schemas)).join('\n'))
    const ready = join(dir, 'ready.json')
    const infra = Bun.spawn(
      [
        join(dir, 'idmagic-dev-infra'),
        ...['--postgres-port', '0', '--schema', join(dir, 'schema.sql'), '--ready-file', ready],
      ],
      { cwd: root, stdout: 'ignore', stderr: 'inherit' },
    )
    processes.push(infra)
    await waitUntil('the gateway database', infra, () => Bun.file(ready).exists())

    const port = freePort()
    const publicURL = `http://localhost:${port}`
    await Bun.write(join(dir, 'database-url'), (await Bun.file(ready).json()).database_url)
    await Bun.write(join(dir, 'client-secret'), 'e2e-client-secret')
    await Bun.write(
      join(dir, 'gateway.yaml'),
      `listen: 127.0.0.1:${port}
management:
  public_url: ${publicURL}
  database_url_file: ${dir}/database-url
  keyset_file: ${root}/infra/docker/data-master-keyset.dev.json
  tenants:
    - name: acme
      idmagic:
        realm_url: ${partner.issuer}
        client_id: ${clientID}
        client_secret_file: ${dir}/client-secret
      private_networks: [127.0.0.0/8]
      login:
        client_id: ${clientID}
        client_secret_file: ${dir}/client-secret
        admin_claim: roles
        admin_values: [gateway-admin]
`,
    )
    const gateway = Bun.spawn(
      [join(dir, 'idmagic-mcp-gateway'), '--config', join(dir, 'gateway.yaml')],
      { stdout: 'ignore', stderr: 'inherit' },
    )
    processes.push(gateway)
    const admin = `${publicURL}/t/acme/admin`
    await waitUntil('the gateway', gateway, () =>
      fetch(admin, { redirect: 'manual' }).then(
        () => true,
        () => false,
      ),
    )
    return { admin, mcpServer: partner.mcpServer, stop }
  } catch (error) {
    await stop()
    throw error
  }
}

const clientID = 'gateway-screen'

/** startPartner は、確認なしで管理者をログインさせる IdP と、認証を求めない MCP サーバーを演じる。 */
function startPartner() {
  const { publicKey, privateKey } = generateKeyPairSync('rsa', { modulusLength: 2048 })
  const encode = (value: object) => Buffer.from(JSON.stringify(value)).toString('base64url')
  const idToken = (nonce: string) => {
    const signed = `${encode({ alg: 'RS256', typ: 'JWT', kid: 'key' })}.${encode({
      iss: issuer,
      aud: clientID,
      sub: 'admin-1',
      nonce,
      exp: Math.floor(Date.now() / 1000) + 3600,
      token_use: 'id_token',
      roles: ['gateway-admin'],
    })}`
    return `${signed}.${sign('sha256', Buffer.from(signed), privateKey).toString('base64url')}`
  }
  const server: Bun.Server<undefined> = Bun.serve({
    hostname: '127.0.0.1',
    port: 0,
    routes: {
      '/realms/acme/.well-known/openid-configuration': () =>
        Response.json({ issuer, jwks_uri: `${issuer}/jwks` }),
      '/realms/acme/jwks': () =>
        Response.json({
          keys: [{ ...publicKey.export({ format: 'jwk' }), kid: 'key', use: 'sig', alg: 'RS256' }],
        }),
      '/realms/acme/authorize': (request) => {
        const query = new URL(request.url).searchParams
        const callback = new URL(query.get('redirect_uri') ?? '')
        // code に nonce を載せ、要求ごとの状態を持たずに ID トークンへ写す。
        callback.searchParams.set('code', query.get('nonce') ?? '')
        callback.searchParams.set('state', query.get('state') ?? '')
        return Response.redirect(callback.href, 303)
      },
      '/realms/acme/token': async (request) =>
        Response.json({ id_token: idToken(String((await request.formData()).get('code'))) }),
      '/mcp': async (request) => {
        const { id } = (await request.json()) as { id: number }
        const inputSchema = { type: 'object' }
        const tools = [
          {
            name: 'read',
            title: 'Read a document',
            inputSchema,
            annotations: { readOnlyHint: true },
          },
          { name: 'write', inputSchema, annotations: { destructiveHint: true } },
        ]
        return Response.json({ jsonrpc: '2.0', id, result: { tools } })
      },
    },
  })
  const origin: string = `http://127.0.0.1:${server.port}`
  const issuer: string = `${origin}/realms/acme`
  return { server, issuer, mcpServer: `${origin}/mcp` }
}

function freePort(): number {
  const probe = Bun.serve({ hostname: '127.0.0.1', port: 0, fetch: () => new Response() })
  const { port } = probe
  probe.stop(true)
  if (!port) throw new Error('no free port')
  return port
}

async function waitUntil(name: string, process: Subprocess, ready: () => Promise<boolean>) {
  const deadline = Date.now() + startupTimeout
  while (!(await ready())) {
    if (process.exitCode !== null) throw new Error(`${name} exited before becoming ready`)
    if (Date.now() > deadline) throw new Error(`${name} did not become ready`)
    await Bun.sleep(100)
  }
}
