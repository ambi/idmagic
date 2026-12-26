# McpGateway

## 責務と境界

利用者の環境で既存の MCP サーバーの手前に置く実行単位 `idmagic-mcp-gateway` として、MCP の要求を解釈し、IdMagic の評価が許可した要求だけを上流へ転送する。
役割は Policy Enforcement Point であり、判断は IdMagic が行う。
IdMagic のサーバーとは別に配布され、別々にバージョンが進む。
このモジュールとサーバーの間の契約は、RFC 9068 のアクセストークン、OpenID の Discovery と JWKS、`POST /resource-access/approval` と RFC 8693 のトークン交換である。
IdMagic の代わりに別の OpenID の IdP のトークンを受け付ける構成では、JWT のアクセストークン、Discovery と JWKS だけを使い、割当はその IdP がスコープとして載せる。
IdMagic 側で提供する[マネージド型 MCP Gateway](../oauth2/features/hosted-mcp.md) は OAuth2 が担当する。
両者は MCP の構文検査、OpenAPI の選択した操作を MCP ツールへ変換する計算と、[UpstreamOAuth](../upstream-oauth/README.md) の接続、資格情報の保管、更新、転送の処理を共用する。
上流と規則は、設定ファイルに書くか、ゲートウェイ自身の DB と管理画面で管理する。
どちらの構成も IdMagic のモジュールの内部と DB に依存しない。
REST API の上流は、配置先の設定で選んだ操作だけを既存の認可と上流の認証を通して実行する。

[OAuth2](../oauth2/README.md) と [AccessControl](../authorization/README.md) が主体、送信者制約、関係を検査し、[Audit](../audit/README.md) が評価の記録を扱う。
TLS の終端や汎用の通信制御は、前段のゲートウェイまたはリバースプロキシが担当する。

## 機能一覧

| 機能 | 内容 |
| --- | --- |
| [MCP Gateway の実行環境](features/runtime.md) | 設定、要求の解釈、評価、下流のトークンの交換、転送、監査ログ、指標 |
| [MCP Gateway の管理](features/management.md) | テナント、管理者のログイン、上流と規則と集約の保存と反映、コネクタと接続の管理 |

## 文書

| 設計領域 | 文書 | 内容 |
| --- | --- | --- |
| アプリケーション設計 | [評価と転送](application.md#評価と転送)、[設定の保存と反映](application.md#設定の保存と反映) | McpGateway の転送と、管理の構成の設計 |

| 文書 | 内容 |
| --- | --- |
| [McpGateway の標準仕様](standards.md) | MCP クライアントへの応答で採用する外部標準仕様 |
| [McpGateway の設計判断](decisions.md) | 運用場所と設定の配信の判断 |
