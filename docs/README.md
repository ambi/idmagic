# IdMagic ドキュメント

このリポジトリは、別々に配布する二つの製品を収める。

| 製品 | 内容 | 読み始める文書 |
| --- | --- | --- |
| IdMagic | 人間とエージェントのアイデンティティ、認証、委譲、プロビジョニングをテナント単位で管理するアイデンティティ基盤 | [プロダクト概要](requirements/product-overview.md)、[モジュールを読み始める順序](modules/README.md#読み始める順序) |
| MCP Gateway | 既存の MCP サーバーの手前に置き、許可した要求だけを転送するゲートウェイ。IdMagic 以外の OpenID の IdP とも組み合わせられる | [概要](modules/mcp-gateway/README.md)、[実行環境と設定](modules/mcp-gateway/features/runtime.md)、[管理画面](modules/mcp-gateway/features/management.md)、[導入と運用](runbooks/mcp-gateway.md) |

次の文書は二つの製品に共通で、製品を明記しない記述は IdMagic を扱う。
MCP Gateway のモジュールは、モジュール設計文書の[MCP Gateway の区分](modules/README.md#mcp-gateway)に並ぶ。

| 区分 | 内容 |
| --- | --- |
| [要件文書](requirements/README.md) | プロダクト概要、機能要件、品質要件、外部規範への準拠 |
| [全体設計文書](design/README.md) | アーキテクチャ設計と、アプリケーション、データ、インフラストラクチャ、セキュリティ、信頼性、性能、オブザーバビリティ、検証の各設計 |
| [モジュール設計文書](modules/README.md) | モジュールの一覧と依存の図、読み始める順序、共通の用語集と横断シナリオ、モジュールごとの責務、公開契約、機能仕様、設計 |
| [開発文書](development/README.md) | 開発環境、テスト、CI、リリース、仕様先行の進め方 |
| [運用文書](operations/README.md) | サービス管理、保守、運用手順 |
| [リファレンス](../spec/idmagic/main.tsp) | 生成サイトで読める API、モデル、物理スキーマと [UI ページ](reference/ui-pages/README.md) |
| [フォーマット](formats/README.md) | 文書の配置、仕様と設計の記述規約 |
