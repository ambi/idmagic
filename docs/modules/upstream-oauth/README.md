# UpstreamOAuth

## 責務と境界

[McpGateway](../mcp-gateway/README.md) だけが使う部品であり、IdMagic の API には含まれない。
利用者が外部サービスへ与えた OAuth のトークンを暗号化して保管し、更新し、Gateway が許可した本人の要求を上流へ転送する。

本人のログインのためのフェデレーションは [Authentication](../authentication/README.md) が扱う。
IdMagic が発行するトークンと接続先の割当は [OAuth2](../oauth2/README.md) が管理する。

Gateway の JWT 検証が確認した主体を受け取る。
同じ発行者の本人の接続とコネクタの規則と更新を確認して上流の応答を開く。
Gateway 専用の PostgreSQL と、配置先の鍵セットまたは OpenBao Transit を使う。
資格情報は返さず、MCP の要求は上流の 401 を理由に再送しない。
本人の接続不足、再認可の必要、上流による資格情報の拒否を区別して Gateway へ返す。
Gateway は本人向け画面の URL を案内し、連携はその画面の対話セッションの本人だけが開始する。
接続画面は、OIDC の RP として IdMagic か、[管理の構成](../mcp-gateway/features/management.md)ではテナントの IdP を使う。
IdMagic の本人の状態変更は RISC の SET で受け、保存した接続へ反映する。
別の IdP の本人の接続は、本人か管理者が解除する。
上流の 401 だけでは失効と設定不備を区別できないため、接続の状態は変更しない。

## 機能一覧

| 機能 | 内容 |
| --- | --- |
| [コネクタの管理](features/connector.md) | 管理者によるコネクタの検出、自動登録、作成、更新、無効化、削除 |
| [接続](features/connection.md) | 本人による連携、一覧、解除と、保管の暗号化 |
| [代理実行](features/execution.md) | 認可の評価、外向きの要求の制限、更新と再認可 |

## 文書

| 設計領域 | 文書 | 内容 |
| --- | --- | --- |
| データ設計 | [UpstreamOAuth のデータ](data.md#集約) | Aggregate とその関係 |
| セキュリティ設計 | [代理実行](features/execution.md#セキュリティ上の考慮) | 認可の論理積と外向きの制限 |

| 文書 | 内容 |
| --- | --- |
| [UpstreamOAuth の用語集](glossary.md) | このモジュールでの語義 |
| [設計判断](decisions.md) | 代替案を比べた重要な判断 |
| [リスク](risks.md) | 受容したリスク |
