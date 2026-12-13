# Saml

## 責務と境界

SAML 2.0 の IdP として、SP の信頼、IdP プロファイル、IdP メタデータ、AuthnRequest と Response、AssertionConsumerService、Single Logout を扱う。
Web Browser SSO Profile に基づき、SP 起点と IdP 起点の SSO を提供する。

[Authentication](../authentication/README.md) のセッションと、[SigningKeys](../signing-keys/README.md) の署名鍵を使う。
暗号化 Assertion、ECP、SP としての動作の提供範囲は[標準仕様](standards.md)を参照する。

## 機能一覧

| 機能 | 内容 |
| --- | --- |
| [IdP プロファイルとメタデータ](features/idp-profile.md) | IdP プロファイルの管理と、メタデータと署名証明書の公開 |
| [サービスプロバイダーの管理](features/service-provider.md) | SP の登録、参照、削除 |
| [SAML の SSO](features/sso.md) | SP 起点と IdP 起点の SSO と Single Logout |

## 文書

| 設計領域 | 文書 | 内容 |
| --- | --- | --- |
| アプリケーション設計 | [標準仕様](standards.md#assertions-and-protocols-for-the-oasis-security-assertion-markup-language-saml-v20)、[Saml のページ](pages/README.md#フェデレーション) | 管理 API はシステムのアプリケーション設計に従い、プロトコルの形は標準仕様が定める。IdP プロファイルを扱うページはページ設計に示す |
| データ設計 | [Saml のデータ](data.md#集約)、[SAML の SSO の設計](features/sso.md#データ) | Aggregate とその関係。AuthnRequest の再送の記録はSAML の SSO の設計が扱う |
| セキュリティ設計 | [Saml のセキュリティ](security.md#テナントとプロファイルの単位の署名) | テナントとプロファイルの単位の署名、XML の処理、パースの境界のファズテスト、実体参照の回帰テスト |
| 信頼性設計 | [SAML の SSO の設計](features/sso.md#信頼性) | 再送の記録先の障害の扱いはSAML の SSO の設計が扱う |

| 文書 | 内容 |
| --- | --- |
| [Saml の用語集](glossary.md) | このモジュールでの語義 |
| [Saml の標準仕様](standards.md) | 採用する外部標準仕様 |
| [設計判断](decisions.md) | 代替案を比べた重要な判断 |
