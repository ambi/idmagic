// 実在の AI クライアントと管理画面だけで見せるデモを起動する。手順は docs/development/ai-agents/demo.md に書いてある。
// 再現試験と同じ部品で使い捨ての環境を作り、Claude Code に読み取りだけを割り当てたところで人に渡す。
import { rmSync } from "node:fs";
import { join, resolve } from "node:path";
import {
  adminPassword, adminUser, adminUserID, authorizeAsUser, cleanUp, clientSecret, connectAdmin, documentScopes, freePort, mcpAssignment, onCleanup,
  registerAgent, registerDocumentResource, requireFreePort, spawnIdmagic, spawnLogged, waitUntilServing, workDir,
} from "./stack.ts";

// UI は `mise run dev`（5173）と分ける。Gateway は、シードの「MCP Gateway」のリダイレクト URI が決めるポートを使う。
const uiPort = 5180;
const gatewayPort = 8090;
const upstreamPort = 8091;
const claudeCodeMetadataURL = "https://claude.ai/oauth/claude-code-client-metadata";

const root = resolve(import.meta.dir, "../..");
const origin = `http://localhost:${uiPort}`;
const realm = `${origin}/realms/default`;
const gatewayOrigin = `http://localhost:${gatewayPort}`;
const gatewayAdmin = `${gatewayOrigin}/t/default/admin`;
const resource = `${gatewayOrigin}/t/default/mcp/docs`;

/** 管理画面と DB を持つ Gateway と文書の MCP サーバーを起動し、MCP サーバーへ届いた呼び出しを端末に示す。 */
function spawnGateway() {
  const logFile = join(workDir, "gateway.log");
  const child = Bun.spawn(["bash", "scripts/dev-mcp-gateway.sh"], {
    cwd: root, stdout: "pipe", stderr: Bun.file(`${logFile}.err`),
    env: { ...process.env, REALM_URL: realm, GATEWAY_PORT: String(gatewayPort), SAMPLE_PORT: String(upstreamPort), DEMO_CLIENT_SECRET: clientSecret },
  });
  onCleanup(async () => {
    child.kill();
    await child.exited;
  });
  (async () => {
    let rest = "";
    for await (const chunk of child.stdout.pipeThrough(new TextDecoderStream())) {
      const lines = (rest + chunk).split("\n");
      rest = lines.pop() ?? "";
      for (const line of lines) if (line.startsWith("executed: ")) console.log(line);
    }
  })();
  return { child, logFile };
}

/** Gateway の管理画面にログインし、画面と同じ API で、文書の MCP サーバーとツールのポリシーを登録する。 */
async function registerUpstream() {
  const visit = (url: string, init: RequestInit = {}) => fetch(url, { redirect: "manual", ...init });
  const cookies = (response: Response) => response.headers.getSetCookie().map((line) => line.split(";")[0]).join("; ");
  const login = await visit(`${gatewayAdmin}/login`);
  const callbackURL = `${gatewayAdmin}/login/callback`;
  const callback = await authorizeAsUser(realm, login.headers.get("Location") ?? "", callbackURL);
  const session = await visit(`${callbackURL}?${callback}`, { headers: { Cookie: cookies(login) } });
  const headers = { Cookie: cookies(session), Origin: gatewayOrigin, "Content-Type": "application/json" };
  const { csrf } = (await (await visit(`${gatewayAdmin}/api/session`, { headers })).json()) as { csrf: string };
  const saved = await visit(`${gatewayAdmin}/api/settings`, {
    method: "PUT",
    headers: { ...headers, "X-CSRF-Token": csrf },
    body: JSON.stringify({
      version: 0,
      settings: {
        upstreams: [{
          path: "docs", upstream: `http://127.0.0.1:${upstreamPort}/`, scopes: documentScopes,
          tools: { read_document: { scopes: ["docs.read"] }, write_document: { scopes: ["docs.write"] }, delete_document: { scopes: ["docs.delete"] } },
        }],
        aggregations: [],
      },
    }),
  });
  if (!saved.ok) throw new Error(`Gateway の設定を保存できません: HTTP ${saved.status} ${await saved.text()}`);
}

async function start() {
  for (const port of [uiPort, gatewayPort, upstreamPort]) requireFreePort(port);
  const apiPort = freePort();
  const idmagic = await spawnIdmagic(apiPort, origin);
  const ui = spawnLogged("ui", ["bun", "./node_modules/vite/bin/vite.js", "--bypass-lock"], {
    VITE_DEV_PORT: String(uiPort), VITE_API_TARGET: `http://127.0.0.1:${apiPort}`,
  }, resolve(root, "idmagic/frontend"));
  await waitUntilServing(idmagic, `http://127.0.0.1:${apiPort}/realms/default/.well-known/openid-configuration`);
  await waitUntilServing(ui, `${realm}/.well-known/openid-configuration`);
  const gateway = spawnGateway();
  const admin = await connectAdmin(realm);
  const server = await registerDocumentResource(admin, "docs", resource);
  // 管理画面を開くと IdMagic のログインへ移るので、応答が 200 になる時点で、IdMagic にも届いている。
  await waitUntilServing(gateway, gatewayAdmin);
  await registerUpstream();

  // ユーザーには更新まで割り当てる。エージェントの割り当て一つを変えるだけで、できることが変わる。
  const agent = await registerAgent(admin, "Claude Code", {
    client_id_metadata_document: claudeCodeMetadataURL, scope: ["openid", "profile", "offline_access", ...documentScopes].join(" "),
  });
  await admin("POST", "/api/admin/v1/mcp-assignments", {
    writes: [
      { ...mcpAssignment(server.id, "user", adminUserID), scopes: ["docs.read", "docs.write"] },
      { ...mcpAssignment(server.id, "agent", agent.id), scopes: ["docs.read"] },
    ],
  });
  console.log(`
デモの準備ができました。手順は docs/development/ai-agents/demo.md にあります。

  Claude Code に追加：       claude mcp add --transport http docs ${resource}
  IdMagic の割り当ての画面： ${realm}/admin/mcp-resource-servers/${server.id}/assignments
  Gateway のポリシーの画面： ${gatewayAdmin}/servers/docs
  ログイン（どちらも）：     ${adminUser} / ${adminPassword}

Ctrl-C で終了し、データをすべて消します。
`);
  return Promise.race([idmagic, ui, gateway].map(async ({ child, logFile }) => {
    await child.exited;
    throw new Error(`プロセスが終了しました: ${logFile}`);
  }));
}

const stopped = new Promise<void>((done) => {
  process.on("SIGINT", done);
  process.on("SIGTERM", done);
});
let failed = false;
try {
  await Promise.race([start(), stopped]);
} catch (error) {
  failed = true;
  console.error(error);
  console.error(`ログ: ${workDir}`);
}
await cleanUp();
if (!failed) rmSync(workDir, { recursive: true, force: true });
process.exit(failed ? 1 : 0);
