# TokenVault

## 責務と境界

利用者が外部サービスへ与えた OAuth のトークンを暗号化して保管し、更新し、代行トークンを持つ Agent の要求を評価して、Vault が代理で外部 API を呼ぶ。
Agent に上流のトークンを渡す経路は持たない。

本人のログインのためのフェデレーションは [Authentication](../authentication/README.md) が扱う。
IdMagic が発行するトークンと代理実行の許可は [OAuth2](../oauth2/README.md)、保存用の DEK は [DataKeys](../data-keys/README.md) が管理する。

OAuth2 のイントロスペクションの結果を、利用側の `CallerToken` へ変換して読む。トークンの検証と失効の規則は OAuth2 が所有する。
マネージド型 MCP Gateway からも、OAuth2 が検証済みの本人と Agent を受け取り、同じ接続と規則と更新を確認して上流の応答を開く。
資格情報は返さず、MCP の要求は上流の 401 を理由に再送しない。
本人の接続不足、再認可の必要、上流による資格情報の拒否を OAuth2 のポートの語彙へ変換する。
OAuth2 は本人向け画面の URL を案内し、連携はその画面の対話セッションの本人だけが開始する。
上流の 401 だけでは失効と設定不備を区別できないため、接続の状態は変更しない。

## 機能一覧

| 機能 | 内容 |
| --- | --- |
| [コネクタの管理](features/connector.md) | 管理者によるコネクタの作成、更新、無効化、削除 |
| [接続](features/connection.md) | 本人による連携、一覧、解除と、保管の暗号化 |
| [代理実行](features/execution.md) | 認可の評価、外向きの要求の制限、更新と再認可 |

## 文書

| 設計領域 | 文書 | 内容 |
| --- | --- | --- |
| アプリケーション設計 | [TokenVault のページ](pages/README.md#外部サービス接続) | 本人が外部サービスへの接続を管理するページ |
| データ設計 | [TokenVault のデータ](data.md#集約) | Aggregate とその関係 |
| セキュリティ設計 | [代理実行](features/execution.md#セキュリティ上の考慮) | 認可の論理積と外向きの制限 |

| 文書 | 内容 |
| --- | --- |
| [TokenVault の用語集](glossary.md) | このモジュールでの語義 |
| [設計判断](decisions.md) | 代替案を比べた重要な判断 |
| [リスク](risks.md) | 受容したリスク |
