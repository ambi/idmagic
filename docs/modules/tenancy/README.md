# Tenancy

## 責務と境界

`Tenant`（Realm）と、テナントごとの設定、外装、通知テンプレート、リソース上限を扱う。
`Tenant` は IdMagic のすべての Aggregate が属する境界である。
このモジュールは、HTTP リクエストからのテナントの解決と、制御面のテナント管理 API も扱う。

テナント内の主体は [IdManagement](../identity-management/README.md)、アプリケーションは [Application](../application/README.md) が管理する。
テナント分離は[認可設計](../../design/security/authorization.md)が定める。

このモジュールが決めるのは、それらの記録がどの境界に属し、その境界にどんな上限とデフォルトが効くかである。

## 機能一覧

| 機能群 | 機能 | 内容 |
| --- | --- | --- |
| テナント | [テナントのライフサイクル](features/lifecycle.md) | テナントの作成、無効化と再開、制御面の一覧 |
| テナント | [テナントの解決](features/resolution.md) | Host とパスからのテナントの解決、正規ロケーション、発行者 |
| テナント | [連携エンドポイント](features/integration-endpoints.md) | 管理者へ示すプロトコルと API の URL の一覧 |
| テナントの設定 | [テナント設定](features/settings.md) | 表示名、セキュリティポリシーの上書き、通知のデフォルト言語 |
| テナントの設定 | [ブランド設定](features/branding.md) | ホステッド UI のロゴ、配色、フッターと、その公開配信 |
| テナントの設定 | [属性スキーマ](features/attribute-schema.md) | ユーザー属性とグループ属性のカスタム定義 |
| テナントの設定 | [通知テンプレート](features/notification-template.md) | 通知メールの文面の上書き、プレビュー、試し送り |
| テナントの設定 | [リソース上限](features/quota.md) | 上限のデフォルト値、上書き、超過時の拒否 |

属性スキーマの管理 API は、IdManagement が定義の型、検証、参照保護と保存をまとめて実装する。
API のパスと仕様の分類は維持し、Tenancy の管理用の型と組み立て地点での相互変換は持たない。

## 文書

| 設計領域 | 文書 | 内容 |
| --- | --- | --- |
| アプリケーション設計 | [Tenancy のページ](pages/README.md#テナント) | テナントの作成と設定、属性の定義を扱うページの表示内容、状態と操作 |
| データ設計 | [Tenancy のデータ](data.md#集約) | Aggregate とその関係、テナントの識別子、`tenant_id` のカラム、Aggregate の保存先 |
| インフラストラクチャ設計 | [テナントの解決の設計](features/resolution.md#インフラストラクチャ) | `tenant_base_domain` の要否はテナントの解決の設計が扱い、それ以外はシステムのインフラストラクチャ設計に従う |

| 文書 | 内容 |
| --- | --- |
| [Tenancy の用語集](glossary.md) | このモジュールでの語義 |
| [設計判断](decisions.md) | 代替案を比べた重要な判断 |
| [リスク](risks.md) | 既知の欠陥、技術的負債、受容したリスク |
