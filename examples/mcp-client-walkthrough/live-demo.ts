import { createHash, X509Certificate } from "node:crypto";
import { mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";

export const releaseDocuments = new Map([
  ["release-runbook", "リリース手順。ステージングでマイグレーションを試す。17:00 に一次担当がバックアップを確認する。公開後 15 分間はエラー率を監視する。"],
  ["other-team-runbook", "別チームの非公開手順。架空のデモデータ。"],
  ["release-draft-old", "破棄予定のリリース下書き。架空のデモデータ。"],
]);

type AdminCall = <T = unknown>(method: string, path: string, body?: unknown) => Promise<T>;
type CatalogTool = { name: string; title?: string };
type PublishedRule = { tool: { name: string; assignment_resource_id: string } };

export async function configureLiveDemo(admin: AdminCall, serverID: string, name: string, catalog: CatalogTool[], callbackPort: number): Promise<string> {
  const operationType = "idmagic_mcp_operation";
  const detailType = "document_deletion";
  const subject = await admin<{ sub: string }>("GET", "/userinfo");
  const published = await admin<{ access_rules: PublishedRule[] }>("PATCH", `/api/admin/v1/mcp-resource-servers/${serverID}`, {
    name,
    access_rules: catalog.map(({name: tool, title}) => ({
      resource_type: operationType,
      relation: "invoke",
      scopes: ["mcp"],
      tool: { name: tool, display_name: title ?? tool, resource_id_argument: tool === "read_document" ? "document_id" : undefined },
      ...(tool === "delete_document" ? { requires_approved_operation: true, authorization_detail_type: detailType } : {}),
    })),
  });
  const assignment = (tool: string): string => {
    const id = published.access_rules.find((rule) => rule.tool.name === tool)?.tool.assignment_resource_id;
    if (!id) throw new Error(`操作の割当先がありません: ${tool}`);
    return id;
  };
  const read = assignment("read_document");
  const remove = assignment("delete_document");
  await admin("POST", "/api/admin/v1/authorization/relation-tuples", {
    writes: [read, `${read}/release-runbook`, remove].map((id) => ({
      resource_type: operationType, resource_id: id, relation: "invoke", subject_type: "user", subject_id: subject.sub,
    })),
  });
  await admin("POST", "/api/admin/v1/authorization-detail-types", {
    type: detailType,
    description: "リリース下書きの削除",
    display_template: "{fields.document_id} を削除する",
    impact: { changes: "irreversible", personal_data: false },
    schema: { rules: [
      { name: "actions", semantics: "set", required: true },
      { name: "locations", semantics: "set", required: true },
      { name: "identifier", semantics: "exact" },
      { name: "document_id", semantics: "exact", required: true },
    ] },
  });
  // Claude Code は localhost のコールバックを使うので、デモが用意したポートまで登録する。
  const { client } = await admin<{ client: { client_id: string } }>("POST", "/api/admin/v1/clients", {
    client_name: "Claude Code リリース準備デモ",
    client_type: "public",
    redirect_uris: [`http://localhost:${callbackPort}/callback`],
    grant_types: ["authorization_code", "refresh_token"],
    token_endpoint_auth_method: "none",
    require_pkce: true,
    scope: "mcp offline_access",
  });
  return client.client_id;
}

function shellArg(value: string): string {
  return "'" + value.replaceAll("'", "'\\''") + "'";
}

export function prepareLiveWorkspace(
  directory: string, certificate: string, resource: string, realm: string, serverID: string,
  clientId: string, callbackPort: number,
): string {
  const codexHome = join(directory, "codex");
  const workspace = join(directory, "workspace");
  mkdirSync(codexHome, { mode: 0o700 });
  mkdirSync(workspace, { mode: 0o700 });
  writeFileSync(join(directory, "claude-mcp.json"), JSON.stringify({
    type: "http", url: resource, oauth: { scopes: "mcp", clientId, callbackPort },
  }));
  writeFileSync(join(codexHome, "config.toml"), [
    'cli_auth_credentials_store = "file"',
    'mcp_oauth_credentials_store = "file"',
    "[features]",
    "mcp_2026_07_28 = true",
    '[mcp_servers.release-demo]',
    `url = ${JSON.stringify(resource)}`,
    'scopes = ["mcp"]',
    "",
  ].join("\n"), { mode: 0o600 });

  const ca = shellArg(join(directory, "localhost.pem"));
  const changeDirectory = `cd ${shellArg(workspace)}`;
  writeFileSync(join(directory, "demo-claude"), [
    "#!/bin/sh", "set -eu", changeDirectory,
    `export CLAUDE_CONFIG_DIR=${shellArg(join(directory, "claude"))} NODE_EXTRA_CA_CERTS=${ca}`,
    'exec claude "$@"', "",
  ].join("\n"), { mode: 0o700 });
  writeFileSync(join(directory, "demo-codex"), [
    "#!/bin/sh", "set -eu", changeDirectory,
    `export CODEX_HOME=${shellArg(codexHome)} CODEX_CA_CERTIFICATE=${ca}`,
    'exec codex "$@"', "",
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
    `exec "$chrome" --user-data-dir=${shellArg(join(directory, "browser"))} --ignore-certificate-errors-spki-list=${shellArg(fingerprint)} ${shellArg(`${realm}/admin/mcp-resource-servers/${serverID}/access`)}`,
    "",
  ].join("\n"), { mode: 0o700 });
  return shellArg(directory);
}
