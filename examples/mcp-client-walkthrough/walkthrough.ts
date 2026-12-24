// 手順書の操作を、実在のクライアント、改修していない MCP サーバー、idmagic-mcp-gateway、IdMagic で順に再現する。
// IdMagic へは公開の管理 API とプロトコルのエンドポイントだけを使う。
// 使い方：IDMAGIC_BIN と MCP_GATEWAY_BIN に実行ファイルを指定して `bun run walkthrough.ts` を実行する。
import { createHash, randomBytes } from "node:crypto";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { Client, createPrivateKeyJwtAuth, StreamableHTTPClientTransport } from "@modelcontextprotocol/client";
import { connectAgent } from "./agent.ts";
import { generateAgentKey } from "./keygen.ts";
import { claudeMetadataURL, configureLiveDemo, configureLiveStorage, prepareLiveWorkspace, storageFiles, storageResource, storageScope } from "./live-demo.ts";
import { startDocumentServer } from "./server.ts";
import { demonstrateWag } from "./wag.ts";

const adminConsoleClientID = "00000000-0000-4000-8000-000000000022";
const adminUser = "alice";
const adminPassword = "demo-password-1234";
const verifyCimd = process.argv.includes("--verify-cimd");
const live = process.argv.includes("--live") || verifyCimd;

type Check = { step: string; expected: string; observed: string; ok: boolean };
const checks: Check[] = [];
function check(step: string, expected: string, observed: string, ok: boolean) {
  checks.push({ step, expected, observed, ok });
  console.log(`${ok ? "ok  " : "FAIL"} ${step}: ${observed}`);
}

const cleanups: (() => unknown)[] = [];
const workDir = mkdtempSync(join(tmpdir(), "idmagic-mcp-walkthrough-"));

function required(name: string): string {
  const value = process.env[name];
  if (!value) throw new Error(`${name} を設定してください。`);
  return value;
}

/** 空いているポートを一つ得る。得た直後に閉じるので、すぐに使う。 */
function freePort(): number {
  const listener = Bun.listen({ hostname: "127.0.0.1", port: 0, socket: { data() {} } });
  const port = listener.port;
  listener.stop(true);
  return port;
}

/** localhost の自己署名の証明書を作る。この試験の TLS の前段だけで使う。 */
async function selfSignedCertificate(): Promise<{ cert: string; key: string; certFile: string }> {
  const certFile = join(workDir, "localhost.pem");
  const keyFile = join(workDir, "localhost-key.pem");
  const openssl = Bun.spawn(
    ["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1", "-subj", "/CN=localhost",
      "-addext", "subjectAltName=DNS:localhost,IP:127.0.0.1", "-keyout", keyFile, "-out", certFile],
    { stdout: "ignore", stderr: "pipe" },
  );
  if ((await openssl.exited) !== 0) throw new Error(`openssl が失敗しました: ${await new Response(openssl.stderr).text()}`);
  return { cert: await Bun.file(certFile).text(), key: await Bun.file(keyFile).text(), certFile };
}

/** 平文の HTTP の待ち受けの前に、TLS を終端する前段を置く。本番では利用者のリバースプロキシが担う。 */
function tlsFront(tls: { cert: string; key: string }, target: string) {
  const server = Bun.serve({
    hostname: "127.0.0.1",
    port: 0,
    tls,
    idleTimeout: 0,
    fetch(request) {
      const url = new URL(request.url);
      const headers = new Headers(request.headers);
      headers.set("X-Forwarded-Proto", "https");
      return fetch(target + url.pathname + url.search, {
        method: request.method,
        headers,
        body: request.body,
        redirect: "manual",
      }).catch(() => new Response("upstream unavailable", { status: 502 }));
    },
  });
  cleanups.push(() => server.stop(true));
  return server;
}

function spawnLogged(name: string, command: string[], env: Record<string, string>, cwd?: string) {
  const logFile = join(workDir, `${name}.log`);
  const child = Bun.spawn(command, { cwd, env: { ...process.env, ...env }, stdout: Bun.file(logFile), stderr: Bun.file(`${logFile}.err`) });
  cleanups.push(async () => {
    child.kill();
    await child.exited;
  });
  return { child, logFile };
}

async function unexpectedExit({ child, logFile }: ReturnType<typeof spawnLogged>): Promise<never> {
  const status = await child.exited;
  const error = readFileSync(`${logFile}.err`, "utf8").trim();
  throw new Error(`デモのプロセスが終了しました (status ${status}): ${logFile}\n${error}`);
}

