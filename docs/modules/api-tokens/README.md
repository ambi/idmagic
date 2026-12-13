# ApiTokens

## 責務と境界

管理 API、SCIM API と本人のアカウント API の認証に使う、所属テナントと発行者を主体に持つ JWT の発行、失効、一覧と、スコープの語彙を扱う。
トークンに付与したスコープの集合は認証の時点で解決し、記録の正を持つ各モジュールが操作の認可に使う。

各モジュールが操作を持ち、TypeSpec が必要なスコープを定める。
JWT の発行、署名、イントロスペクションと失効には [OAuth2](../oauth2/README.md) を、本人向け発行の再認証には [Authentication](../authentication/README.md) を使う。

このモジュールが提供するのは、トークンとスコープの語彙という横断的な認証の基盤だけである。

## 機能一覧

| 機能 | 内容 |
| --- | --- |
| [API アクセストークンの発行と失効](features/token-management.md) | 管理画面での構成、発行、一覧、失効 |
| [API アクセストークンの認証と認可](features/authentication.md) | 提示されたトークンの認証と、管理 API の粒度スコープによる認可 |

## 文書

| 設計領域 | 文書 | 内容 |
| --- | --- | --- |
| アプリケーション設計 | [ApiTokens のページ](pages/README.md#api-トークン) | 管理者と本人が API トークンを確認、発行するページの表示内容、状態と操作 |
| データ設計 | [ApiTokens のデータ](data.md#集約) | Aggregate とその関係。テーブルの定義はスキーマファイルが扱う |
| セキュリティ設計 | [API アクセストークンの認証と認可](features/authentication.md#概要)、[ApiTokens のセキュリティ](security.md#パースの境界のファズテスト) | 認証と認可の規則はAPI アクセストークンの認証と認可が、スコープの割り当ては TypeSpec が、パースの境界のファズテストと共有の拒否の宣言は ApiTokens のセキュリティが扱う |

| 文書 | 内容 |
| --- | --- |
| [ApiTokens の用語集](glossary.md) | このモジュールでの語義 |
| [ApiTokens の標準仕様](standards.md) | 採用する外部標準仕様 |
| [設計判断](decisions.md) | 代替案を比べた重要な判断 |
