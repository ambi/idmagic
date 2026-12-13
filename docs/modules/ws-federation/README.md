# WsFederation

## 責務と境界

受動的な WS-Federation と能動的な WS-Trust の STS について、RP の信頼関係、AD FS 互換の `federationmetadata.xml`、MEX、RST と RSTR を扱う。

[Authentication](../authentication/README.md) がブラウザーのセッション、第二要素、UsernameToken の本人確認を担当する。
Entra の構成では、User の取り込み元による管理の有無を IdManagement の `UserSourceOwnershipGuard` から受け取る。

## 機能一覧

| 機能 | 内容 |
| --- | --- |
| [RP と Entra フェデレーションの管理](features/relying-party.md) | RP の登録、参照、削除と、Entra のドメインフェデレーションの定型設定 |
| [パッシブサインイン](features/passive-sign-in.md) | `wsignin1.0` によるトークンの発行と、`wsignout1.0`、`wsignoutcleanup1.0` によるサインアウト |
| [WS-Trust の能動的 STS](features/active-sts.md) | `/trust/usernamemixed` の `Issue` |
| [フェデレーションメタデータ](application.md#フェデレーションメタデータ) | RP と Entra に発行者、エンドポイント、署名証明書と MEX を案内する |

## 文書

| 設計領域 | 文書 | 内容 |
| --- | --- | --- |
| アプリケーション設計 | [フェデレーションメタデータ](application.md#フェデレーションメタデータ)、[標準仕様](standards.md#web-services-federation-language-ws-federation-version-12)、[WsFederation のページ](pages/README.md#フェデレーション) | 管理 API はシステムのアプリケーション設計に従い、プロトコルの形は標準仕様が定める。Entra ドメインの信頼を扱うページはページ設計に示す |
| データ設計 | [WsFederation のデータ](data.md#集約) | Aggregate とその関係。テーブルの定義はスキーマファイルが扱う |
| セキュリティ設計 | [WsFederation のセキュリティ](security.md#テナント単位の署名) | テナント単位の署名、認可の境界、パースの境界のファズテスト |
| 信頼性設計 | [RP と Entra フェデレーションの管理の設計](features/relying-party.md#信頼性) | Entra のフェデレーションの障害の切り分けはRP と Entra フェデレーションの管理の設計が扱い、それ以外に固有の仕組みはない |

| 文書 | 内容 |
| --- | --- |
| [WsFederation の用語集](glossary.md) | このモジュールでの語義 |
| [WsFederation の標準仕様](standards.md) | 標準と Microsoft の製品がどう組み合わさって相互運用が成り立つかのまとめと、採用する外部標準仕様と、Microsoft Entra、Microsoft Graph、MSAL.NET との相互運用で守る要件（出典と参照日付き） |
| [設計判断](decisions.md) | 代替案を比べた重要な判断 |