async function waitFor<T>(what: string, probe: () => Promise<T | undefined>, timeoutMs = 60_000): Promise<T> {
  const deadline = Date.now() + timeoutMs;
  let lastError: unknown;
  while (Date.now() < deadline) {
    try {
      const value = await probe();
      if (value !== undefined) return value;
    } catch (error) {
      lastError = error;
    }
    await Bun.sleep(250);
  }
  throw new Error(`${what} を待ち切れませんでした: ${lastError ?? "timeout"}`);
}

type Recorded = { method: string; url: string; status: number; mcpMethod?: string; wwwAuthenticate?: string };

/** 試験の CA を信頼し、クライアントの HTTP の往復を記録する fetch である。 */
function recordingFetch(ca: string, log: Recorded[]) {
  return async (input: string | URL | Request, init?: RequestInit): Promise<Response> => {
    const response = await fetch(input, { ...init, tls: { ca } } as RequestInit);
    const url = input instanceof Request ? input.url : String(input);
    let mcpMethod: string | undefined;
    if (typeof init?.body === "string" && init.body.startsWith("{")) {
      try {
        mcpMethod = JSON.parse(init.body).method;
      } catch {}
    }
    const wwwAuthenticate = response.headers.get("www-authenticate") ?? undefined;
    log.push({ method: init?.method ?? "GET", url, status: response.status, mcpMethod, wwwAuthenticate });
    return response;
  };
}

// --- 管理者の操作 -------------------------------------------------------------

type Jar = Map<string, string>;
function storeCookies(jar: Jar, response: Response) {
  for (const line of response.headers.getSetCookie()) {
    const [pair] = line.split(";");
    const index = pair.indexOf("=");
    jar.set(pair.slice(0, index).trim(), pair.slice(index + 1).trim());
  }
}
const cookieHeader = (jar: Jar) => [...jar].map(([k, v]) => `${k}=${v}`).join("; ");

/** 認可コードフローで管理 API または MCP の接続先のトークンを得る。 */
async function loginWithAuthorizationCode(realm: string, ca: string, resource?: string): Promise<string> {
  const jar: Jar = new Map();
  const call = async (url: string, init: RequestInit = {}) => {
    const headers = new Headers(init.headers);
    if (jar.size) headers.set("Cookie", cookieHeader(jar));
    const response = await fetch(url, { ...init, headers, redirect: "manual", tls: { ca } } as RequestInit);
    storeCookies(jar, response);
    return response;
  };
  const redirectURI = resource ? `http://localhost:${freePort()}/callback` : `${realm}/callback`;
  const clientID = resource ? claudeMetadataURL : adminConsoleClientID;
  const verifier = randomBytes(32).toString("base64url");
  const challenge = createHash("sha256").update(verifier).digest("base64url");
  const follow = async (start: string): Promise<string | undefined> => {
    let next = start;
    for (let i = 0; i < 10; i++) {
      if (next.startsWith(redirectURI)) {
        const params = new URL(next).searchParams;
        const error = params.get("error");
        if (error) throw new Error(`認可が拒否されました: ${error}`);
        return params.get("code") ?? undefined;
      }
      const response = await call(next);
      const location = response.headers.get("Location");
      if (!location) return undefined;
      next = new URL(location, next).toString();
    }
    throw new Error("リダイレクトが多すぎます。");
  };
  const authorize = `${realm}/authorize?${new URLSearchParams({
    response_type: "code", client_id: clientID, redirect_uri: redirectURI,
    ...(resource ? { resource } : { scope: "openid profile idmagic.admin" }),
    state: randomBytes(16).toString("base64url"),
    code_challenge: challenge, code_challenge_method: "S256",
  })}`;
  await follow(authorize);
  const transaction = (await (await call(`${realm}/api/auth/transaction`)).json()) as { csrf_token: string };
  const login = await call(`${realm}/api/auth/login`, {
    method: "POST",
    headers: { "Content-Type": "application/json", Origin: new URL(realm).origin, "X-Csrf-Token": transaction.csrf_token },
    body: JSON.stringify({ username: adminUser, password: adminPassword }),
  });
  if (login.status !== 200) throw new Error(`ログインできません: HTTP ${login.status} ${await login.text()}`);
  const { redirect_to } = (await login.json()) as { redirect_to: string };
  let code = await follow(new URL(redirect_to, realm).toString());
  if (!code && resource) {
    const transaction = await (await call(`${realm}/api/auth/transaction`)).json() as { csrf_token: string };
    const consent = await call(`${realm}/api/auth/consent`, {
      method: "POST",
      headers: { "Content-Type": "application/json", Origin: new URL(realm).origin, "X-Csrf-Token": transaction.csrf_token },
      body: JSON.stringify({ action: "allow" }),
    });
    if (!consent.ok) throw new Error(`同意が失敗しました: HTTP ${consent.status} ${await consent.text()}`);
    const result = await consent.json() as { redirect_to: string };
    code = await follow(new URL(result.redirect_to, realm).toString());
  }
  if (!code) throw new Error("認可コードを得られません。");
  const token = await call(`${realm}/token`, {
    method: "POST",
    headers: { "Content-Type": "application/x-www-form-urlencoded" },
    body: new URLSearchParams({ grant_type: "authorization_code", code, redirect_uri: redirectURI, client_id: clientID, code_verifier: verifier }),
  });
  const body = (await token.json()) as { access_token?: string };
  if (!body.access_token) throw new Error(`アクセストークンを得られません: ${JSON.stringify(body)}`);
  return body.access_token;
}

