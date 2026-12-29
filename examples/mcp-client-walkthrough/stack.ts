// 使い捨ての IdMagic を起動し、登録と割り当てを行う部品である。再現試験 (walkthrough.ts) とデモ (demo.ts) が使う。
// IdMagic へは公開の管理 API とプロトコルのエンドポイントだけを使う。
import { createHash, randomBytes } from "node:crypto";
import { mkdtempSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

const adminConsoleClientID = "00000000-0000-4000-8000-000000000022";
// 開発用のシードが作るテナント管理者である。
export const adminUser = "alice";
export const adminUserID = "00000000-0000-4000-8000-000000000001";
export const adminPassword = "demo-password-1234";
/** 開発用のシードが作る「MCP Gateway」などのクライアントのシークレットである。 */
export const clientSecret = randomBytes(16).toString("hex");
export const documentScopes = ["docs.read", "docs.write", "docs.delete"];

export const workDir = mkdtempSync(join(tmpdir(), "idmagic-mcp-"));
const cleanups: (() => unknown)[] = [];

/** 終了時に行う後始末を登録する。後から登録したものを先に行う。 */
export function onCleanup(run: () => unknown) {
  cleanups.push(run);
}

export async function cleanUp() {
  for (const run of cleanups.splice(0).reverse()) {
    try {
      await run();
    } catch {}
  }
}

export function required(name: string): string {
  const value = process.env[name];
  if (!value) throw new Error(`${name} を設定してください。`);
  return value;
}

/** 空いているポートを一つ得る。得た直後に閉じるので、すぐに使う。 */
export function freePort(): number {
  const listener = Bun.listen({ hostname: "127.0.0.1", port: 0, socket: { data() {} } });
  const port = listener.port;
  listener.stop(true);
  return port;
}

/** 決まったポートを使う前に、空いていることを確かめる。別のプロセスの応答を、起動したものの応答と取り違えないためである。 */
export function requireFreePort(port: number) {
  try {
    // localhost は、待ち受けるプロセスによって IPv4 と IPv6 のどちらにもなる。
    for (const hostname of ["127.0.0.1", "::1"]) Bun.listen({ hostname, port, socket: { data() {} } }).stop(true);
  } catch {
    throw new Error(`ポート ${port} を別のプロセスが使っています。動かしているデモなどを終了してください。`);
  }
}

export function spawnLogged(name: string, command: string[], env: Record<string, string>, cwd?: string) {
  const logFile = join(workDir, `${name}.log`);
  const child = Bun.spawn(command, { cwd, env: { ...process.env, ...env }, stdout: Bun.file(logFile), stderr: Bun.file(`${logFile}.err`) });
  onCleanup(async () => {
    child.kill();
    await child.exited;
  });
  return { child, logFile };
}

/** url が成功を返すまで待つ。先にプロセスが終了したら、標準エラー出力を添えて失敗する。 */
export async function waitUntilServing({ child, logFile }: ReturnType<typeof spawnLogged>, url: string, ca?: string) {
  const deadline = Date.now() + 120_000;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) {
      throw new Error(`プロセスが終了しました (status ${child.exitCode}): ${logFile}\n${readFileSync(`${logFile}.err`, "utf8").trim()}`);
    }
    const response = await fetch(url, { tls: { ca } } as RequestInit).catch(() => undefined);
    if (response?.ok) return;
    await Bun.sleep(250);
  }
  throw new Error(`起動を待ち切れませんでした: ${url} (${logFile})`);
}

async function startDatabase(): Promise<string> {
  const readyFile = join(workDir, "postgres-ready.json");
  const schema = resolve(import.meta.dir, "../../infra/schema/postgres.sql");
  const { child, logFile } = spawnLogged("postgres", [
    required("IDMAGIC_DEV_INFRA_BIN"), "-postgres-port", "0", "-schema", schema, "-ready-file", readyFile,
  ], {});
  const deadline = Date.now() + 120_000;
  while (Date.now() < deadline && child.exitCode === null) {
    if (await Bun.file(readyFile).exists()) {
      const { database_url } = await Bun.file(readyFile).json() as { database_url: string };
      return database_url;
    }
    await Bun.sleep(100);
  }
  throw new Error(`PostgreSQL を起動できませんでした (${logFile})\n${readFileSync(`${logFile}.err`, "utf8").trim()}`);
}

/** 使い捨ての PostgreSQL を用意して IdMagic を起動する。origin はブラウザーや MCP クライアントが接続する先である。 */
export async function spawnIdmagic(port: number, origin: string) {
  const databaseURL = await startDatabase();
  return spawnLogged("idmagic", [required("IDMAGIC_BIN")], {
    ADDR: `127.0.0.1:${port}`, ISSUER: origin, PERSISTENCE: "postgres",
    DATABASE_URL: databaseURL, KEY_PROVIDER: "local",
    // マスター鍵は常にプロセスの外から渡す (REQ-DATAKEYS-011)。開発専用の鍵である。
    DATA_KEY_PROVIDER: "static",
    DATA_MASTER_KEYSET_FILE: resolve(import.meta.dir, "../../infra/docker/data-master-keyset.dev.json"),
    DRAIN_GRACE_PERIOD_SECONDS: "0",
    SEED_ENVIRONMENT: "development", SEED_PROFILE: "development",
    SEED_FIRST_PARTY_REDIRECT_URIS: `${origin}/realms/default/callback`,
    DEMO_USER_PASSWORD: adminPassword, DEMO_CLIENT_SECRET: clientSecret,
    WEBAUTHN_RP_ID: "localhost", WEBAUTHN_RP_ORIGINS: origin, WEBAUTHN_RP_DISPLAY_NAME: "IdMagic walkthrough",
  });
}

