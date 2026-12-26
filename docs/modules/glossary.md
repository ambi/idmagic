# 共通用語集

この文書は、すべてのモジュールに共通する語彙を定める。
業務と外部契約の語に加え、モジュール、Aggregate、永続化の規約のように、各モジュールの仕様と設計が同じ意味で使う語を置く。
ここに載っている語は、どのモジュールでも同じものを指す。

モジュールの `glossary.md` は、ここに載る語をそのモジュールでの役割へ**狭める**ことがある。狭めた定義があるモジュールの中では、そちらが読み方になる。狭めた先で別のものを指すようになったなら、それは同じ語ではなく、ここへ吸い上げて 1 つに揃える対象でもない。

1 つのモジュールの中でだけ意味が定まる語は、最初からそのモジュールの `glossary.md` で定義する。

| 用語 | 定義 | 別名 |
| --- | --- | --- |
| Administrator | テナント内またはテナント横断のリソースを管理する権限を持つ利用者。 | なし |
| Agent | 人の操作を伴わずに動く実行主体。所有者、目的、ライフサイクルを持ち、資格情報は OAuth クライアントか外部のアテステーションに束ねる。 | なし |
| Aggregate | 同時に正しくなければならない状態を収める一貫性の境界。一つのモジュールが所有し、外部からは一つのルートエンティティの識別子で参照する。不変条件、境界を越える整合、トランザクションと永続化は [設計ガイドライン](../design/application/design-guidelines.md#一貫性の境界と永続化)、テナントへの所属は [データベース設計](../design/data/database.md#tenant_id-の保持区分) が定める。 | なし |
| APIConsumer | HTTP API を直接呼び出す外部クライアント。 | なし |
| BackendErrorText | バックエンドが HTTP、OAuth / OIDC リダイレクト、SAML、SCIM などの外部レスポンスで返すエラー本文。`message`、`error_description`、`detail`、プレーンテキストの本文を含む。常に英語であり、表示言語によって変化しない。 | API エラーメッセージ |
| ConfigurationReference | バックエンドプロセスが起動時に読む設定キーの網羅的な一覧。キー名、値の型、デフォルト、必須かどうか、読み取るプロセス、説明を持つ。シークレットに分類したキーの値は持たない。起動時設定の定義から生成する。 | 設定リファレンス |
| Deprecation | `stable` または `beta` のインターフェースを将来削除することの予告。`deprecated_since` 以降は `Deprecation` ヘッダーを、`sunset_at` が定まれば `Sunset` ヘッダーも付与する。 | 非推奨化 |
| DomainModel | 業務上の概念とその関係、操作と守る規則を表したもの。例えば、注文と明細の関係と「確定後は明細を変更できない」という規則を含む。 | ドメインモデル |
| EndUser | 認証済み、または認証を試みる一般の利用者。 | なし |
| InterfaceStability | インターフェースの外部契約としての安定性の区分。`stable` は互換性を保証する外部契約、`beta` は保証の対象になる前の外部契約、`internal` はブラウザーセッション専用またはドメイン内部で外部契約に含めないインターフェースを表す。規則は [API ガイドライン](../design/application/api-guidelines.md) で定める。 | 安定性区分 |
| ManagedMcpGateway | IdMagic の運用者が、複数テナントの構成で配置してテナントへ提供する MCP Gateway。IdMagic の API とは別のプロセスと DB で動く。IdMagic 自体を自社設置する場合も含む。 | マネージド型 Gateway |
| Module | 変わりうる設計判断を隠す実装と責務の単位。[責務表](README.md#モジュール)が実装、文書、TypeSpec の対応を定め、[バックエンド設計](../design/application/backend.md#モジュール間の依存規則)が公開範囲と依存を定める。`go.mod` が定める Go モジュールとは区別する。 | モジュール |
| Operator | IdMagic をデプロイし、起動時設定を与える運用者。権限ではなく実行環境そのものが境界になる操作を持つ。 | なし |
| PersistedStateModel | `created_at` を持ち、作成後に現在状態を更新する場合は `updated_at` も持つ永続状態モデルの規約。作成後は不変で、消費または削除だけを行う記録モデルは `updated_at` を持たない。`issued_at`、`granted_at`、`occurred_at`、`expires_at`、`revoked_at` などのドメイン時刻は `created_at` を置き換えない。 | なし |
| ResourceOwner | OAuth 2.0 / OIDC の認可フローでリソースの所有者として認可判断を行う利用者。EndUser と同じ人物を、その文脈で呼ぶときの名前である。 | なし |
| SelfHostedMcpGateway | 利用者が MCP サーバーの近くや専用ホストへ別途配置し、運用する MCP Gateway。 | セルフホスト型 Gateway |

主体が到達できる境界は[認可設計](../design/security/authorization.md)が定める。
永続化の型と制約は[データベース設計](../design/data/database.md)を参照する。
「集約」は観測値や設定の集計にも使う語なので、一貫性の境界は Aggregate と表記する。
