// 手順書の操作を、実在のクライアント、改修していない MCP サーバー、idmagic-mcp-gateway、IdMagic で順に再現する。
// IdMagic へは公開の管理 API とプロトコルのエンドポイントだけを使う。
// 使い方：IDMAGIC_BIN と MCP_GATEWAY_BIN に実行ファイルを指定して `bun run walkthrough.ts` を実行する。
import { rmSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import {
  type Client, createPrivateKeyJwtAuth, type OAuthClientProvider, type OAuthDiscoveryState, StreamableHTTPClientTransport, UnauthorizedError,
} from "@modelcontextprotocol/client";
import { connectAgent, newClient } from "./agent.ts";
import { generateAgentKey } from "./keygen.ts";
import { startDocumentServer } from "./server.ts";
import {
  type Admin, adminUserID, authorizeAsUser, cleanUp, connectAdmin, documentScopes, freePort, mcpAssignment, onCleanup, registerAgent,
  registerDocumentResource, required, spawnIdmagic, spawnLogged, waitUntilServing, workDir,
} from "./stack.ts";

type Check = { step: string; expected: string; observed: string; ok: boolean };
const checks: Check[] = [];
function check(step: string, expected: string, observed: string, ok: boolean) {
  checks.push({ step, expected, observed, ok });
  console.log(`${ok ? "ok  " : "FAIL"} ${step}: ${observed}`);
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
  onCleanup(() => server.stop(true));
  return server;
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

/**
 * ユーザーのログインと同意で動くエージェントの割り当てを、読み取り、更新の追加、取り消しの順に変え、つなぎ直した結果を確かめる。
 * デモ (demo.ts) が人に見せる流れと同じである。Claude Code は公開クライアントだが、その登録には公開された HTTPS の文書が要るので、
 * ここでは鍵で認証するクライアントを使う。
 */
async function checkDelegatedAgent({ realm, ca, admin, resource, serverID, upstream }: {
  realm: string; ca: string; admin: Admin; resource: string; serverID: string; upstream: { calls: string[] };
}) {
  const redirectURI = "http://127.0.0.1/callback";
  const { privateJwk, publicJwk } = await generateAgentKey();
  const agent = await registerAgent(admin, "社員のアシスタント", {
    client_name: "社員のアシスタント", client_type: "confidential", redirect_uris: [redirectURI], grant_types: ["authorization_code"],
    token_endpoint_auth_method: "private_key_jwt", jwks: { keys: [publicJwk] }, fapi_profile: "none",
  });
  const assignment = mcpAssignment(serverID, "agent", agent.id);
  const assign = (scopes: string[]) => admin("POST", "/api/admin/v1/mcp-assignments", { writes: [{ ...assignment, scopes }] });

  /** 保存したトークンのないクライアントとしてつなぎ、IdMagic がコールバックへ返したエラーがあればそれを返す。 */
  const reconnect = async (legacy = false): Promise<{ client?: Client; error?: string }> => {
    let tokens: Awaited<ReturnType<OAuthClientProvider["tokens"]>>;
    let discovery: OAuthDiscoveryState | undefined;
    let verifier = "";
    let authorizationURL = "";
    const authProvider: OAuthClientProvider = {
      redirectUrl: redirectURI,
      clientMetadata: { redirect_uris: [redirectURI] },
      clientInformation: () => ({ client_id: agent.clientID }),
      tokens: () => tokens,
      saveTokens: (value) => { tokens = value; },
      discoveryState: () => discovery,
      saveDiscoveryState: (value) => { discovery = value; },
      codeVerifier: () => verifier,
      saveCodeVerifier: (value) => { verifier = value; },
      redirectToAuthorization: (url) => { authorizationURL = url.toString(); },
      addClientAuthentication: createPrivateKeyJwtAuth({
        issuer: agent.clientID, subject: agent.clientID, privateKey: privateJwk as Record<string, unknown>, alg: "PS256", audience: realm,
      }),
    };
    const transport = () => new StreamableHTTPClientTransport(new URL(resource), { authProvider, fetch: recordingFetch(ca, []) });
    const first = transport();
    try {
      await newClient(legacy).connect(first);
      throw new Error("ログインの前に接続できました。");
    } catch (error) {
      if (!(error instanceof UnauthorizedError)) throw error;
    }
    const callback = await authorizeAsUser(realm, authorizationURL, redirectURI, ca);
    const error = callback.get("error");
    if (error) return { error };
    await first.finishAuth(callback);
    const client = newClient(legacy);
    await client.connect(transport());
    onCleanup(() => client.close());
    return { client };
  };
  const toolNames = async (client?: Client) => (await client?.listTools())?.tools.map((tool) => tool.name).join(", ") ?? "";
  const write = { name: "write_document", arguments: { document_id: "team-notes", body: "議事録" } };

  await admin("POST", "/api/admin/v1/mcp-assignments", {
    writes: [{ ...mcpAssignment(serverID, "user", adminUserID), scopes: ["docs.read", "docs.write"] }],
  });
  await assign(["docs.read"]);
  const reader = (await reconnect()).client;
  const read = await outcome(async () => reader?.callTool({ name: "read_document", arguments: { document_id: "handbook" } }));
  const readerTools = await toolNames(reader);
  check("ユーザーのログインと読み取り", "ログインと同意でつながって文書を読め、一覧に更新のツールがない",
    `${read}; tools=${readerTools}`, read === "ok" && upstream.calls.at(-1) === "read_document handbook" && readerTools === "read_document");

  const legacy = (await reconnect(true)).client;
  const legacyRead = await outcome(async () => legacy?.callTool({ name: "read_document", arguments: { document_id: "handbook" } }));
  const legacyTools = await toolNames(legacy);
  const before = upstream.calls.length;
  const legacyWrite = await outcome(async () => legacy?.callTool(write));
  check("従来のバージョンのクライアント", "initialize で始めるクライアントも同じ範囲に絞られ、更新は上流へ届かない",
    `version=${legacy?.getNegotiatedProtocolVersion()}; read=${legacyRead}; tools=${legacyTools}; write=${legacyWrite.split("\n")[0]}`,
    legacyRead === "ok" && legacyTools === "read_document" && legacyWrite !== "ok" && upstream.calls.length === before);

  await assign(["docs.read", "docs.write"]);
  const writer = (await reconnect()).client;
  const writerTools = await toolNames(writer);
  const written = await outcome(async () => writer?.callTool(write));
  check("更新の割り当ての追加", "つなぎ直すと一覧に更新のツールが加わり、更新が上流で実行される",
    `${written}; tools=${writerTools}`, written === "ok" && upstream.calls.at(-1) === "write_document team-notes" && writerTools.split(", ").includes("write_document"));

  await admin("POST", "/api/admin/v1/mcp-assignments", { deletes: [assignment] });
  const refused = await reconnect();
  check("割り当ての取り消し", "つなぎ直すと、IdMagic が認可を拒否する", `error=${refused.error}`, refused.client === undefined && refused.error === "access_denied");
}

async function main() {
  const tls = await selfSignedCertificate();

  // 1. IdMagic を https の発行者で起動する。
  const apiPort = freePort();
  const idmagicFront = tlsFront(tls, `http://127.0.0.1:${apiPort}`);
  const origin = `https://localhost:${idmagicFront.port}`;
  const realm = `${origin}/realms/default`;
  const idmagic = await spawnIdmagic(apiPort, origin);
  await waitUntilServing(idmagic, `${realm}/.well-known/openid-configuration`, tls.cert);

  // 2. 管理者としてログインする。以降の設定は管理画面と同じ管理 API で行う。
  const admin = await connectAdmin(realm, tls.cert);

  // 3. 改修していない MCP サーバーを起動する。
  const upstream = startDocumentServer();
  onCleanup(() => upstream.stop());

  // 4. 接続先を登録し、Gateway のクライアントでゲートウェイを起動する。
  // ツールに必要なスコープは Gateway の規則が持ち、IdMagic へは送らない。
  const gatewayPort = freePort();
  const gatewayFront = tlsFront(tls, `http://127.0.0.1:${gatewayPort}`);
  const resource = `https://localhost:${gatewayFront.port}/mcp`;
  const gatewayClient = await admin<{ client_id: string; client_secret: string }>("POST", "/api/admin/v1/applications", { name: "文書 MCP Gateway", type: "service" });
  const server = await registerDocumentResource(admin, "文書 MCP", resource, { client_id: gatewayClient.client_id });
  const secretFile = join(workDir, "gateway-secret");
  writeFileSync(secretFile, `${gatewayClient.client_secret}\n`, { mode: 0o600 });
  const configFile = join(workDir, "gateway.yaml");
  writeFileSync(configFile, [
    `listen: 127.0.0.1:${gatewayPort}`,
    "upstreams:",
    `  - resource: ${resource}`,
    `    upstream: ${upstream.url}`,
    `    scopes: [${documentScopes.join(", ")}]`,
    "    rules:",
    "      tools:",
    "        read_document: { scopes: [docs.read] }",
    "        write_document:",
    "          scopes: [docs.write]",
    "          deny_when: 'arguments.document_id == \"handbook\"'",
    "        publish_document: { scopes: [docs.write], require_approval: true }",
    "        delete_document: { scopes: [docs.delete] }",
    "idmagic:",
    `  realm_url: ${realm}`,
    `  ca_file: ${tls.certFile}`,
    `  client_id: "${gatewayClient.client_id}"`,
    `  client_secret_file: ${secretFile}`,
    "",
  ].join("\n"), { mode: 0o600 });
  await waitUntilServing(spawnLogged("gateway", [required("MCP_GATEWAY_BIN"), "--config", configFile], {}),
    `https://localhost:${gatewayFront.port}/.well-known/oauth-protected-resource/mcp`, tls.cert);

  // 5. Agent を登録し、公開鍵で認証するクライアントを紐付け、接続先の閲覧と更新のスコープだけを割り当てる。
  const { privateJwk, publicJwk } = await generateAgentKey();
  const agent = await registerAgent(admin, "文書アシスタント", {
    client_name: "文書アシスタント", client_type: "confidential", redirect_uris: [], grant_types: ["client_credentials"],
    token_endpoint_auth_method: "private_key_jwt", jwks: { keys: [publicJwk] }, fapi_profile: "none",
  });
  const assignment = mcpAssignment(server.id, "agent", agent.id);
  const readAndWrite = { ...assignment, scopes: ["docs.read", "docs.write"] };
  await admin("POST", "/api/admin/v1/mcp-assignments", { writes: [readAndWrite] });

  // 6. 実在のクライアントで接続する。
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
      url: resource, clientId: agent.clientID, privateKey: privateJwk, issuer: realm, fetch: agentFetch,
    });
    onCleanup(() => connected.close());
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
  const forbidden = await callAndObserve("割当に含まれない操作", "delete_document", false, "割り当てていないスコープが要る削除は 403 で止まり、上流へ届かない", true);
  // REQ-MCPGATEWAY-019：スコープの不足は insufficient_scope の 403 になる。SDK はスコープを足して取り直すが、
  // IdMagic が割当に絞るので、取り直したトークンにも削除のスコープは載らない。
  const scopeChallenge = forbidden?.wwwAuthenticate ?? "";
  check("403 への応答", "insufficient_scope と必要なスコープを示し、取り直しても権限は広がらない",
    `HTTP ${forbidden?.status}; ${scopeChallenge}`,
    forbidden?.status === 403 && scopeChallenge.includes('error="insufficient_scope"') && scopeChallenge.includes('scope="docs.delete"'));
  await callAndObserve("条件の拒否", "write_document", false, "割り当てていても、条件が真なら 403 で止まり、上流へ届かない");
  const approval = await callAndObserve("承認が必要な操作", "publish_document", false, "人の承認が必要な操作は安全側で止まり、上流へ届かない");
  // REQ-MCPGATEWAY-003：承認の不足は、取得すべき明細を示す insufficient_authorization の 403 になる。
  const challenge = approval?.wwwAuthenticate ?? "";
  const challengeError = /error="([^"]*)"/.exec(challenge)?.[1];
  const remediation = challenge.includes("authorization_remediation=");
  check("承認が必要な操作の応答", "承認の不足を 403 と insufficient_authorization で示す",
    `HTTP ${approval?.status}; error=${challengeError}; authorization_remediation=${remediation}`,
    approval?.status === 403 && challengeError === "insufficient_authorization" && remediation);

  // 7. 割当を縮小する。既発行のトークンは変わらず、新しいトークンからスコープが絞られる。
  await callAndObserve("変更の許可", "write_document", true, "条件で拒否していない文書の更新が上流で実行される", false, "project-plan");
  await admin("POST", "/api/admin/v1/mcp-assignments", { writes: [{ ...assignment, scopes: ["docs.read"] }] });
  await callAndObserve("縮小前のトークン", "write_document", true, "既発行のトークンは期限まで変更のスコープを保つ", false, "project-plan");
  const issuedBefore = issuedTokens.length;
  client = await openAgent();
  const narrowed = issuedTokens.at(-1)!;
    check("縮小後の発行", "新しいトークンは閲覧のスコープだけを持つ", `scope=${narrowed.scope}`,
    issuedTokens.length === issuedBefore + 1 && narrowed.scope === "docs.read");
  await callAndObserve("縮小後の閲覧", "read_document", true, "新しいトークンでも閲覧は実行される");
  const narrowedCall = await callAndObserve("縮小後の変更", "write_document", false, "新しいトークンの変更は 403 で止まり、上流へ届かない", true, "project-plan");
  check("縮小後の拒否理由", "変更のスコープ不足を示す", `HTTP ${narrowedCall?.status}; ${narrowedCall?.wwwAuthenticate}`,
    narrowedCall?.status === 403 && (narrowedCall.wwwAuthenticate ?? "").includes('scope="docs.write"'));
  await admin("POST", "/api/admin/v1/mcp-assignments", { deletes: [assignment] });
  const refusedBefore = executed();
  const failuresBefore = tokenFailures.length;
  const issuedBeforeRevocation = issuedTokens.length;
  const revoked = await outcome(openAgent);
  const revokedFailure = tokenFailures.at(-1);
  check("全撤回後の発行", "割当がなければトークンの発行を invalid_scope で拒否し、上流へ届かない",
    `${revoked.split("\n")[0]}; token HTTP ${revokedFailure?.status}; error=${revokedFailure?.error}`,
    revoked !== "ok" && tokenFailures.length > failuresBefore && revokedFailure?.status === 400 && revokedFailure.error === "invalid_scope" && issuedTokens.length === issuedBeforeRevocation && executed() === refusedBefore);
  await admin("POST", "/api/admin/v1/mcp-assignments", { writes: [readAndWrite] });
  client = await openAgent();
  await callAndObserve("割当の再付与", "read_document", true, "割当を戻して得た新しいトークンでは再び実行される");

  // 8. Agent が有効なまま期限切れを検査し、新しいトークンで通ることを確かめてから停止の反映を検査する。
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
  // 期限を待つ間に、人が使うエージェントの流れを確かめる。
  await Promise.all([
    Bun.sleep(Math.max(0, remaining) + 1000),
    checkDelegatedAgent({ realm, ca: tls.cert, admin, resource, serverID: server.id, upstream }),
  ]);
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
try {
  await main();
} catch (error) {
  failed = true;
  console.error(error);
  console.error(`ログ: ${workDir}`);
} finally {
  await cleanUp();
}
const failures = checks.filter((c) => !c.ok);
console.log(`\n${checks.length - failures.length}/${checks.length} checks passed`);
for (const f of failures) console.log(`FAIL ${f.step}: expected ${f.expected}; observed ${f.observed}`);
if (failed || failures.length > 0) {
  console.log(`ログ: ${workDir}`);
  process.exit(1);
}
rmSync(workDir, { recursive: true, force: true });
