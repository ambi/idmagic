import { constants, createHash, createPublicKey, generateKeyPairSync, verify, X509Certificate } from "node:crypto";
import { mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";

export const storageFiles = new Map([
  ["project-plan", "プロジェクト計画。第 1 四半期に要件を確定し、第 2 四半期に最初の公開を行う。進捗は隔週の定例で確認する。"],
]);

export const claudeMetadataURL = "https://claude.ai/oauth/claude-code-client-metadata";
export const storageResource = "https://storage.example/mcp";
export const storageScope = "files.read";

function hash(value: string): string {
  return createHash("sha256").update(value).digest("base64url");
}

export async function configureLiveStorage(directory: string, realm: string, ca: string) {
  const pair = generateKeyPairSync("ec", { namedCurve: "prime256v1" });
  const jwk = pair.publicKey.export({ format: "jwk" });
  const jkt = hash(JSON.stringify({ crv: jwk.crv, kty: jwk.kty, x: jwk.x, y: jwk.y }));
  const keyFile = join(directory, "gateway-dpop.pem");
  writeFileSync(keyFile, pair.privateKey.export({ format: "pem", type: "pkcs8" }), { mode: 0o600 });
  const jwksResponse = await fetch(`${realm}/jwks`, { tls: { ca } } as RequestInit);
  if (!jwksResponse.ok) throw new Error("IdMagic の公開鍵を取得できません。");
  const { keys } = await jwksResponse.json() as { keys: (JsonWebKey & { kid: string })[] };
  const seen = new Map<string, number>();

  function authorize(request: Request): boolean {
    try {
      const token = request.headers.get("Authorization")?.match(/^DPoP (\S+)$/i)?.[1];
      const proof = request.headers.get("DPoP");
      if (!token || !proof) return false;
      const [header, body, signature, extra] = token.split(".");
      const tokenHeader = JSON.parse(Buffer.from(header, "base64url").toString());
      const signingKey = keys.find((key) => key.kid === tokenHeader.kid);
      if (extra !== undefined || tokenHeader.typ !== "at+jwt" || tokenHeader.alg !== "PS256" || !signingKey) return false;
      if (!verify("sha256", Buffer.from(`${header}.${body}`), {
        key: createPublicKey({ key: signingKey, format: "jwk" }), padding: constants.RSA_PKCS1_PSS_PADDING, saltLength: 32,
      }, Buffer.from(signature, "base64url"))) return false;
      const claims = JSON.parse(Buffer.from(body, "base64url").toString());
      const now = Math.floor(Date.now() / 1000);
      const audience = Array.isArray(claims.aud) ? claims.aud : [claims.aud];
      if (claims.iss !== realm || audience.length !== 1 || audience[0] !== storageResource ||
          claims.scope !== storageScope || claims.cnf?.jkt !== jkt || !Number.isFinite(claims.exp) || claims.exp <= now) return false;
      const [proofHeader, proofBody, proofSignature, proofExtra] = proof.split(".");
      const proofMetadata = JSON.parse(Buffer.from(proofHeader, "base64url").toString());
      if (proofExtra !== undefined || proofMetadata.typ !== "dpop+jwt" || proofMetadata.alg !== "ES256" ||
          !verify("sha256", Buffer.from(`${proofHeader}.${proofBody}`), {
            key: pair.publicKey, dsaEncoding: "ieee-p1363",
          }, Buffer.from(proofSignature, "base64url"))) return false;
      const { htm, htu, ath, iat, jti } = JSON.parse(Buffer.from(proofBody, "base64url").toString());
      if (htm !== request.method || htu !== storageResource || ath !== hash(token) ||
          !Number.isFinite(iat) || Math.abs(now - iat) > 60 || typeof jti !== "string" || !jti || seen.has(jti)) return false;
      for (const [previous, expires] of seen) if (expires < now) seen.delete(previous);
      seen.set(jti, iat + 60);
      console.log(`共有ストレージがゲートウェイの鍵に束縛されたトークンを受け入れました（残り ${claims.exp - now} 秒）。`);
      return true;
    } catch {
      return false;
    }
  }
  return { keyFile, authorize };
}

type AdminCall = <T = unknown>(method: string, path: string, body?: unknown) => Promise<T>;
type CatalogTool = { name: string; title?: string };
export type LiveDemo = {
  applicationID: string;
  // assignment は、ログインした利用者の所属する Group への、接続先の「読み取りだけ」の段階の割当を表す関係である。
  assignment: Record<string, string>;
};

// configureLiveDemo は接続先の画面と同じ設定を管理 API で行う。ツールを公開し、ログインした利用者を入れた Group に
// 接続先の「読み取りだけ」の段階を割り当て、Claude Code を AI アプリとして登録して接続先に許可する。
export async function configureLiveDemo(admin: AdminCall, serverID: string, name: string, catalog: CatalogTool[]): Promise<LiveDemo> {
  const operationType = "idmagic_mcp_operation";
  const subject = await admin<{ sub: string }>("GET", "/userinfo");
  await admin("PATCH", `/api/admin/v1/mcp-resource-servers/${serverID}`, {
    name,
    access_rules: catalog.map(({name: tool, title}) => ({
      resource_type: operationType,
      relation: "invoke",
      scopes: ["mcp"],
      tool: { name: tool, display_name: title ?? tool, impact: { changes: "none", personal_data: false } },
    })),
  });
  const group = await admin<{ id: string }>("POST", "/api/admin/v1/groups", { name: "storage-readers", member_type: "user" });
  await admin("POST", `/api/admin/v1/groups/${group.id}/members/${subject.sub}`);
  const assignment = { resource_type: operationType, resource_id: serverID, relation: "use_read", subject_type: "group", subject_id: group.id, subject_relation: "member" };
  await admin("POST", "/api/admin/v1/authorization/relation-tuples", { writes: [assignment] });
  const { application } = await admin<{ application: { id: string } }>("POST", "/api/admin/v1/applications", {
    name: "Claude Code", type: "oidc", client_id_metadata_document: claudeMetadataURL, scope: "mcp offline_access",
  });
  await admin("PATCH", `/api/admin/v1/mcp-resource-servers/${serverID}`, { ai_application_ids: [application.id] });
  return { applicationID: application.id, assignment };
}

function shellArg(value: string): string {
  return "'" + value.replaceAll("'", "'\\''") + "'";
}

export function prepareLiveWorkspace(
  directory: string, certificate: string, resource: string, realm: string, applicationID: string,
): string {
  const workspace = join(directory, "workspace");
  mkdirSync(workspace, { mode: 0o700 });
  writeFileSync(join(directory, "mcp-url"), resource);

  const ca = shellArg(join(directory, "localhost.pem"));
  const changeDirectory = `cd ${shellArg(workspace)}`;
  writeFileSync(join(directory, "demo-claude"), [
    "#!/bin/sh", "set -eu", changeDirectory,
    `export CLAUDE_CONFIG_DIR=${shellArg(join(directory, "claude"))} NODE_EXTRA_CA_CERTS=${ca}`,
    'exec claude "$@"', "",
  ].join("\n"), { mode: 0o700 });

  // デモの鍵に対してだけ Chrome の証明書エラーを許容する。一時プロファイルで開く。
  const spki = new X509Certificate(certificate).publicKey.export({ type: "spki", format: "der" });
  const fingerprint = createHash("sha256").update(spki).digest("base64");
  writeFileSync(join(directory, "demo-browser"), [
    "#!/bin/sh", "set -eu",
    'chrome=${CHROME_BIN:-}',
    'if [ -z "$chrome" ]; then',
    '  mac_chrome="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"',
    '  if [ -x "$mac_chrome" ]; then chrome=$mac_chrome',
    '  else chrome=$(command -v google-chrome || command -v chromium || true); fi',
    'fi',
    'if [ -z "$chrome" ]; then echo "Set CHROME_BIN to a Chrome or Chromium executable." >&2; exit 1; fi',
    `exec "$chrome" --user-data-dir=${shellArg(join(directory, "browser"))} --ignore-certificate-errors-spki-list=${shellArg(fingerprint)} ${shellArg(`${realm}/admin/applications/${applicationID}`)}`,
    "",
  ].join("\n"), { mode: 0o700 });
  return shellArg(directory);
}