function adminAPI(realm: string, ca: string, token: string) {
  return async <T = unknown>(method: string, path: string, body?: unknown): Promise<T> => {
    const response = await fetch(`${realm}${path}`, {
      method,
      headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
      tls: { ca },
    } as RequestInit);
    const text = await response.text();
    if (response.status >= 300) throw new Error(`${method} ${path}: HTTP ${response.status} ${text}`);
    return (text ? JSON.parse(text) : undefined) as T;
  };
}

async function registerAgent(admin: ReturnType<typeof adminAPI>, scope: string) {
  const { privateJwk, publicJwk } = await generateAgentKey();
  const name = "文書アシスタント";
  const agent = await admin<{ id: string }>("POST", "/api/admin/v1/agents", { name, kind: "autonomous" });
  const { client } = await admin<{ client: { client_id: string } }>("POST", "/api/admin/v1/clients", {
    client_name: name, client_type: "confidential", redirect_uris: [], grant_types: ["client_credentials"],
    token_endpoint_auth_method: "private_key_jwt", scope, jwks: { keys: [publicJwk] }, fapi_profile: "none",
  });
  await admin("POST", `/api/admin/v1/agents/${agent.id}/credentials`, { client_id: client.client_id });
  return { agent, clientID: client.client_id, privateJwk };
}

async function directAgentToken(admin: ReturnType<typeof adminAPI>, realm: string, ca: string) {
  await admin("POST", "/api/admin/v1/mcp-resource-servers", { dpop_bound_access_tokens_required: false,
    resource: storageResource, name: "共有ストレージへの直接接続", scopes: [storageScope],
  });
  const { clientID, privateJwk } = await registerAgent(admin, storageScope);
  const tokenURL = `${realm}/token`;
  const body = new URLSearchParams({ grant_type: "client_credentials", resource: storageResource, scope: storageScope });
  const headers = new Headers({ "Content-Type": "application/x-www-form-urlencoded" });
  await createPrivateKeyJwtAuth({ issuer: clientID, subject: clientID, privateKey: privateJwk as Record<string, unknown>, alg: "PS256" })(headers, body, tokenURL);
  const response = await fetch(tokenURL, { method: "POST", headers, body, tls: { ca } } as RequestInit);
  const result = await response.json() as { access_token?: string; error?: string };
  if (!response.ok || !result.access_token) throw new Error(`Agent のトークンを得られません: ${result.error ?? response.status}`);
  return result.access_token;
}

// --- 試験の本体 ---------------------------------------------------------------

async function outcome(run: () => Promise<unknown>): Promise<string> {
  try {
    const result = (await run()) as { isError?: boolean; content?: { text?: string }[] };
    return result?.isError ? `tool error: ${result.content?.[0]?.text}` : "ok";
  } catch (error) {
    const e = error as { name?: string; code?: unknown; status?: unknown; message?: string };
    return `${e.name ?? "Error"}: ${e.message ?? String(error)}`;
  }
}

