# IdManagement

## 責務と境界

テナント単位の `User`、`Group`、`Agent` の台帳を扱う。
`User` は人間、`Group` は `User` を束ねてロールをまとめて付与する単位、`Agent` は非人間の行為者である。
このモジュールは、それぞれのプロフィール、ロール、ライフサイクル、管理 API、セルフサービス API、CSV による一括の取り込みと書き出しを扱う。
User と Group の属性スキーマは、定義の型、組み込み属性、管理 HTTP、更新の検証、動的 Group の参照保護と保存をこのモジュールに集める。
公開 API の仕様、規範 ID とイベント名は、既存の [Tenancy の属性スキーマ](../tenancy/features/attribute-schema.md)を使う。

Agent の[権限の材料の一覧](features/agent.md#権限の材料の一覧)は、状態を持たない読み取りの合成である。
組み立て地点が Agent の束縛、OAuth2 の付与とクライアント、Audit の最終発行を公開ポートから読み、秘密情報を含まない表示値だけを返す。
画面は既存の AccessControl の関係一覧と、OAuth2 の接続先の規則と二層のガードレールを並べる。
操作の可否は推測せず、条件と関係の評価を既存の判定経路に残す。

本人の確認とログインセッションは [Authentication](../authentication/README.md) が担当する。
[IdGovernance](../identity-governance/README.md) のワークフローは、このモジュールの冪等な操作を呼ぶ。変更者と変更時刻の記録はこのモジュールに残る。

User と Group の詳細の SCIM 由来は、公開 `user/ports` の `SCIMUserLookup` と `group/ports` の `SCIMGroupLookup` で照会する。
Sourcing が対応レコードから有無へ変換し、組み立て地点が渡すため、IdManagement は取り込み元の保存型に依存しない。

SCIM の User と Group の作成、属性変更、所属変更と削除は `SourceCommands` で受ける。
取り込み元の投影済みの属性だけを受け取り、既存の作成と管理用ユースケースの検証、使用量、イベントと通知を共有する。
User の作成と属性変更では、管理操作と同じワークフロー捕捉も使う。
上流の属性は値の保存前に書き込み権威を検査し、ローカル専用属性の追加、変更と削除を拒否する。
JIT も同じ検査を使い、取り込み元の保存型を属性の分類へ持ち込まない。
SCIM の対応表と一緒に確定するトランザクションは組み立て地点が束縛する。

資格情報は保存型を受け取らず、初回のパスワードの検証とハッシュ化、履歴の書き込み、完全削除と端末失効の操作を要求する。
完全削除の認証情報の区間は Authentication の一操作に委ね、前後のセッションと OAuth2 の削除、Tombstone の進捗とイベントの編成をこのモジュールに残す。
CSV の履歴は行と同じ Tx の writer を使い、通常の作成の履歴と区別して組み立てる。
本人のメール変更の再認証と認証エラーの表示も所有者の操作へ委ね、認証の時間窓と sentinel を複製しない。

Agent の所有者が責任を負える状態かの判定は `agent/usecases` で公開し、発行のたびに確かめる OAuth2 と、このモジュールの登録と棚卸しが同じ規則を使う。

プロトコル記録の削除は `user/ports` の `UserRecordsPurger`、Agent の束縛先の存在照会は `agent/ports` の `ClientLookup` を要求し、OAuth2 の保存先が直接満たす。
本人データの同意は、OAuth2 の本人向け照会から `user/ports` の表示値へ組み立て地点で変換して受け取る。
同意の保存型とクライアントの設定を受け取らず、User の削除順と Agent の束縛の判断はこのモジュールに残す。

User の変更は、このモジュールが宣言する二つのポートで、通知を受けるモジュールへ同期で伝える。

| 通知を受けるモジュール | 確定の範囲 |
| --- | --- |
| `IdGovernance` | User の保存と、そこから導かれる LifecycleWorkflow の実行の生成を、一つのトランザクションで確定する |
| `Provisioning` | このモジュールの確定の後に、受ける側が自分のトランザクションでプロビジョニングタスクを作る。通知の失敗はログに残し、User の変更は成功として返す |

外部の発見器の観測は、権威ある取り込みである `Sourcing` に置かず、Agent の確認と同じ所有者であるこのモジュールが未確認の報告として持つ。
観測の候補が読む有効な関連付けは `agent/ports` の `WorkloadSubjectMatcher` を要求し、組み立て地点が `WorkloadIdentity` の公開操作を渡す。

## 機能一覧

| 機能 | 内容 |
| --- | --- |
| [ユーザー](features/user.md) | 管理者による `User` の作成、一覧、更新、無効化、削除、属性 |
| [アカウントのセルフサービス](features/account.md) | 本人によるプロフィール、メールアドレス、データエクスポートの操作 |
| [エージェント](features/agent.md) | `Agent` の登録、資格情報のバインド、ライフサイクル |
| [エージェントの観測](features/agent-observation.md) | 外部の発見器からの未確認の観測の取り込み、管理済みの `Agent` との突き合わせ、一致の確認と除外 |
| [グループ](features/group.md) | `Group` の作成と更新、連絡先とカスタム属性、手動のメンバーシップ、実効ロール |
| [属性スキーマ](../tenancy/features/attribute-schema.md) | User と Group の定義の管理。公開 API の分類は Tenancy に維持し、管理 HTTP をモジュールのルート、更新を各機能スライスに置く |
| [動的グループ](features/dynamic-group.md) | CEL の規則の保存、プレビュー、全件の再評価による所属 |
| [CSV の転送](features/csv-transfer.md) | User と Group の CSV が共有する、見出し、行、セルの読み書きと転送の上限 |
| [ユーザー CSV](features/user-csv.md) | User の CSV のインポートとエクスポート |
| [グループ CSV](features/group-csv.md) | Group と、一つの Group のメンバーシップの CSV のインポートとエクスポート |
| [データエクスポート](features/data-export.md) | 非同期のエクスポートのジョブの開始、一覧、ダウンロード、取り消し、保持期限 |
| [管理 API の認可](features/admin-access.md) | 管理者のセッションと API アクセストークンによる管理 API の呼び出しを認める条件 |
| [ロール](features/roles.md) | ロールの正規化と、予約ロール `system_admin` を割り当てられる対象 |
| [ほかのモジュールからの User の停止](application.md#ほかのモジュールからの-user-の停止) | ワークフローと SCIM の両方で、User の状態変更を共通の操作に通す |

データエクスポートとロールは機能スライスを持たず、モジュールのルートが CSV の転送ポリシーと解析器、成果物ストアとともに実装する。

## 文書

| 設計領域 | 文書 | 内容 |
| --- | --- | --- |
| アプリケーション設計 | [ほかのモジュールからの User の停止](application.md#ほかのモジュールからの-user-の停止)、[IdManagement のページ](pages/README.md#主な利用手順) | ユーザー管理など、このモジュールの機能を操作するページの表示内容、状態と操作フロー |
| データ設計 | [IdManagement のデータ](data.md#集約) | Aggregate とその関係、永続化、保持と削除、排他と一意性、テナントの属性スキーマ |
| セキュリティ設計 | [管理 API の認可](features/admin-access.md#概要)、[認可設計](../../design/security/authorization.md#主体の種類) | 管理 API の認可は機能 管理 API の認可 が、システム全体の認可は認可設計が扱う |
| 信頼性設計 | [IdManagement の信頼性](reliability.md#idmanagement-の信頼性) | 障害の症状、原因、直し方 |
| 性能設計 | [IdManagement の性能](performance.md#実効ポリシーを超えるエクスポート) | 実効ポリシーを超えるエクスポートと、その品質要件の確かめ方 |
| オブザーバビリティ設計 | [IdManagement のオブザーバビリティ](observability.md#経路) | ドメインイベント、監査の記録、下流への通知の経路と、確定との関係 |

| 文書 | 内容 |
| --- | --- |
| [IdManagement の用語集](glossary.md) | このモジュールでの語義 |
| [IdManagement の品質要件](quality.md) | このモジュールに割り当てた品質要件 |
| [設計判断](decisions.md) | 代替案を比べた重要な判断 |
| [リスク](risks.md) | 既知の欠陥、技術的負債、受容したリスク |
