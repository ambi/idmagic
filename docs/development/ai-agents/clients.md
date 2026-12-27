# AI クライアントの対応表

この文書は、人が使う AI クライアントから、IdMagic が守る MCP サーバーへ接続できるかを、製品ごとに示す。
登録と割り当ての手順は[人が使うエージェント](README.md#人が使うエージェント)に書いてある。

## 概要

- Claude Code、Codex CLI、VS Code は、エージェントの登録画面のボタンで登録でき、割り当てたスコープだけで MCP サーバーを使える。
- Claude Code、Codex CLI、VS Code は、[MCP Gateway](README.md#mcp-gateway) を通しても使える。
- Cursor と Gemini CLI は、管理者がアプリケーションとして登録した `client_id` を設定すれば使える。設定しなければ、IdMagic が MCP サーバー宛てのトークンを発行しない。方法は[登録の条件](#登録の条件)に示す。
- Claude（Desktop と claude.ai）と ChatGPT は、公開された HTTPS の IdMagic が要るため、まだ確かめていない。

## 確認結果

確認日は 2026-12-27、環境は macOS である。
「直接」は、公式の MCP SDK（TypeScript）で作り、IdMagic のトークンを自分で検証する MCP サーバーへの接続を表す。

| クライアント | バージョン | 直接 | MCP Gateway | 登録 |
| --- | --- | --- | --- | --- |
| Claude Code | 2.1.358 | 未確認 | 通った | ボタン |
| Codex CLI | 0.180.0 | 通った | 通った | ボタン |
| VS Code | 1.151.1 | 通った | 通った | ボタン |
| Cursor（CLI） | 2026.12.23 | 未確認 | ログインとツールの一覧まで通った | [登録の条件](#登録の条件) |
| Gemini CLI | 0.74.1 | 未確認 | 通った | [登録の条件](#登録の条件) |
| Claude（Desktop、claude.ai） | — | 未確認 | 未確認 | 未確認 |
| ChatGPT | — | 未確認 | 未確認 | 未確認 |

「通った」は、ログインから `tools/call` の成功までを表す。
VS Code の呼び出しは、GitHub Copilot のモデルではなく、VS Code の拡張機能の API から実行した。
登録がボタンの製品では、エージェントに割り当てていないスコープのツールが、一覧に出ないか、呼び出しで拒否されることも確かめた。

Cursor と Gemini CLI の結果は、アプリケーションとして登録した `client_id` を設定したときのものである。設定しない接続は `access_denied` で拒否される。
Cursor の呼び出しは、Cursor のアカウントがなく未確認である。
Gemini CLI の呼び出しは、決まった応答を返す模擬のモデルで実行した。

Claude Code 以外の製品は、従来のバージョンの MCP で接続する。
後ろの MCP サーバーが 2026-07-28 バージョンだけに対応する場合、これらの製品は Gateway を通しても使えない（[REQ-MCPGATEWAY-042](../../modules/mcp-gateway/features/runtime.md#req-mcpgateway-042-従来のバージョンの要求は同じ判定を通し変えずに上流へ送る)）。

## 認可の要求

| クライアント | `client_id` | リダイレクト先 | `scope` | `resource` |
| --- | --- | --- | --- | --- |
| Claude Code | 公開元のメタデータ文書（CIMD） | `http://localhost:<任意のポート>/callback` | MCP サーバーのスコープと `offline_access` | 送る |
| Codex CLI | CIMD。使えなければ動的登録 | `http://127.0.0.1:<任意のポート>/callback` | 同上 | 送る |
| VS Code | CIMD | `http://127.0.0.1:<ポート>/`。受けられなければ `https://vscode.dev/redirect` | 同上 | 送る |
| Cursor（CLI） | 動的登録 | `http://localhost:8787/callback` | 同上 | 送る |
| Gemini CLI | 動的登録。設定の `clientId` で指定できる | `http://localhost:<任意のポート>/oauth/callback` | 設定の `scopes`。省くと IdMagic のすべてのスコープを要求し、`invalid_scope` で拒否される | 送る |

表のすべてのクライアントが PKCE の `S256` を使う。

## ユーザーが設定する値

`<名前>` は任意の名前、`<URL>` は MCP サーバーの公開 URL である。
Claude Code、Codex CLI、VS Code のコマンドは、管理コンソールの MCP サーバーの詳細からコピーできる。

| クライアント | 設定 |
| --- | --- |
| Claude Code | `claude mcp add --transport http <名前> <URL>` の後に `claude mcp login <名前>` |
| Codex CLI | `codex mcp add <名前> --url <URL>` の後に `codex mcp login <名前>` |
| VS Code | `code --add-mcp '{"name":"<名前>","type":"http","url":"<URL>"}'` の後に、コマンドパレットの「MCP: List Servers」でサーバーを開始する |

## 登録の条件

IdMagic は、エージェントかアプリケーションに結び付いたクライアントにだけ、MCP サーバー宛てのトークンを発行する（[REQ-OAUTH2-147](../../modules/oauth2/features/authorization.md)）。
エージェントとして登録できる公開クライアントは、クライアント ID メタデータ文書（CIMD）を公開しているものに限る（[REQ-OAUTH2-055](../../modules/oauth2/features/token.md)）。

Cursor と Gemini CLI は、確認したバージョンでは自分の CIMD を使わず、動的登録で接続する。
使うには、管理者がアプリケーションとして登録し、使うユーザーを割り当てる。
登録では、クライアントの種類を公開、認証の方式を `none` にし、グラントに認可コードとリフレッシュトークン、スコープに `openid` と `offline_access`、リダイレクト URI に次の値を指定する。

| クライアント | リダイレクト URI | `client_id` の設定 |
| --- | --- | --- |
| Cursor | `http://localhost:8787/callback` と `cursor://anysphere.cursor-mcp/oauth/callback` | `.cursor/mcp.json` のサーバーの `auth` に `CLIENT_ID` と `scopes` |
| Gemini CLI | `http://localhost:7777/oauth/callback` | `settings.json` のサーバーの `oauth` に `clientId`、`redirectUri`、`scopes` |

この方法では、スコープがユーザーの割り当てだけで決まり、エージェントの割り当てでは絞れない。
エージェントとして絞るには、会社がリダイレクト先を書いた CIMD を HTTPS で公開し、その URL をエージェントとして登録する。この方法はまだ確かめていない。

## トークンの更新

Gemini CLI は、アクセストークンの期限の 5 分前から更新を始める。
MCP サーバーのトークンの有効期間を 5 分以下にすると、呼び出しのたびに更新する。60 秒にした確認では更新に失敗し、ログインからやり直しになった。デフォルトの 600 秒では失敗しなかった。