// --- 管理者とユーザーの操作 -----------------------------------------------------

/** ブラウザーの代わりに、認可の要求からログインと同意までを進め、リダイレクト先のパラメーターを返す。 */
export async function authorizeAsUser(realm: string, authorizeURL: string, redirectURI: string, ca?: string): Promise<URLSearchParams> {
  const jar = new Map<string, string>();
  const call = async (url: string, init: RequestInit = {}) => {
    const headers = new Headers(init.headers);
    if (jar.size) headers.set("Cookie", [...jar].map(([k, v]) => `${k}=${v}`).join("; "));
    const response = await fetch(url, { ...init, headers, redirect: "manual", tls: { ca } } as RequestInit);
    for (const line of response.headers.getSetCookie()) {
      const [pair] = line.split(";");
      const index = pair.indexOf("=");
      jar.set(pair.slice(0, index).trim(), pair.slice(index + 1).trim());
    }
    return response;
  };
  const follow = async (start: string): Promise<URLSearchParams | undefined> => {
    let next = start;
    for (let i = 0; i < 10; i++) {
      if (next.startsWith(redirectURI)) return new URL(next).searchParams;
      const location = (await call(next)).headers.get("Location");
      if (!location) return undefined;
      next = new URL(location, next).toString();
    }
    throw new Error("リダイレクトが多すぎます。");
  };
  const submit = async (path: string, body: unknown): Promise<string | undefined> => {
    const transaction = (await (await call(`${realm}/api/auth/transaction`)).json()) as { csrf_token: string };
    const response = await call(`${realm}${path}`, {
      method: "POST",
      headers: { "Content-Type": "application/json", Origin: new URL(realm).origin, "X-Csrf-Token": transaction.csrf_token },
      body: JSON.stringify(body),
    });
    if (response.status !== 200) throw new Error(`${path}: HTTP ${response.status} ${await response.text()}`);
    return ((await response.json()) as { redirect_to?: string }).redirect_to;
  };
  const refused = await follow(authorizeURL);
  if (refused) return refused;
  const next = (await submit("/api/auth/login", { username: adminUser, password: adminPassword }))
    ?? (await submit("/api/auth/consent", { action: "allow" }));
  const result = next && (await follow(new URL(next, realm).toString()));
  if (!result) throw new Error("認可の結果を得られません。");
  return result;
}

/** 認可コードフローで管理 API のトークンを得て、管理画面と同じ API を呼ぶ関数を返す。 */
export async function connectAdmin(realm: string, ca?: string) {
  const redirectURI = `${realm}/callback`;
  const verifier = randomBytes(32).toString("base64url");
  const callback = await authorizeAsUser(realm, `${realm}/authorize?${new URLSearchParams({
    response_type: "code", client_id: adminConsoleClientID, redirect_uri: redirectURI,
    scope: "openid profile idmagic.admin", state: randomBytes(16).toString("base64url"),
    code_challenge: createHash("sha256").update(verifier).digest("base64url"), code_challenge_method: "S256",
  })}`, redirectURI, ca);
  const response = await fetch(`${realm}/token`, {
    method: "POST",
    body: new URLSearchParams({ grant_type: "authorization_code", code: callback.get("code") ?? "", redirect_uri: redirectURI, client_id: adminConsoleClientID, code_verifier: verifier }),
    tls: { ca },
  } as RequestInit);
  const { access_token: token } = (await response.json()) as { access_token?: string };
  if (!token) throw new Error(`管理 API のトークンを得られません: HTTP ${response.status}; ${callback}`);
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

export type Admin = Awaited<ReturnType<typeof connectAdmin>>;

/** 認証用のクライアントを紐付けた Agent を登録する。 */
export async function registerAgent(admin: Admin, name: string, clientSettings: Record<string, unknown>) {
  const agent = await admin<{ id: string }>("POST", "/api/admin/v1/agents", { name, kind: "autonomous" });
  const { client } = await admin<{ client: { client_id: string } }>("POST", "/api/admin/v1/clients", clientSettings);
  await admin("POST", `/api/admin/v1/agents/${agent.id}/credentials`, { client_id: client.client_id });
  return { id: agent.id, clientID: client.client_id };
}

export function mcpAssignment(serverID: string, subjectType: "agent" | "user", subjectID: string) {
  return { resource_type: "idmagic_mcp_operation", resource_id: serverID, relation: "use", subject_type: subjectType, subject_id: subjectID };
}

/** 文書の MCP サーバーを登録する。トークンの有効期間は、変更の反映を早く確かめられるよう最短の 60 秒にする。 */
export async function registerDocumentResource(admin: Admin, name: string, resource: string, settings: Record<string, unknown> = {}) {
  return admin<{ id: string }>("POST", "/api/admin/v1/mcp-resource-servers", {
    dpop_bound_access_tokens_required: false, resource, name, scopes: documentScopes, access_token_ttl_seconds: 60, ...settings,
  });
}