async function main() {
  const idmagicBin = required("IDMAGIC_BIN");
  const gatewayBin = required("MCP_GATEWAY_BIN");
  const tls = await selfSignedCertificate();

  // 1. IdMagic を https の発行者で起動する。
  const apiPort = freePort();
  const uiPort = live && !verifyCimd ? freePort() : undefined;
  const idmagicFront = tlsFront(tls, `http://127.0.0.1:${uiPort ?? apiPort}`);
  const origin = `https://localhost:${idmagicFront.port}`;
  const realm = `${origin}/realms/default`;
  const idmagic = spawnLogged("idmagic", [idmagicBin], {
    ADDR: `127.0.0.1:${apiPort}`, ISSUER: origin, PERSISTENCE: "memory",
    // マスター鍵は常にプロセスの外から渡す (REQ-DATAKEYS-011)。開発専用の鍵である。
    DATA_KEY_PROVIDER: "static",
    DATA_MASTER_KEYSET_FILE: resolve(import.meta.dir, "../../infra/docker/data-master-keyset.dev.json"),
    SEED_ENVIRONMENT: "development", SEED_PROFILE: "development",
    SEED_FIRST_PARTY_REDIRECT_URIS: `${realm}/callback`,
    DEMO_USER_PASSWORD: adminPassword, DEMO_CLIENT_SECRET: randomBytes(16).toString("hex"),
    WEBAUTHN_RP_ID: "localhost", WEBAUTHN_RP_ORIGINS: origin, WEBAUTHN_RP_DISPLAY_NAME: "IdMagic walkthrough",
  });
  const ui = uiPort === undefined ? undefined : spawnLogged(
    "ui",
    ["bun", "./node_modules/vite/bin/vite.js", "--host", "127.0.0.1", "--bypass-lock"],
    { VITE_DEV_PORT: String(uiPort), VITE_API_TARGET: `http://127.0.0.1:${apiPort}` },
    resolve(import.meta.dir, "../../frontend"),
  );
  const idmagicExit = Promise.race([idmagic, ...(ui ? [ui] : [])].map(unexpectedExit));
  const ready = waitFor("IdMagic の起動", async () => {
    const response = await fetch(`${realm}/.well-known/openid-configuration`, { tls: { ca: tls.cert } } as RequestInit);
    return response.ok ? true : undefined;
  }, 120_000);
  await Promise.race([ready, idmagicExit]);

  // 2. 管理者としてログインする。以降の設定は管理画面と同じ管理 API で行う。
  const admin = adminAPI(realm, tls.cert, await loginWithAuthorizationCode(realm, tls.cert));
  if (process.argv.includes("--wag")) {
    await demonstrateWag(realm, tls, admin, check);
    return;
  }

  // 3. ライブデモでは共有ストレージが交換後のトークンと鍵の証明を検証する。
  const storage = live ? await configureLiveStorage(workDir, realm, tls.cert) : undefined;
  const upstream = storage
    ? startDocumentServer(0, (line) => console.log(`storage: ${line}`), storageFiles, storage.authorize)
    : startDocumentServer();
  cleanups.push(() => upstream.stop());

  // 4. 接続先を登録し、Gateway のクライアントでゲートウェイを起動する。
  const gatewayPort = freePort();
  const gatewayFront = tlsFront(tls, `http://127.0.0.1:${gatewayPort}`);
  const resource = `https://localhost:${gatewayFront.port}/mcp`;
  const serverName = live ? "ファイルストレージ MCP" : "文書 MCP";
  const gatewayClient = await admin<{ client_id: string; client_secret: string }>("POST", "/api/admin/v1/applications", { name: `${serverName} Gateway`, type: "service" });
  const server = await admin<{ id: string }>("POST", "/api/admin/v1/mcp-resource-servers", { dpop_bound_access_tokens_required: false,
    resource, name: serverName, ...(!live ? { access_token_ttl_seconds: 60 } : {}),
  });
  await admin("POST", "/api/admin/v1/mcp-gateways", {
    name: serverName, hosting: "self_hosted", client_id: gatewayClient.client_id,
    upstreams: [{ path: "mcp", resource_server_id: server.id,
      ...(storage ? { downstream: { resource: storageResource, scopes: [storageScope] } } : {}),
    }],
  });
  const secretFile = join(workDir, "gateway-secret");
  writeFileSync(secretFile, `${gatewayClient.client_secret}\n`, { mode: 0o600 });
  const configFile = join(workDir, "gateway.yaml");
  writeFileSync(configFile, [
    `listen: 127.0.0.1:${gatewayPort}`,
    "upstreams:",
    `  - resource: ${resource}`,
    `    upstream: ${upstream.url}`,
    ...(storage ? ["    downstream:", `      resource: ${storageResource}`, `      dpop_key_file: ${storage.keyFile}`] : []),
    "    rules:",
    "      tools:",
    "        read_document:",
    "          impact: none",
    ...(!live ? [
      "        write_document:",
      "          impact: reversible",
      "          deny_when: 'arguments.document_id == \"handbook\"'",
      "        publish_document:",
      "          impact: reversible",
      "          require_approval: true",
      "        delete_document:",
      "          impact: irreversible",
    ] : []),
    "idmagic:",
    `  realm_url: ${realm}`,
    `  ca_file: ${tls.certFile}`,
    `  client_id: "${gatewayClient.client_id}"`,
    `  client_secret_file: ${secretFile}`,
    "",
  ].join("\n"), { mode: 0o600 });
  const gateway = spawnLogged("gateway", [gatewayBin, "--config", configFile], {});

  // 5. Gateway の起動を待つ。ツールとその変更度は Gateway の規則が持ち、IdMagic へは送らない。
  await waitFor("Gateway の起動", async () => {
    if (gateway.child.exitCode !== null) throw new Error(`ゲートウェイが終了しました（${gateway.logFile}.err）`);
    const response = await fetch(`${resource.replace(/\/mcp$/, "")}/.well-known/oauth-protected-resource/mcp`, { tls: { ca: tls.cert } } as RequestInit).catch(() => undefined);
    return response?.ok ? true : undefined;
  });
  if (live) {
    const { applicationID, assignment } = await configureLiveDemo(admin, server.id);
    if (verifyCimd) {
      const token = await loginWithAuthorizationCode(realm, tls.cert, resource);
      const requests: Recorded[] = [];
      const transport = new StreamableHTTPClientTransport(new URL(resource), {
        requestInit: { headers: { Authorization: `Bearer ${token}` } },
        fetch: recordingFetch(tls.cert, requests),
      });
      const client = new Client({ name: "CIMD walkthrough", version: "1" }, { versionNegotiation: { mode: { pin: "2026-07-28" } } });
      await client.connect(transport);
      cleanups.unshift(() => client.close());
      const call = (document_id: string) => client.callTool({ name: "read_document", arguments: { document_id } });
      const allowed = await outcome(() => call("project-plan"));
      check("チーム内の文書", "交換した資格情報でストレージに届く", allowed, allowed === "ok" && upstream.calls.length === 1);
      // 接続先が Claude Code を許可していなければ、アプリケーションの割り当てのない利用者はトークンを得ない。
      await admin("PATCH", `/api/admin/v1/mcp-resource-servers/${server.id}`, { ai_application_ids: [] });
      const unallowed = await outcome(() => loginWithAuthorizationCode(realm, tls.cert, resource));
      check("許可していない AI アプリ", "認可で access_denied を返す", unallowed, unallowed.includes("access_denied"));
      await admin("PATCH", `/api/admin/v1/mcp-resource-servers/${server.id}`, { ai_application_ids: [applicationID] });
      await admin("POST", "/api/admin/v1/mcp-assignments", { deletes: [assignment] });
      const revoked = await outcome(() => call("project-plan"));
      check("割当の取消", "同じトークンの次の呼び出しをゲートウェイで拒否する", revoked, revoked !== "ok" && upstream.calls.length === 1);
      await admin("POST", "/api/admin/v1/mcp-assignments", { writes: [assignment] });
      const agentToken = await directAgentToken(admin, realm, tls.cert);
      const direct = await fetch(upstream.url, {
        method: "POST", headers: { Authorization: `Bearer ${agentToken}`, "Content-Type": "application/json" },
        body: JSON.stringify({ jsonrpc: "2.0", id: 1, method: "tools/call", params: { name: "read_document", arguments: { document_id: "project-plan" } } }),
      });
      check("ストレージへの直接呼び出し", "401 を返す", `HTTP ${direct.status}`, direct.status === 401 && upstream.calls.length === 1);
      await admin("PATCH", `/api/admin/v1/applications/${applicationID}`, { status: "disabled" });
      const disabled = await outcome(() => call("project-plan"));
      check("CIMD アプリケーションの停止", "同じトークンの次の呼び出しを拒否する", disabled, disabled !== "ok" && upstream.calls.length === 1);
      return;
    }
    const workspace = prepareLiveWorkspace(workDir, tls.cert, resource, realm, applicationID);
    console.log("ライブデモを起動しました。デモの終了は Ctrl+C です。");
    console.log(`  接続先: ${resource}`);
    console.log(`  管理画面: ${realm}/admin`);
    console.log(`  Claude Code のアプリケーション: ${realm}/admin/applications/${applicationID}`);
    console.log(`  監査イベント: ${realm}/admin/audit_events`);
    console.log(`  デモ用のログイン: ${adminUser} / ${adminPassword}`);
    console.log(`  別の端末で実行: cd ${workspace}`);
    console.log("  ブラウザー: ./demo-browser");
    console.log("  クライアント: ./demo-claude");
    console.log("  ゲートウェイのログ: tail -f gateway.log gateway.log.err");
    await Promise.race([idmagicExit, unexpectedExit(gateway)]);
    return;
  }


  // 6. Agent を登録し、公開鍵で認証するクライアントを紐付け、接続先の「取り消せる変更まで」を割り当てる。
  // 閲覧、更新、公開はこの段階に含み、元に戻せない削除は含まない。
  const { agent, clientID: agentClientID, privateJwk } = await registerAgent(admin, "mcp");
  const stage = { resource_type: "idmagic_mcp_operation", resource_id: server.id, relation: "use_reversible", subject_type: "agent", subject_id: agent.id };
  await admin("POST", "/api/admin/v1/mcp-assignments", { writes: [stage] });

  // 7. 実在のクライアントで接続する。
  const exchanges: Recorded[] = [];
  const tokenRequests = () => exchanges.filter((x) => x.url.endsWith("/token")).length;
  const issuedTokens: { value: string; scope: string; expiresAt: number }[] = [];
  const tokenFailures: { status: number; error: string }[] = [];
  const recordedFetch = recordingFetch(tls.cert, exchanges);
  let lastReadRequest: Request | undefined;
  const agentFetch = async (input: string | URL | Request, init?: RequestInit) => {
    const response = await recordedFetch(input, init);
    if (response.ok && exchanges.at(-1)?.url === resource && typeof init?.body === "string") {
      const message = JSON.parse(init.body);
      if (message.method === "tools/call" && message.params.name === "read_document") lastReadRequest = new Request(input, { ...init, signal: null });
    }
    if (exchanges.at(-1)?.url.endsWith("/token")) {
      const body = await response.clone().json();
      if (response.ok) {
        const claims = JSON.parse(Buffer.from(body.access_token.split(".")[1], "base64url").toString("utf8"));
        issuedTokens.push({ value: body.access_token, scope: body.scope, expiresAt: claims.exp * 1000 });
      } else {
        tokenFailures.push({ status: response.status, error: body.error });
      }
    }
    return response;
  };
  const openAgent = async () => {
    const connected = await connectAgent({
      url: resource, clientId: agentClientID, privateKey: privateJwk, issuer: realm, fetch: agentFetch,
    });
    cleanups.unshift(() => connected.close());
    return connected;
  };
  let client: Client;
  {
    client = await openAgent();
    const first = exchanges.find((x) => x.url === resource);
    const discovered = exchanges.some((x) => x.url.includes("/.well-known/oauth-protected-resource"));
    check("認可の入口", "最初の要求は 401 になり、クライアントが保護リソースのメタデータをたどってトークンを得る",
      `first=${first?.status}, metadata=${discovered}, token requests=${tokenRequests()}`, first?.status === 401 && discovered && tokenRequests() === 1);
  }
  const tools = await outcome(() => client.listTools());
  check("ツールの一覧", "Agent 自身の資格で得たトークンで tools/list が通る", tools, tools === "ok");

  const executed = () => upstream.calls.length;
  // reissue が false の段階では、クライアントがトークンを取り直さないことも確かめる。
  // Gateway の手元の判定と、IdMagic が新しい発行へ反映する割当と停止を区別するためである。
  const callAndObserve = async (step: string, tool: string, wantOk: boolean, expected: string, reissue = false, documentId = "handbook") => {
    const before = executed();
    const tokensBefore = tokenRequests();
    const result = await outcome(() => client.callTool({ name: tool, arguments: { document_id: documentId, ...(tool === "write_document" ? { body: "更新の検証" } : {}) } }));
    const reached = executed() > before;
    const reissued = tokenRequests() - tokensBefore;
    const last = [...exchanges].reverse().find((x) => x.url === resource);
    check(step, expected, `${result.split("\n")[0]}; HTTP ${last?.status}; upstream=${reached}; new token requests=${reissued}`,
      (result === "ok") === wantOk && reached === wantOk && (reissue || reissued === 0));
    return last;
  };

  await callAndObserve("許可", "read_document", true, "割り当てた閲覧が上流で実行される");
  const forbidden = await callAndObserve("割当の段階に含まれない操作", "delete_document", false, "割り当てた段階に含まれない削除は 403 で止まり、上流へ届かない", true);
  // REQ-MCPGATEWAY-019：段階のスコープの不足は insufficient_scope の 403 になる。SDK は段階を足して取り直すが、
  // IdMagic が割当に絞るので、取り直したトークンにも削除の段階は載らない。
  const scopeChallenge = forbidden?.wwwAuthenticate ?? "";
  check("403 への応答", "insufficient_scope と必要な段階のスコープを示し、取り直しても段階は広がらない",
    `HTTP ${forbidden?.status}; ${scopeChallenge}`,
    forbidden?.status === 403 && scopeChallenge.includes('error="insufficient_scope"') && scopeChallenge.includes('scope="mcp.destructive"'));
  await callAndObserve("条件の拒否", "write_document", false, "割り当てていても、条件が真なら 403 で止まり、上流へ届かない");
  const approval = await callAndObserve("承認が必要な操作", "publish_document", false, "人の承認が必要な操作は安全側で止まり、上流へ届かない");
  // REQ-MCPGATEWAY-003：承認の不足は、取得すべき明細を示す insufficient_authorization の 403 になる。
  const challenge = approval?.wwwAuthenticate ?? "";
  const challengeError = /error="([^"]*)"/.exec(challenge)?.[1];
  const remediation = challenge.includes("authorization_remediation=");
  check("承認が必要な操作の応答", "承認の不足を 403 と insufficient_authorization で示す",
    `HTTP ${approval?.status}; error=${challengeError}; authorization_remediation=${remediation}`,
    approval?.status === 403 && challengeError === "insufficient_authorization" && remediation);

  // 8. 割当を縮小する。既発行のトークンは変わらず、新しいトークンから段階が絞られる。
  await callAndObserve("変更の許可", "write_document", true, "条件で拒否していない文書の更新が上流で実行される", false, "project-plan");
  const readStage = { ...stage, relation: "use_read" };
  await admin("POST", "/api/admin/v1/mcp-assignments", { deletes: [stage], writes: [readStage] });
  await callAndObserve("縮小前のトークン", "write_document", true, "既発行のトークンは期限まで変更のスコープを保つ", false, "project-plan");
  const issuedBefore = issuedTokens.length;
  client = await openAgent();
  const narrowed = issuedTokens.at(-1)!;
  const narrowedScopes = new Set(narrowed.scope.split(" "));
  check("縮小後の発行", "新しいトークンは閲覧だけの段階を持つ", `scope=${narrowed.scope}`,
    issuedTokens.length === issuedBefore + 1 && narrowedScopes.has("mcp.read") && !narrowedScopes.has("mcp.write") && !narrowedScopes.has("mcp.destructive"));
  await callAndObserve("縮小後の閲覧", "read_document", true, "新しいトークンでも閲覧は実行される");
  const narrowedCall = await callAndObserve("縮小後の変更", "write_document", false, "新しいトークンの変更は 403 で止まり、上流へ届かない", true, "project-plan");
  check("縮小後の拒否理由", "変更の段階のスコープ不足を示す", `HTTP ${narrowedCall?.status}; ${narrowedCall?.wwwAuthenticate}`,
    narrowedCall?.status === 403 && (narrowedCall.wwwAuthenticate ?? "").includes('scope="mcp.write"'));
  await admin("POST", "/api/admin/v1/mcp-assignments", { deletes: [readStage] });
  const refusedBefore = executed();
  const failuresBefore = tokenFailures.length;
  const issuedBeforeRevocation = issuedTokens.length;
  const revoked = await outcome(openAgent);
  const revokedFailure = tokenFailures.at(-1);
  check("全撤回後の発行", "割当がなければトークンの発行を invalid_scope で拒否し、上流へ届かない",
    `${revoked.split("\n")[0]}; token HTTP ${revokedFailure?.status}; error=${revokedFailure?.error}`,
    revoked !== "ok" && tokenFailures.length > failuresBefore && revokedFailure?.status === 400 && revokedFailure.error === "invalid_scope" && issuedTokens.length === issuedBeforeRevocation && executed() === refusedBefore);
  await admin("POST", "/api/admin/v1/mcp-assignments", { writes: [stage] });
  client = await openAgent();
  await callAndObserve("割当の再付与", "read_document", true, "割当を戻して得た新しいトークンでは再び実行される");

  // 9. Agent が有効なまま期限切れを検査し、新しいトークンで通ることを確かめてから停止の反映を検査する。
  const fixedToken = issuedTokens.at(-1)!;
  const fixedRequest = lastReadRequest;
  if (!fixedRequest || fixedRequest.headers.get("authorization") !== `Bearer ${fixedToken.value}`) throw new Error("SDK の成功した呼び出しとトークンを記録できませんでした。");
  const replay = () => fetch(fixedRequest.clone(), { tls: { ca: tls.cert } } as RequestInit);
  const beforeReplay = executed();
  const validReplay = await replay();
  await validReplay.body?.cancel();
  check("期限前の直接呼び出し", "記録した同じトークンで上流へ届く", `HTTP ${validReplay.status}`, validReplay.status === 200 && executed() === beforeReplay + 1);
  const remaining = fixedToken.expiresAt - Date.now();
  check("トークンの有効期間", "期限の検査には公開設定の 60 秒以下の残り時間を使う", `remaining=${Math.ceil(remaining / 1000)}s`, remaining > 0 && remaining <= 60_000);
  if (remaining > 60_000 || !Number.isFinite(remaining)) throw new Error("トークンの有効期間が試験の設定と一致しません。");
  await Bun.sleep(Math.max(0, remaining) + 1000);
  const expiredBefore = executed();
  const tokensBeforeExpiry = tokenRequests();
  const expired = await replay();
  await expired.body?.cancel();
  check("期限切れの拒否", "SDK で取り直さず、同じトークンを Gateway が 401 で拒否し、上流へ届かない",
    `HTTP ${expired.status}; ${expired.headers.get("www-authenticate")}`,
    expired.status === 401 && (expired.headers.get("www-authenticate") ?? "").includes('error="invalid_token"') && executed() === expiredBefore && tokenRequests() === tokensBeforeExpiry);
  client = await openAgent();
  await callAndObserve("期限後の新しいトークン", "read_document", true, "Agent が有効なら新しいトークンで再び上流へ届く");
  await admin("POST", `/api/admin/v1/agents/${agent.id}/disable`);
  await callAndObserve("停止前のトークン", "read_document", true, "停止前に発行したトークンは期限まで使える");
  const stoppedBefore = executed();
  const stoppedFailuresBefore = tokenFailures.length;
  const stoppedIssuedBefore = issuedTokens.length;
  const stopped = await outcome(openAgent);
  const stoppedFailure = tokenFailures.at(-1);
  check("停止後の発行", "新しいクライアントの発行要求を拒否し、上流へ届かない",
    `${stopped.split("\n")[0]}; token HTTP ${stoppedFailure?.status}; error=${stoppedFailure?.error}`,
    stopped !== "ok" && tokenFailures.length > stoppedFailuresBefore && stoppedFailure?.status === 401 && stoppedFailure.error === "invalid_client" && issuedTokens.length === stoppedIssuedBefore && executed() === stoppedBefore);
}

let failed = false;
let stop: (() => void) | undefined;
const stopped = new Promise<void>((resolve) => { stop = resolve; });
const interrupt = () => stop?.();
if (live) {
  process.on("SIGINT", interrupt);
  process.on("SIGTERM", interrupt);
}
try {
  await Promise.race([main(), stopped]);
} catch (error) {
  failed = true;
  console.error(error);
  if (!live) console.error(`ログ: ${workDir}`);
} finally {
  for (const cleanup of cleanups.reverse()) {
    try {
      await cleanup();
    } catch {}
  }
}
if (live) {
  rmSync(workDir, { recursive: true, force: true });
  process.exit(failed ? 1 : 0);
}
const failures = checks.filter((c) => !c.ok);
console.log(`\n${checks.length - failures.length}/${checks.length} checks passed`);
for (const f of failures) console.log(`FAIL ${f.step}: expected ${f.expected}; observed ${f.observed}`);
if (failed || failures.length > 0) {
  console.log(`ログ: ${workDir}`);
  process.exit(1);
}
rmSync(workDir, { recursive: true, force: true });
