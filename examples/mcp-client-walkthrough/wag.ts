import { constants, createPublicKey, generateKeyPairSync, randomUUID, sign, verify } from "node:crypto";
import { Client, StreamableHTTPClientTransport } from "@modelcontextprotocol/client";
import { createMcpHandler, McpServer } from "@modelcontextprotocol/server";
import * as z from "zod/v4";

type Admin = <T = unknown>(method: string, path: string, body?: unknown) => Promise<T>;
type Check = (step: string, expected: string, observed: string, ok: boolean) => void;
const encode = (value: unknown) => Buffer.from(JSON.stringify(value)).toString("base64url");

export async function demonstrateWag(realm: string, tls: { cert: string; key: string }, admin: Admin, check: Check) {
  const pair = generateKeyPairSync("ec", { namedCurve: "prime256v1" });
  const jwks = { keys: [{ ...pair.publicKey.export({ format: "jwk" }), kid: "wag-demo", alg: "ES256", use: "sig" }] };
  const providerIssuer = "https://wag-demo.example.test";
  const scope = "tools:read";
  const subject = "workload/demo";
  const remote = (url: string | URL | Request, init: RequestInit = {}) => fetch(url, { ...init, tls: { ca: tls.cert } } as RequestInit);
  const keysResponse = await remote(`${realm}/jwks`);
  if (!keysResponse.ok) throw new Error("IdMagic の公開鍵を取得できません。");
  const keys = (await keysResponse.json()) as { keys: (JsonWebKey & { kid: string })[] };
  let resource = "";
  let calls = 0;
  const handler = createMcpHandler(() => {
    const server = new McpServer({ name: "wag-demo", version: "1.0.0" });
    server.registerTool("read_document", { title: "文書の閲覧", inputSchema: z.object({}) }, async () => {
      calls++;
      return { content: [{ type: "text", text: "WAG で許可した文書を閲覧しました。" }] };
    });
    return server;
  }, { legacy: "reject" });
  const server = Bun.serve({
    hostname: "127.0.0.1", port: 0, tls, idleTimeout: 0,
    async fetch(request) {
      try {
        const token = request.headers.get("Authorization")?.match(/^Bearer (.+)$/)?.[1];
        if (!token) return new Response("unauthorized", { status: 401 });
        const parts = token.split(".");
        if (parts.length !== 3) return new Response("unauthorized", { status: 401 });
        const header = JSON.parse(Buffer.from(parts[0], "base64url").toString());
        const matching = keys.keys.filter((key) => key.kid === header.kid);
        if (header.alg !== "PS256" || matching.length !== 1) return new Response("unauthorized", { status: 401 });
        const key = createPublicKey({ key: matching[0], format: "jwk" });
        if (!verify("sha256", Buffer.from(`${parts[0]}.${parts[1]}`), { key, padding: constants.RSA_PKCS1_PSS_PADDING, saltLength: 32 }, Buffer.from(parts[2], "base64url"))) return new Response("unauthorized", { status: 401 });
        const claims = JSON.parse(Buffer.from(parts[1], "base64url").toString());
        const aud = Array.isArray(claims.aud) ? claims.aud : [claims.aud];
        if (header.typ !== "at+jwt" || claims.iss !== realm || aud.length !== 1 || aud[0] !== resource || typeof claims.exp !== "number" || claims.exp <= Date.now() / 1000 || !claims.sub?.startsWith("wag:") || claims.scope !== scope) return new Response("forbidden", { status: 403 });
        return handler.fetch(request);
      } catch { return new Response("unauthorized", { status: 401 }); }
    },
  });
  resource = `https://localhost:${server.port}/mcp`;
  const base = "/api/admin/v1/workload-identity";
  function assertion() {
    const now = Math.floor(Date.now() / 1000);
    const input = `${encode({ alg: "ES256", typ: "oauth-wag+jwt", kid: "wag-demo" })}.${encode({ iss: providerIssuer, sub: subject, aud: realm, iat: now, exp: now + 45, jti: randomUUID(), workspace: "demo", scope })}`;
    return `${input}.${sign("sha256", Buffer.from(input), { key: pair.privateKey, dsaEncoding: "ieee-p1363" }).toString("base64url")}`;
  }
  async function exchange() {
    return remote(`${realm}/token`, {
      method: "POST", headers: { "Content-Type": "application/x-www-form-urlencoded" },
      body: new URLSearchParams({ grant_type: "urn:ietf:params:oauth:grant-type:jwt-bearer", assertion: assertion(), resource, scope }),
    });
  }
  const client = new Client({ name: "external-workload-demo", version: "1.0.0" }, { versionNegotiation: { mode: { pin: "2026-07-28" } } });
  try {
    const app = await admin<{ client_id: string }>("POST", "/api/admin/v1/applications", { name: "WAG demo resource", type: "service" });
    const server = await admin<{ id: string }>("POST", "/api/admin/v1/mcp-resource-servers", { dpop_bound_access_tokens_required: false, name: "WAG demo MCP", resource, scopes: [scope] });
    await admin("POST", "/api/admin/v1/mcp-gateways", { name: "WAG demo Gateway", hosting: "self_hosted", client_id: app.client_id, upstreams: [{ path: "wag", resource_server_id: server.id }] });
    await admin("PUT", `${base}/wag-settings`, { enabled: true });
    const provider = await admin<{ id: string }>("POST", `${base}/wag-providers`, {
      name: "WAG demo issuer", issuer: providerIssuer, jwks,
      policies: [{ resource, scopes: [scope], default_scopes: [scope], claims: [{ name: "workspace", value: "demo" }] }],
    });
    const response = await exchange();
    const token = await response.json() as { access_token?: string; token_type?: string; refresh_token?: string };
    check("WAG の交換", "Bearer、更新トークンなし", `HTTP ${response.status}`, response.ok && typeof token.access_token === "string" && token.token_type === "Bearer" && token.refresh_token === undefined);
    if (!token.access_token) throw new Error("WAG の交換でトークンが発行されませんでした。");
    const unauthenticated = await remote(resource, { method: "POST", body: "{}" });
    check("MCP の無認証拒否", "401", String(unauthenticated.status), unauthenticated.status === 401);
    const transport = new StreamableHTTPClientTransport(new URL(resource), {
      fetch: (url, init = {}) => {
        const headers = new Headers(init.headers);
        headers.set("Authorization", `Bearer ${token.access_token}`);
        return remote(url, { ...init, headers });
      },
    });
    await client.connect(transport);
    const tools = await client.listTools();
    const result = await client.callTool({ name: "read_document", arguments: {} });
    check("MCP の操作", "read_document を一回実行", JSON.stringify(result), tools.tools.some((tool) => tool.name === "read_document") && !result.isError && calls === 1);
    await admin("PATCH", `${base}/wag-providers/${provider.id}`, { enabled: false });
    const rejected = await exchange();
    const rejection = await rejected.json() as { access_token?: string; error?: string };
    check("無効化後の新しい WAG", "400、トークンなし", `HTTP ${rejected.status} ${rejection.error}`, rejected.status === 400 && rejection.access_token === undefined);
    const audit = await admin("GET", "/api/admin/v1/audit-events?type=WorkloadAuthorizationGrantExchanged");
    const recorded = JSON.stringify(audit);
    check("交換の監査", "登録、外部主体、宛先、スコープ、成功と拒否", "WorkloadAuthorizationGrantExchanged", [provider.id, subject, resource, scope, "issued", "denied"].every((value) => recorded.includes(value)) && !recorded.includes(token.access_token));
    console.log(`管理した発行元: ${provider.id}\n外部主体: ${subject}\nMCP リソース: ${resource}\n監査: WorkloadAuthorizationGrantExchanged（issued と denied）`);
  } finally {
    await client.close();
    await handler.close();
    await server.stop(true);
  }
}
