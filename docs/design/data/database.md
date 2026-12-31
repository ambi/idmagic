# データベース設計

この文書は、IdMagic の PostgreSQL のテーブルの一覧と所有、SQL の書き方、同時の更新の守り方、カラム型の選び方、秘密情報の暗号化を定める。

## スキーマの読み方

現行の物理スキーマは [`infra/schema/postgres.sql`](../../../infra/schema/postgres.sql) が一次情報である。
カラム、索引、検査制約、外部キー、削除規則の完全な定義は同ファイルで確認する。

テーブルごとに一覧するには、同ファイルから生成した[スキーマリファレンス](../../../infra/schema/schema.json)を文書サイトで読む。
リファレンスには、本節のテーブル一覧の所有モジュールと役割も載る。
生成物なので、内容を直すには `postgres.sql` と本節を直し、`mise run generate-schema-reference` で作り直す。

本節は、物理スキーマにあるすべてのテーブルを、ER 図とテーブル一覧の組で示す。
節は[モジュールの責務](../../modules/README.md#モジュール)の区分（基盤、アイデンティティ、認証と認可、連携プロトコル）に揃え、各テーブルを所有モジュールが属する区分の節に置く。
モジュールに属さない「共通基盤」のテーブルは基盤の節に置く。
期限付きの状態に必要な耐久性は[期限付きの状態の耐久性](#期限付きの状態の耐久性)が定める。

ER 図はテーブルの存在と外部キーだけを示し、カラムを描かない。
図をまたぐ参照先は、該当する図にも再掲する。

テーブル一覧は、SQL からは読み取れないテーブルの意味を記す。
各テーブルは、自身が属する図のテーブル一覧に一度だけ現れ、再掲した図の一覧には現れない。

| 項目 | 内容 |
| --- | --- |
| テーブル | テーブル名 |
| 所有モジュール | テーブルへ書き込むモジュール。モジュールに属さず共有ライブラリだけが書き込む技術基盤は「共通基盤」とする |
| `tenant_id` カラム | `単独主キー`（`tenant_id` だけで主キーを構成する）、`複合主キーの一部`、`非キーカラム`（主キーに含まれないカラム）、`なし`（カラムが存在しない）。どれを選ぶかは [`tenant_id` の保持区分](#tenant_id-の保持区分)が定める |
| 役割 | そのテーブルが存在する理由。カラムの言い換えではない。長い説明が分類の列を分断しないよう、最後の列に置く |

`mise run check-rule -- schema-tables` は、テーブル一覧のテーブル名と `tenant_id` カラムの区分が物理スキーマと一致すること、各行が所有モジュールの区分にあること、すべてのテーブルが永続テーブルであること、すべてのテーブルがいずれかの ER 図に描かれていることを確かめる。

役割は検査の対象外なので、スキーマを変えるときに同じ変更の中で見直す。
所有モジュールは、`mise run check-boundaries` がクエリの書き込み先と照合する宣言である。

MCP Gateway は、マネージド型でもセルフホスト型でも、IdMagic とは別の専用の PostgreSQL を使う。
そのスキーマは [`mcpgateway/schema.sql`](../../../mcpgateway/schema.sql) と、UpstreamOAuth が持つ [`schema.sql`](../../../mcpgateway/internal/upstreamoauth/selfhost/schema.sql)、[`connectors.sql`](../../../mcpgateway/internal/upstreamoauth/selfhost/connectors.sql) であり、本節の一覧と ER 図に含めない。

### 基盤

```mermaid
erDiagram
    users {
    }
    tenants {
    }
    tenant_quotas {
    }
    tenant_usages {
    }
    tenant_brandings {
    }
    notification_templates {
    }
    tenant_branding_assets {
    }
    jobs {
    }
    signing_keys {
    }
    vault_signing_key_sets {
    }
    tenant_data_encryption_keys {
    }
    api_tokens {
    }
    audit_events {
    }
    audit_export_artifacts {
    }
    audit_export_chunks {
    }
    audit_event_search_attributes {
    }
    tenant_correlation_salts {
    }
    endpoint_rate_limit_counters {
    }
    http_idempotency_records {
    }
    tenants ||--|| tenant_quotas : 上限を持つ
    tenants ||--|| tenant_usages : 使用量を持つ
    tenants ||--|| tenant_brandings : 外観を持つ
    tenants ||--o{ notification_templates : 通知文面を持つ
    tenants ||--o{ tenant_branding_assets : 素材を持つ
    tenants ||--o{ signing_keys : 署名鍵を持つ
    tenants ||--o{ vault_signing_key_sets : Vaultの署名鍵の状態を持つ
    tenants ||--o{ tenant_data_encryption_keys : データ暗号鍵を持つ
    audit_events ||--o{ audit_event_search_attributes : 検索属性を持つ
    tenants ||--o{ api_tokens : APIトークンを持つ
    users ||--o{ api_tokens : 発行される
    tenants ||--o{ jobs : ジョブを持つ
    tenants ||--o{ audit_export_artifacts : 監査成果物を持つ
    jobs ||--o{ audit_export_artifacts : 生成する
    audit_export_artifacts ||--o{ audit_export_chunks : 分割片を持つ
    tenants ||--o{ endpoint_rate_limit_counters : API回数を持つ
    tenants ||--o{ http_idempotency_records : 冪等要求を識別する
```

| テーブル | 所有モジュール | `tenant_id` カラム | 役割 |
| --- | --- | --- | --- |
| `tenants` | Tenancy | なし | テナントそのもの。realm、状態、テナント単位で上書きした方針を記録する |
| `tenant_quotas` | Tenancy | 単独主キー | テナントが作成できるリソースの上限 |
| `tenant_usages` | Tenancy | 単独主キー | 上限と照合する現在の使用量。リソースを作成するたびに全件を数えずに上限を判定するための集計 |
| `tenant_brandings` | Tenancy | 単独主キー | サインイン画面や通知に使う外観の設定 |
| `notification_templates` | Tenancy | 複合主キーの一部 | テナントが上書きした通知メールの文面。レコードがなければ組込みの文面を使う |
| `tenant_branding_assets` | Tenancy | 非キーカラム | 外観の設定が参照するロゴとファビコンの画像本体 |
| `jobs` | Jobs | 非キーカラム | 非同期ジョブのキュー。リースと再試行の状態を管理する |
| `signing_keys` | SigningKeys | 非キーカラム | トークンとアサーションに署名する鍵の世代と公開鍵 |
| `vault_signing_key_sets` | SigningKeys | 複合主キーの一部 | Vault の公開鍵とバージョンと有効な世代の選択。秘密鍵を含まない |
| `tenant_data_encryption_keys` | DataKeys | 非キーカラム | 可逆な秘密情報を暗号化するテナントごとの DEK。ラップ済みの鍵と、バージョンごとの状態を記録する |
| `api_tokens` | ApiTokens | 非キーカラム | 管理 API 用に利用者へ発行した長期トークンの記録と失効の状態 |
| `audit_events` | Audit | 非キーカラム | 各モジュールが発行した監査イベント。追記だけで保持する |
| `audit_export_artifacts` | Audit | 非キーカラム | Job ID とテナントに束縛した監査成果物のメタデータと公開状態 |
| `audit_export_chunks` | Audit | なし | 公開前後の監査成果物を構成する固定サイズのチャンク |
| `audit_event_search_attributes` | Audit | 非キーカラム | 監査イベントの検索属性の索引。個人識別情報は変換済みの値だけを置く |
| `tenant_correlation_salts` | 共通基盤 | 単独主キー | 利用者名や IP アドレスを相関用にハッシュするときのテナントごとのソルト |
| `endpoint_rate_limit_counters` | 共通基盤 | 複合主キーの一部 | エンドポイントごとの流量制御の回数 |
| `http_idempotency_records` | 共通基盤 | 非キーカラム | テナント、主体、キーのハッシュの組による受付と暗号化した応答。保持期間は REQ-SYSTEM-036 が定める |

`audit_events`、`tenant_correlation_salts`、`audit_event_search_attributes` と、認証と認可の節の `authentication_event_buckets` は、監査データの保持や匿名化を独立して制御するため、`tenants` テーブルへの外部キーを置かない。

### アイデンティティ

```mermaid
erDiagram
    tenants {
    }
    oauth2_clients {
    }
    applications {
    }
    users {
    }
    email_change_tokens {
    }
    user_unique_attribute_values {
    }
    groups {
    }
    group_members {
    }
    group_agent_members {
    }
    dynamic_group_rules {
    }
    tenant_user_attribute_schemas {
    }
    tenant_group_attribute_schemas {
    }
    role_definitions {
    }
    agents {
    }
    agent_credential_bindings {
    }
    agent_observations {
    }
    csv_artifacts {
    }
    csv_artifact_chunks {
    }
    scim_user_refs {
    }
    scim_group_refs {
    }
    directory_connectors {
    }
    directory_password_challenges {
    }
    directory_user_correlations {
    }
    directory_ingestion_runs {
    }
    directory_ingestion_batches {
    }
    directory_group_correlations {
    }
    directory_ingestion_group_members {
    }
    provisioning_connections {
    }
    provisioning_remote_links {
    }
    provisioning_tasks {
    }
    provisioning_scheduled_deprovisions {
    }
    provisioning_full_resyncs {
    }
    provisioning_full_resync_tasks {
    }
    workload_trust_bundles {
    }
    workload_wag_settings {
    }
    workload_wag_providers {
    }
    workload_wag_agent_links {
    }
    workload_wag_redemptions {
    }
    agent_workload_bindings {
    }
    tenants ||--o{ users : 利用者を持つ
    users ||--o{ email_change_tokens : メールを変更する
    users ||--o{ user_unique_attribute_values : 一意の値を持つ
    tenants ||--o{ groups : グループを持つ
    groups ||--o{ group_members : メンバーを持つ
    users ||--o{ group_members : 所属する
    groups ||--o{ group_agent_members : Agentのメンバーを持つ
    agents ||--o{ group_agent_members : 所属する
    groups ||--o| dynamic_group_rules : 動的規則を持つ
    tenants ||--|| tenant_user_attribute_schemas : 利用者属性を定義する
    tenants ||--|| tenant_group_attribute_schemas : グループ属性を定義する
    tenants ||--o{ role_definitions : ロールを定義する
    tenants ||--o{ agents : エージェントを持つ
    users ||--o{ agents : 所有する
    tenants ||--o{ workload_trust_bundles : 信頼束を持つ
    tenants ||--o| workload_wag_settings : WAG の受け入れを設定する
    tenants ||--o{ workload_wag_providers : WAG の発行元を信頼する
    tenants ||--o{ workload_wag_agent_links : WAG の対応付けを持つ
    workload_wag_providers ||--o{ workload_wag_agent_links : 外部の主体を対応付ける
    agents |o--o{ workload_wag_agent_links : 外部の主体に対応付く
    tenants ||--o{ workload_wag_redemptions : WAG の再生を記録する
    tenants ||--o{ agent_workload_bindings : 対応を持つ
    workload_trust_bundles ||--o{ agent_workload_bindings : 主体を許可する
    agents ||--o{ agent_workload_bindings : ワークロードに結ばれる
    agents ||--o{ agent_credential_bindings : 資格情報に結ばれる
    agents |o--o{ agent_observations : 確認した観測を持つ
    tenants ||--o{ agent_observations : 観測を持つ
    oauth2_clients ||--o| agent_credential_bindings : エージェントに結ばれる
    tenants ||--o{ scim_user_refs : SCIM利用者を持つ
    users ||--o| scim_user_refs : SCIM利用者に対応する
    tenants ||--o{ scim_group_refs : SCIMグループを持つ
    groups ||--o| scim_group_refs : SCIMグループに対応する
    tenants ||--o{ directory_connectors : ディレクトリの取り込み元を持つ
    directory_connectors ||--o{ directory_user_correlations : 外部の不変IDを対応付ける
    directory_connectors ||--o{ directory_password_challenges : パスワードの照合を配送する
    tenants ||--o{ directory_password_challenges : 照合の要求を持つ
    users ||--o| directory_user_correlations : ディレクトリの利用者に対応する
    directory_connectors ||--o{ directory_ingestion_runs : 取り込みを実行する
    directory_ingestion_runs ||--o{ directory_ingestion_batches : バッチを記録する
    directory_connectors ||--o{ directory_group_correlations : 外部の不変IDをグループへ対応付ける
    groups ||--o| directory_group_correlations : ディレクトリのグループに対応する
    directory_ingestion_runs ||--o{ directory_ingestion_group_members : 送られたメンバーを記録する
    tenants ||--o{ csv_artifacts : CSV成果物を持つ
    csv_artifacts ||--o{ csv_artifact_chunks : 分割片を持つ
    applications ||--o| provisioning_connections : 接続を持つ
    tenants ||--o{ provisioning_connections : 接続を分離する
    provisioning_connections ||--o{ provisioning_remote_links : 遠隔主体を結ぶ
    provisioning_connections ||--o{ provisioning_tasks : 作る
    provisioning_connections ||--o{ provisioning_scheduled_deprovisions : 削除を予約する
    provisioning_connections ||--o{ provisioning_full_resyncs : 全件を再同期する
    provisioning_full_resyncs ||--o{ provisioning_full_resync_tasks : 対象を持つ
    provisioning_tasks ||--o| provisioning_full_resync_tasks : 再同期に属する
```

| テーブル | 所有モジュール | `tenant_id` カラム | 役割 |
| --- | --- | --- | --- |
| `users` | IdManagement | 非キーカラム | 利用者の Aggregate。属性、ロール、ライフサイクルの状態、パスワードハッシュを格納する |
| `email_change_tokens` | IdManagement | なし | メールアドレス変更の確認リンクに埋める使い捨てトークンのハッシュ |
| `user_unique_attribute_values` | IdManagement | 複合主キーの一部 | 属性スキーマで `unique` と定義した属性の、削除されていない User の値。User の保存と同じトランザクションで書き、主キーが値の重なりを拒否する |
| `groups` | IdManagement | 非キーカラム | グループの Aggregate。属性、ロール、所属の決め方（静的、動的）を格納する |
| `group_members` | IdManagement | なし | グループと利用者の所属。手動か動的規則かという所属の由来も記録する |
| `group_agent_members` | IdManagement | 非キーカラム | エージェントの Group と Agent の所属。手動の所属だけを持ち、Group か Agent の削除で消える |
| `dynamic_group_rules` | IdManagement | 非キーカラム | 動的グループの所属を決める式と、式が参照する属性 |
| `tenant_user_attribute_schemas` | IdManagement | 単独主キー | テナントが定義する利用者の拡張属性 |
| `tenant_group_attribute_schemas` | IdManagement | 単独主キー | テナントが定義するグループの拡張属性 |
| `role_definitions` | IdManagement | 非キーカラム | テナントが User と Group に割り当てられるロールの定義。組み込みの定義は保存しない |
| `agents` | IdManagement | 非キーカラム | エージェントの Aggregate。所有者（User か Group のどちらか一つ）と状態を格納する。所有者の Group には外部キーを張らない |
| `agent_credential_bindings` | IdManagement | 非キーカラム | エージェントと、同じテナントの OAuth クライアントの対応 |
| `agent_observations` | IdManagement | 非キーカラム | 外部の発見器が報告した未確認の観測と、管理者の決定。認可とトークンの発行は読まない |
| `csv_artifacts` | IdManagement | 非キーカラム | CSV インポートの入力と結果の成果物。本体は分割片に置く |
| `csv_artifact_chunks` | IdManagement | なし | 成果物の本体を分けた断片 |
| `scim_user_refs` | Sourcing | 複合主キーの一部 | SCIM クライアントが指定した外部 ID と利用者の対応 |
| `scim_group_refs` | Sourcing | 複合主キーの一部 | SCIM クライアントが指定した外部 ID とグループの対応 |
| `directory_connectors` | Sourcing | 非キーカラム | 閉域のディレクトリから取り込む Directory Connector の登録と状態 |
| `directory_password_challenges` | Sourcing | 非キーカラム | 委譲認証の期限付き要求と単回の配信状態。暗号文は配信時に消し、結果は期限まで保持する |
| `directory_user_correlations` | Sourcing | 複合主キーの一部 | Connector と外部の不変 ID の組から利用者への対応、AD の利用者 SID、最後に現れた取り込みの実行 |
| `directory_ingestion_runs` | Sourcing | 非キーカラム | Directory Connector の取り込みの実行の状態と結果ごとの件数 |
| `directory_ingestion_batches` | Sourcing | 非キーカラム | 取り込みの実行に記録したバッチの項目のダイジェストと項目ごとの結果 |
| `directory_group_correlations` | Sourcing | 複合主キーの一部 | Connector と外部の不変 ID の組からグループへの対応と、最後に現れた取り込みの実行 |
| `directory_ingestion_group_members` | Sourcing | 非キーカラム | 取り込みの実行でグループの項目に送られたメンバーの外部の不変 ID。完了で所属を合わせるのに使う |
| `provisioning_connections` | Provisioning | 非キーカラム | アプリケーションへ利用者とグループを送り出す SCIM 接続の設定と健全性 |
| `provisioning_remote_links` | Provisioning | 非キーカラム | 送り出した利用者やグループと、接続先での ID の対応 |
| `provisioning_tasks` | Provisioning | 非キーカラム | 接続先への一件ごとのプロビジョニングタスクと、その状態 |
| `provisioning_scheduled_deprovisions` | Provisioning | 非キーカラム | 猶予期間を置く利用者の削除の予約。期限が来るとプロビジョニングタスクへ変わり、猶予期間中の再割り当てで取り消される |
| `provisioning_full_resyncs` | Provisioning | 非キーカラム | フル同期の一回分。開始時の対象数と、完了時の成功数と失敗数 |
| `provisioning_full_resync_tasks` | Provisioning | なし | フル同期と、それが作ったプロビジョニングタスクの対応 |
| `workload_trust_bundles` | WorkloadIdentity | 非キーカラム | ワークロード ID のトークンを検証する信頼ドメインと鍵 |
| `workload_wag_settings` | WorkloadIdentity | 単独主キー | テナントの WAG 受け入れ状態と設定版 |
| `workload_wag_providers` | WorkloadIdentity | 非キーカラム | WAG 発行元の信頼登録、鍵と識別クレーム |
| `workload_wag_agent_links` | WorkloadIdentity | 非キーカラム | WAG の外部主体と Agent の対応付け |
| `workload_wag_redemptions` | WorkloadIdentity | 複合主キーの一部 | 受理した WAG の再生をアサーションの期限まで防ぐ記録 |
| `agent_workload_bindings` | WorkloadIdentity | 非キーカラム | 信頼ドメインのワークロード主体とエージェントの対応 |

### 認証と認可

```mermaid
erDiagram
    tenants {
    }
    users {
    }
    mfa_factors {
    }
    mfa_enrollment_bypasses {
    }
    webauthn_credentials {
    }
    recovery_codes {
    }
    trusted_devices {
    }
    notification_preferences {
    }
    known_sign_in_devices {
    }
    familiar_sign_in_properties {
    }
    last_sign_in_locations {
    }
    risky_sign_ins {
    }
    user_risks {
    }
    password_history {
    }
    password_reset_tokens {
    }
    authentication_sessions {
    }
    identity_provider_connections {
    }
    federated_identities {
    }
    federated_login_attempts {
    }
    federated_response_replays {
    }
    authentication_event_buckets {
    }
    webauthn_sessions {
    }
    login_throttle_counters {
    }
    authorization_relation_tuples {
    }
    authorization_write_versions {
    }
    applications {
    }
    application_icons {
    }
    application_assignments {
    }
    application_orderings {
    }
    application_categories {
    }
    application_sign_in_policies {
    }
    agent_sign_in_policies {
    }
    tenant_default_sign_in_policies {
    }
    tenants ||--o{ mfa_enrollment_bypasses : 例外を持つ
    tenants ||--o{ trusted_devices : 信頼済み端末を持つ
    tenants ||--o{ authentication_sessions : セッションを持つ
    users ||--o{ mfa_factors : 認証要素を持つ
    users ||--o{ mfa_enrollment_bypasses : 適用される
    users ||--o{ webauthn_credentials : 資格情報を持つ
    users ||--o{ recovery_codes : 回復コードを持つ
    users ||--o{ trusted_devices : 端末を信頼する
    users ||--|| notification_preferences : 通知設定を持つ
    users ||--o{ known_sign_in_devices : 既知端末を持つ
    users ||--o{ familiar_sign_in_properties : 見慣れた端末とネットワークを持つ
    users ||--o| last_sign_in_locations : 直前のサインインの位置を持つ
    users ||--o{ risky_sign_ins : リスクのあるサインインを持つ
    users ||--o| user_risks : 利用者のリスクを持つ
    users ||--o{ password_history : 履歴を持つ
    users ||--o{ password_reset_tokens : 再設定する
    users ||--o{ authentication_sessions : サインインする
    tenants ||--o{ identity_provider_connections : 接続を持つ
    identity_provider_connections ||--o{ federated_identities : 外部主体を結ぶ
    identity_provider_connections ||--o{ federated_login_attempts : 試行を処理する
    users ||--o{ federated_identities : 外部主体と結ばれる
    users ||--o{ federated_login_attempts : 試行に結ばれる
    tenants ||--o{ federated_response_replays : 再送を記録する
    tenants ||--o{ applications : アプリケーションを持つ
    applications ||--o{ application_icons : アイコンを持つ
    applications ||--o| application_sign_in_policies : サインイン方針を持つ
    agents ||--o| agent_sign_in_policies : サインイン方針を持つ
    tenants ||--|| tenant_default_sign_in_policies : デフォルト方針を持つ
    applications ||--o{ application_assignments : 割り当てを持つ
    users ||--|| application_orderings : 表示順を持つ
    tenants ||--o{ application_categories : 分類を持つ
    tenants ||--o{ webauthn_sessions : WebAuthn状態を持つ
    tenants ||--o{ login_throttle_counters : サインイン回数を持つ
    tenants ||--o{ authorization_relation_tuples : 関係を持つ
    tenants ||--|| authorization_write_versions : 書き込みバージョンを持つ
```

| テーブル | 所有モジュール | `tenant_id` カラム | 役割 |
| --- | --- | --- | --- |
| `mfa_factors` | Authentication | なし | 利用者が登録した TOTP などの第二要素と、その暗号化済みシークレット |
| `mfa_enrollment_bypasses` | Authentication | 非キーカラム | 管理者が発行する、MFA の登録期限の一回限りの免除。消費、失効、期限切れを記録する |
| `webauthn_credentials` | Authentication | なし | 登録済みの WebAuthn 資格情報（パスキーを含む）と署名カウンター |
| `recovery_codes` | Authentication | なし | 第二要素を失ったときに使う回復コードのハッシュ |
| `trusted_devices` | Authentication | 非キーカラム | MFA を省略できる信頼済み端末。Cookie のセレクターと検証子のハッシュで照合する |
| `notification_preferences` | Authentication | なし | 利用者が受信を止めたセキュリティ通知の分類 |
| `known_sign_in_devices` | Authentication | なし | 過去にサインインした端末の指紋。未知の端末からのサインインを通知するために使う |
| `familiar_sign_in_properties` | Authentication | 複合主キーの一部 | サインインを完了した端末の識別子、ネットワークの接頭辞、国、ASN のハッシュ。サインインのリスクの算出で見慣れない性質を判定する |
| `last_sign_in_locations` | Authentication | 非キーカラム | 最後に完了したサインインの、IP から推定して丸めた位置と時刻。サインインのリスクの算出でありえない移動を判定する |
| `risky_sign_ins` | Authentication | 非キーカラム | 管理者が安全または侵害を確認する、リスクのあるサインイン。IP と User-Agent を平文で持つ |
| `user_risks` | Authentication | 非キーカラム | 解消していない利用者のリスクの水準と理由。行がなければリスクはない |
| `password_history` | Authentication | なし | 再利用を禁じるための過去のパスワードハッシュ |
| `password_reset_tokens` | Authentication | なし | パスワードの再設定と初期設定のリンクに埋める使い捨てトークンのハッシュ |
| `authentication_sessions` | Authentication | 非キーカラム | サインイン済みのブラウザーセッション。認証時刻、認証方式、一次認証の時点のサインインのリスク、MFA の登録待ちと段階的な認証の状態を記録する |
| `identity_provider_connections` | Authentication | 非キーカラム | 外部 IdP（OIDC、SAML）との接続設定。クレームの対応付け、アカウント連携と JIT 作成の方針を含む |
| `federated_identities` | Authentication | 複合主キーの一部 | 外部 IdP の主体と、このテナントの利用者の対応 |
| `federated_login_attempts` | Authentication | 複合主キーの一部 | 外部 IdP へ送り出したサインインの state、nonce、PKCE。戻ってきた応答を照合するまで保持する |
| `federated_response_replays` | Authentication | 複合主キーの一部 | 受け取った外部 IdP の応答の ID。同じ応答の再送を拒否する |
| `authentication_event_buckets` | Authentication | 複合主キーの一部 | 同じ鍵から続く認証失敗を 5 分の時間枠で数える集計。攻撃による急増で監査イベントのレコードを増やさない |
| `webauthn_sessions` | Authentication | 複合主キーの一部 | WebAuthn の登録と認証で発行したチャレンジ |
| `login_throttle_counters` | Authentication | 複合主キーの一部 | サインイン失敗の回数とロックアウトの期限 |
| `authorization_relation_tuples` | AccessControl | 複合主キーの一部 | 接続先の利用割当と、許すスコープの範囲（組み込みの `idmagic_mcp_operation` だけ） |
| `authorization_write_versions` | AccessControl | 単独主キー | 関係を書き込むたびに進む、テナント単位のバージョン番号 |
| `applications` | Application | 非キーカラム | アプリケーションの Aggregate。ポータルに並ぶ単位で、プロトコルごとの設定を束ねる |
| `application_icons` | Application | なし | アプリケーションのアイコン画像本体 |
| `application_assignments` | Application | なし | アプリケーションを使える利用者とグループ、ポータルに表示するかどうか |
| `application_orderings` | Application | なし | 利用者ごとの、ポータルでのアプリケーションの並び順 |
| `application_categories` | Application | 複合主キーの一部 | ポータルでアプリケーションをまとめる分類 |
| `application_sign_in_policies` | SignInPolicy | なし | アプリケーション単位のサインイン方針 |
| `agent_sign_in_policies` | SignInPolicy | なし | Agent 単位のサインイン方針 |
| `tenant_default_sign_in_policies` | SignInPolicy | 単独主キー | 個別のサインイン方針が設定されていないアプリケーションと Agent に適用するデフォルトのサインイン方針 |

### 連携プロトコル

```mermaid
erDiagram
    tenants {
    }
    agents {
    }
    users {
    }
    applications {
    }
    authentication_sessions {
    }
    mcp_resource_servers {
    }
    agent_guardrail_policies {
    }
    cross_app_access_issue_policies {
    }
    cross_app_access_redeem_policies {
    }
    oauth2_clients {
    }
    oauth2_client_sessions {
    }
    oauth2_client_secrets {
    }
    consents {
    }
    refresh_tokens {
    }
    oauth2_logout_notifications {
    }
    oauth2_authorization_requests {
    }
    oauth2_authorization_codes {
    }
    oauth2_par_requests {
    }
    oauth2_device_codes {
    }
    oauth2_approval_requests {
    }
    oauth2_replay_jtis {
    }
    oauth2_access_token_denylist {
    }
    saml_identity_provider_profiles {
    }
    saml_service_providers {
    }
    saml_authnrequest_replays {
    }
    wsfed_relying_parties {
    }
    wsfed_entra_federation_observations {
    }
    agent_revocation_epochs {
    }
    user_revocation_epochs {
    }
    ssf_streams {
    }
    ssf_transmitter_configs {
    }
    ssf_receiver_configs {
    }
    security_event_deliveries {
    }
    received_security_events {
    }
    tenants ||--o{ mcp_resource_servers : リソースサーバーを持つ
    tenants ||--o{ agent_guardrail_policies : ガードレールを持つ
    agents ||--o| agent_guardrail_policies : ガードレールを持つ
    tenants ||--o{ cross_app_access_issue_policies : ID-JAG の発行を許可する
    tenants ||--o{ cross_app_access_redeem_policies : ID-JAG の受け入れを許可する
    tenants ||--o{ agent_revocation_epochs : 失効世代を持つ
    users ||--o| user_revocation_epochs : 失効世代を持つ
    applications ||--o{ oauth2_clients : OAuthクライアントを持つ
    tenants ||--o{ oauth2_clients : クライアントを分離する
    authentication_sessions ||--o{ oauth2_client_sessions : クライアント状態を持つ
    oauth2_clients ||--o{ oauth2_client_sessions : セッションを持つ
    oauth2_clients ||--o{ oauth2_client_secrets : シークレットを持つ
    oauth2_clients ||--o{ consents : 同意を得る
    users ||--o{ consents : 同意する
    refresh_tokens ||--o{ refresh_tokens : ローテーションする
    oauth2_clients ||--o{ refresh_tokens : トークンを持つ
    users ||--o{ refresh_tokens : トークンを持つ
    tenants ||--o{ saml_identity_provider_profiles : IdP設定を持つ
    saml_identity_provider_profiles ||--o{ saml_service_providers : SPへ供給する
    applications ||--o| saml_service_providers : SAML設定を持つ
    applications ||--o| wsfed_relying_parties : WS-Federation設定を持つ
    tenants ||--o{ wsfed_entra_federation_observations : Entraの観測を持つ
    tenants ||--o{ oauth2_logout_notifications : ログアウト通知を持つ
    tenants ||--o{ oauth2_authorization_requests : 認可要求を持つ
    tenants ||--o{ oauth2_authorization_codes : 認可コードを持つ
    tenants ||--o{ oauth2_par_requests : PAR要求を持つ
    tenants ||--o{ oauth2_device_codes : デバイスコードを持つ
    users ||--o{ oauth2_device_codes : 承認する
    tenants ||--o{ oauth2_approval_requests : 承認要求を持つ
    oauth2_clients ||--o{ oauth2_approval_requests : 承認を求める
    users ||--o{ oauth2_approval_requests : 承認する
    tenants ||--o{ oauth2_replay_jtis : 再送識別子を持つ
    tenants ||--o{ oauth2_access_token_denylist : 拒否対象を持つ
    tenants ||--o{ saml_authnrequest_replays : SAML再送を持つ
    tenants ||--o{ ssf_streams : ストリームを持つ
    ssf_streams ||--o| ssf_transmitter_configs : 送信設定を持つ
    ssf_streams ||--o| ssf_receiver_configs : 受信設定を持つ
    ssf_streams ||--o{ security_event_deliveries : 配送する
    ssf_streams ||--o{ received_security_events : 受信する
```

| テーブル | 所有モジュール | `tenant_id` カラム | 役割 |
| --- | --- | --- | --- |
| `mcp_resource_servers` | OAuth2 | 非キーカラム | トークンの宛先として登録した MCP のリソースサーバーと、そのスコープ、アクセストークンの有効期間 |
| `agent_guardrail_policies` | OAuth2 | 複合主キーの一部 | Agent の発行の上限とテナントのデフォルト、内容から導いたバージョン |
| `cross_app_access_issue_policies` | OAuth2 | 非キーカラム | ID-JAG の発行の許可 |
| `cross_app_access_redeem_policies` | OAuth2 | 非キーカラム | ID-JAG の受け入れの許可 |
| `oauth2_clients` | OAuth2 | 複合主キーの一部 | OAuth 2.0 と OIDC のクライアントの登録内容。CIMD の場合は許可した URL とスコープの上限を持つ |
| `oauth2_client_sessions` | OAuth2 | 複合主キーの一部 | 一つのサインインセッションでトークンを受け取ったクライアント。ログアウトを伝える先を決める |
| `oauth2_client_secrets` | OAuth2 | 非キーカラム | ローテーション中に並存するクライアントシークレットのハッシュと期限 |
| `consents` | OAuth2 | 非キーカラム | 利用者がクライアントに与えた同意と、Agent に与えた代行の付与。スコープを持つ |
| `refresh_tokens` | OAuth2 | 非キーカラム | リフレッシュトークンのハッシュ。ローテーションの系譜をたどって再利用を検知する |
| `oauth2_logout_notifications` | OAuth2 | 非キーカラム | バックチャネルログアウト通知の一件ごとの配送状態と、配送のジョブを作るための主体、発行者、署名方式。主体はジョブの投入まで持つ |
| `oauth2_authorization_requests` | OAuth2 | 非キーカラム | 認可エンドポイントで受け付け、サインインの完了を待っている要求 |
| `oauth2_authorization_codes` | OAuth2 | 非キーカラム | 発行した認可コードと、交換済みかどうか |
| `oauth2_par_requests` | OAuth2 | 非キーカラム | PAR で先に預かった認可要求 |
| `oauth2_device_codes` | OAuth2 | 非キーカラム | デバイス認可フローのコードと承認の状態 |
| `oauth2_approval_requests` | OAuth2 | 非キーカラム | CIBA と評価が起票した承認要求と、CIBA のクライアントのポーリングの状態 |
| `oauth2_replay_jtis` | OAuth2 | 複合主キーの一部 | 一度だけ受け付ける JWT の `jti`。同じ JWT の再送を拒否する |
| `oauth2_access_token_denylist` | OAuth2 | 複合主キーの一部 | 失効させたアクセストークンの `jti`。トークンの期限まで拒否する |
| `saml_identity_provider_profiles` | Saml | 複合主キーの一部 | SAML IdP として名乗る設定の組。SP ごとに選ぶ |
| `saml_service_providers` | Saml | 複合主キーの一部 | SAML SP の登録内容 |
| `saml_authnrequest_replays` | Saml | 複合主キーの一部 | 受け取った SAML AuthnRequest の ID。同じ要求の再送を拒否する |
| `wsfed_relying_parties` | WsFederation | 複合主キーの一部 | WS-Federation の Relying Party の登録内容 |
| `wsfed_entra_federation_observations` | WsFederation | 複合主キーの一部 | 管理者が取り込んだ Entra のドメインフェデレーションの登録値と、期待値と比べた結果。ドメインごとに最新の一件 |
| `agent_revocation_epochs` | SharedSignals | 非キーカラム | エージェントの失効世代。世代を進めると、それより前に発行したトークンを受け付けない。削除の確定後に記録するので `agents` への外部キーを持たず、削除したエージェントの行も保持する。`announced` は、その前進を失効のイベントで伝えたかを表し、ほかの変更と一緒に進めた前進は偽で始まる |
| `user_revocation_epochs` | SharedSignals | 非キーカラム | User の失効世代。世代を進めると、それより前に発行したトークンを受け付けない。`announced` の意味は `agent_revocation_epochs` と同じ |
| `ssf_streams` | SharedSignals | 非キーカラム | SSF の送信ストリームまたは受信ストリーム |
| `ssf_transmitter_configs` | SharedSignals | 非キーカラム | 送信ストリームの配送先と、配送時の認証 |
| `ssf_receiver_configs` | SharedSignals | 非キーカラム | 受信ストリームで信頼する発行者と鍵 |
| `security_event_deliveries` | SharedSignals | 非キーカラム | 送信する SET の一件ごとの配送状態と再試行。監査の配送は内容を持ち、送信時に署名する |
| `received_security_events` | SharedSignals | 非キーカラム | 受信した SET と、その検証結果、反映した時刻 |

### 所有と書き込みの境界

各モジュールは、永続化ポートを通じて自身が所有するテーブルを読み書きする。
`mise run check-boundaries` の `table-write` は、`sqlc.yaml` が宣言するすべてのクエリ入力について、SQL が明示的に書き込むテーブルと上の一覧の所有モジュールを照合する。
IdMagic の DB にないテーブルは、そのスキーマのファイルを置いたモジュールが所有する。
クエリ入力の配置は、[バックエンド設計](../application/backend.md#パッケージの三種類)の三種類で分類する。

| 書き込む側 | 書き込めるテーブル |
| --- | --- |
| モジュールの `db_postgres` | そのモジュールが所有するテーブル |
| 共有ライブラリ | 所有が「共通基盤」のテーブル |
| 組み立て地点 | なし。組み立て地点は書き込み検査の例外にしない |

書き込み先は、`sqlc parse` が返す PostgreSQL の構文木から読む。
構文木へ変換されない文（`MERGE` など）は、検査が失敗するので使わない。

この検査が判定するのは SQL に書いた直接の対象だけである。
外部キーの cascade、トリガー、関数の呼び出し、`//sql:raw` の動的な SQL による書き込みは判定しない。
読み取りも拒否しないため、SQL の結合によるほかのモジュールの保存表現への依存は残る。
これらは[境界を選ぶ判断手順](../../development/module-boundaries.md#境界を選ぶ判断手順)の入力として調べる。

現在、検査の外にある書き込みの経路には、`tenants` の挿入時に SAML のデフォルトのプロファイルを作るトリガーと、`ON DELETE CASCADE` の外部キーがある。

CSV インポートの監査と、CSV インポートと管理者による User の作成が残すパスワードの履歴は、Audit と Authentication が公開する、呼び出し側のトランザクションへ参加する操作を通す。
同じトランザクションで確定しなければ整合が崩れるため、所有者の公開操作を別のトランザクションで呼ばない。

Group の CSV の再評価ジョブは、同じトランザクションへ結んだ Jobs の公開投入操作を通す。
Jobs がレーン、重複排除とクォータを担い、行の確定後にだけ投入イベントを発行する。
動的グループの規則の変更と、バックチャネルログアウトの通知の投入も、同じ操作を使う。

バックチャネルログアウトの通知は、OAuth2 が公開する操作が、Authentication のログアウトの失効のトランザクションへ参加して残す。
この操作は失敗しても失効を妨げないように、書き込みをセーブポイントの中で行う。

スキーマを変えるときは、テーブルの追加と削除、外部キーの変更、テーブル種別を確認し、同じ変更の中で ER 図とテーブル一覧を更新する。
変更の進め方は[スキーマ管理](schema-management.md)が定める。

## ポートとアダプター

永続化ポートと Repository の実装は、対応するモジュールに属する。モジュール固有の PostgreSQL のアダプターは `idmagic/<module>/db_postgres` に置き、共有のデータベース接続プール、レコードの読み取り、トランザクションのヘルパーは `idmagic/shared/storage/db_postgres` に置く。一時的な状態も PostgreSQL に置く（[ADR-ARCH-004](../architecture/decisions.md#adr-arch-004)）。

`db_postgres` の静的な SQL 文はすべて `sqlc` の入力とし、型安全な Go コードを生成しなければならない（[ADR-ARCH-009](../architecture/decisions.md#adr-arch-009)）。省略できる絞り込みは `sqlc.narg` で、閉じた集合からカラムを選ぶ文はカラムごとの問い合わせで表す。SQL 文字列を直接渡す `Exec`、`Query`、`QueryRow` は、`sqlc` で表せない次の場合に限って許される。

| 場合 | 例 |
| --- | --- |
| 条件の数や演算子が要求ごとに変わる | 監査イベントの検索で、絞り込み式の数だけ `EXISTS` を連言でつなぐ |
| DDL を適用する | テストと開発環境で `infra/schema/postgres.sql` を投入する |
| `sqlc` の生成コードから受け取った SQL を中継する | `sqlc` の `DBTX` を実装する、データベース接続の再試行用のラッパー |
| 接続ごとのセッションを設定する | 接続の確立時に `statement_timeout` を設定する |

例外とする呼び出しは、その直前の行に `//sql:raw <理由>` を書く。`mise run check-repository` の `raw-sql` 検査は、`idmagic/` のテスト以外の Go コードから、第 1 引数に context を取るこれらの呼び出しを探し、理由のある印がないものを拒否する。

アダプターは期限や順序の判定に、ポートの引数で受け取った時刻を使う（[作用の境界](../../development/module-design.md#作用の境界)）。
SQL の `now()` と `CURRENT_TIMESTAMP` は、`SET` の代入と `VALUES` の項目で記録する値にだけ使う。

`mise run check-rule -- sql-clock` は、`sqlc` のクエリの構文木から、それ以外の位置でデータベースの時計を読む式を拒否する。
Go のアダプターの `time.Now` は、`golangci-lint` の `forbidigo` が `db_postgres` で拒否する。

PostgreSQL の構造をどう変え、どう適用するかは[スキーマ管理](schema-management.md)が定める。

## 同時の更新と排他

Repository は、既存の行を先に読んだ値で丸ごと置き換える操作を公開しない。
読んでから保存するまでに別の書き手が同じ行を変えると、丸ごとの保存がその変更を古い値で書き戻し、削除された行を作り直すためである。
保存は次の形に分ける。

| 操作 | 保存の形 |
| --- | --- |
| 新しい行を作る | `Create` は挿入だけを行う。同じ識別子の行があれば失敗し、その行を変えない。`ON CONFLICT DO UPDATE` を使わない |
| 既存の値から次の値を決める | `Update` は行を `FOR UPDATE` で固定して読み直し、最新の値へ変更を当て、不変条件を確かめて書く。行がなければ何も書かず、呼び出し側へ不在を返す |
| 決まった列だけを変える | 遷移の前の状態やバージョンを `WHERE` に置いた一つの更新文にし、書いたかどうかを返す。呼び出し側は、書かなかったときに成功のイベントを発行しない |
| 前の値を引き継がずに置き換える | `Replace` とし、前の値を失ってよい理由をポートに書く。進行中の WebAuthn の要求など、最後の一つだけが有効な記録に使う |

変更の可否、遷移したかどうか、発行するイベントは、固定して読み直した値から決める。固定する前に読んだ値は、入力の誤りを早く返すためにだけ使える。

行を固定している間に、外部への通信、名前解決、パスワードのハッシュ化のような長い処理をしない。
外部への取得や長い計算をはさむ処理は、取得の後に最新の行へ結果だけを当てる。取得の前に読んだ値を保存しない。

`If-Match` は、保存がほかの書き手の変更を失わないようにする手段ではなく、人どうしの編集の競合を知らせる手段である（[ETag と If-Match による競合検出](../application/api-guidelines.md#etag-と-if-match-による競合検出)）。
自動の書き手は `If-Match` を送らないので、`If-Match` で検出する操作も上の形で保存する。

すべての保存を列ごとの更新にはしない。
状態と期限の組のように複数の値にまたがる不変条件は、Aggregate の構築と状態遷移が検査する（[型の所有と不変条件](../../development/module-design.md#型の所有と不変条件)）。
列ごとの更新に分けると、その検査が SQL の条件に散らばり、どの組み合わせを検査したかがコードから読めなくなる。

読んだ後に書く処理は、その間を次のどれかで守る。

| 形 | 守り方 |
| --- | --- |
| 行を固定して読む | `SELECT ... FOR UPDATE` はトランザクションの中で使う。行がないと何も固定しないので、行がないときに続けて挿入する処理は、先に `INSERT ... ON CONFLICT DO NOTHING` で行を作るか、勧告ロックで直列化する |
| 固定せずに読む | 更新する列を `WHERE` でも確かめ、読んだ値のままの行だけを更新する。挿入は既存の行を上書きしない形にする |

`mise run check-rule -- sql-concurrency` が、どちらもない形を関数の中のクエリの呼び出しから拒否する。
呼び出し元がロックを持つ場合など、関数の外の守りは、直前の行の `//sql:concurrency-ok <理由>` で宣言する。
この検査は、`FOR UPDATE` なしの別テーブルの読み取りに依る判定や、二段以上先の呼び出しの作用を見ない。

この規則に従う既存の例を次に示す。

| 例 | 形 |
| --- | --- |
| ログインセッションの失効 | 失効専用の保存操作が `revoked_at` と `revoke_reason` だけを、最初の一回だけ書く。待ちの状態や要素を変える更新はこの二列を書かない |
| ログインセッションの最終アクセス | 最終アクセス専用の保存操作が、前回から一定時間が過ぎたときだけ `last_seen_at` を書く |
| テナントのリソースの使用量 | 使用量の加算を、上限を条件にした一つの更新文で行う。User の使用量の再集計は行を `FOR UPDATE` で固定したまま件数を数えて置き換え、その間の加算と減算を置き換えの後へ待たせる |
| Authentication による User の記録 | ログイン、パスワードの変更と再設定、MFA の状態の記録が、User の保存先の更新操作で行を固定して読み直した User に変更を当てる。最終ログイン時刻、変更時刻、必須操作は無効化の状態と同じ `lifecycle` の列にあり、期限切れの判定も最新の値から行う。再設定ではトークンの使用済み化と、MFA の状態では要素の登録と解除と、同じトランザクションに参加する書き込み操作を使う。要素は User の行を固定した後に数えるので、重なった変更も順に反映する |
| 管理者と連携による User の更新と状態の遷移 | プロフィールの更新、必須操作の付与と解除、無効化と再有効化、削除の予約と復元が、User の保存先の更新操作で行を固定して読み直した User に変更を当てる。可否と変更の有無も最新の値で判断するので、完全削除や本人のパスワードの変更を書き戻さない |
| 信頼済みデバイスの照合と失効 | verifier と最終利用時刻の更新、個別の失効が、失効していない行だけに、変える列だけを書く |
| トラストバンドルの JWKS の確認 | 取得時刻専用の保存操作が `jwks_cached_at` だけを書き、取得中の設定の編集を保持する |
| デバイス認可のポーリング、承認、拒否 | ポーリングの時刻と間隔の記録、承認と拒否の遷移が、デバイス認可の保存先の更新操作で行を固定して読み直した記録に変更を当てる。間隔の判定と遷移も最新の値に対して行うので、ポーリングが承認や拒否を書き戻さず、並行したポーリングの延長も失わない。承認の関門の評価は行を固定する前に行う |
| Agent の更新と状態の遷移 | 管理者の更新、無効化と再有効化、停止、所有者の停止に伴う無効化が、Agent の保存先の更新操作で行を固定して読み直した Agent に変更を当てる。停止の拒否と変わった項目の判定も最新の値に対して行うので、停止の後に届いた操作が停止を取り消さない |
| サインインの待ちと認証の要素 | セッションの保存先の更新操作で行を固定して読み直し、待ちの解決と要素の追加だけを当てる。失効とリスクの判定を書き戻さない |
| 外部 IdP の接続と連携した外部の主体 | 接続の保存先の更新操作で行を固定して読み直し、設定の変更と状態の遷移を当てる。メタデータの取得は固定の前に済ませる |
| 同意と代行の付与 | 付与は撤回していない同意がないときだけ、更新は撤回していない同意だけを書き、撤回は遷移させたときだけ使用量を減らす。競合したら読み直してやり直す |
| クライアントシークレットの失効と期限 | 失効していない行だけに、失効の時刻か期限を書く。ローテーションが、同時に失効させたシークレットを有効に戻さない |
| 下流へのプロビジョニングの接続 | 接続の保存先の更新操作で行を固定して読み直し、設定、接続テストの結果、連続失敗の数、隔離だけを当てる。下流の応答を待つ間の無効化を書き戻さない |
| プロビジョニングのタスクとリンク | タスクは終端に達していない行だけを、リンクは反映済みのものより新しいバージョンだけを書く |
| 取り込みの実行の進み具合 | Connector ごとの勧告ロックを取った操作だけが、ロックの中で読んだ実行を書く |

競合を検出する管理 API の範囲は、[ETag と If-Match による競合検出](../application/api-guidelines.md#etag-と-if-match-による競合検出)の適用状況が示す。それ以外の編集は、同じ項目では後勝ちになり、違う項目ではどちらの変更も残る。

### 終端の状態を守る仕組み

失効、無効化、使用済みなどの状態に達した記録を、後から届いた書き込みが前の状態へ戻してはならない。
次の表は、そのような状態を持つ記録ごとに、戻してよい操作と、守る仕組みを示す。
表の「戻る操作」にない経路で状態が戻れば、不具合である。

守る仕組みは三つに分かれる。

- **固定**：行を固定して読み直し、最新の状態から可否を決める。
- **条件**：前の状態を条件に含む一つの更新文で書く。状態を読んで決める段と書く段の間がないか、間に変わった行を書かない。
- **排他**：同じ集合を変える操作を、勧告ロックで一つずつ行う。

| 記録 | 戻らない状態 | 戻る操作 | 仕組み |
| --- | --- | --- | --- |
| テナント | 無効 | 再有効化 | 固定 |
| User | 完全削除 | なし | 固定。残りの手順は条件 |
| User | 無効、削除の予約 | 再有効化、猶予期間内の復元 | 固定 |
| Agent | 停止 | なし | 固定 |
| Agent | 無効 | 再有効化 | 固定 |
| 動的グループの規則 | 無効 | 再有効化 | 固定 |
| メールアドレスの変更とパスワードの再設定のトークン | 使用済み | なし | 条件 |
| ログインセッション | 失効 | なし | 条件。ほかの更新は固定し、失効の列を書かない |
| 信頼済みデバイス | 失効 | なし | 条件 |
| リカバリーコード、MFA の登録の免除 | 使用済み、取消し、期限切れ | なし | 条件 |
| 外部 IdP の接続 | 無効 | 有効化 | 固定 |
| 外部 IdP のログインの試行 | 使用済み | なし | 条件 |
| 認可コード、PAR | 使用済み、期限切れ | なし | 条件 |
| 認可の要求 | 交換済み、拒否、期限切れ | なし | 固定 |
| デバイスコード | 拒否、交換済み | なし | 承認と拒否は固定、交換は条件 |
| 承認リクエスト | 拒否、使用済み、期限切れ | なし | 条件 |
| リフレッシュトークン | 交代済み、失効 | なし | 交代は固定、失効は書く値が常に同じなので条件が要らない |
| クライアントシークレット | 失効 | なし | 条件 |
| 同意、代行の付与 | 撤回 | 新しい付与 | 条件 |
| ログアウト通知 | 配信済み、失敗 | なし | 条件 |
| MCP のリソースサーバー | 無効 | 再有効化 | 条件（更新時刻） |
| API トークン | 失効 | なし | 条件。最初の失効の時刻を保つ |
| 署名鍵 | アーカイブ | なし | 排他と条件 |
| データ暗号化鍵 | 破棄、無効 | なし | 条件 |
| アプリケーション | 無効 | 再有効化 | 固定 |
| ワークロードの信頼設定と関連付け | 無効 | 再有効化 | 固定。鍵の取得の記録は条件 |
| プロビジョニングの接続 | 無効、隔離 | 再有効化、隔離の解除 | 固定 |
| プロビジョニングのタスク | 成功、配信の断念 | 断念したタスクの再試行 | 条件 |
| 予約した削除、フル同期 | 作成済み、取消し、完了 | なし | 条件 |
| Directory Connector | 無効 | なし | 条件（リビジョン） |
| 取り込みの実行 | 完了、打ち切り、破棄 | なし | 排他 |
| SSF のストリーム | 管理者による停止 | 管理者による再有効化 | 条件 |
| セキュリティイベントの配送 | 配送済み、配送の断念 | 断念した配送のやり直し | 条件 |
| 上流の OAuth の接続 | 再連携の待ち | 新しい連携 | 条件（トークンのバージョン） |
| 非同期ジョブ、監査とデータのエクスポート | 成功、失敗、取消し | なし | 条件 |

どの記録でも、行を削除した後に届いた更新は、行を作り直さない。更新は既存の行だけを変え、新しい行を作るのは `Create` だけだからである。

終端の状態を持つ記録を足すときは、この表に行を足す。固定か、読んでから書く条件で守る記録には、読み取りと書き込みの間に終端への遷移を確定させるテストを加える。
固定で守る記録では、変更を決めている間に別の更新が同じ行を書き終えられないことも、保存先の契約で確かめる。割り込みのテストは固定の前に割り込むので、固定が外れても失敗しない。
一つの更新文だけで判定と書き込みを終える記録と、ロックの中で読み直す記録には、割り込める箇所がないので、このテストは要らない。

## キーセット方式の一覧の索引

[キーセット方式](../application/api-guidelines.md#ページング方式)でページングする一覧は、先頭のページと続きのページの両方のクエリの `WHERE` と `ORDER BY` に一致する索引を持つ。
部分索引の条件は、クエリの述語と同じ式（`IS DISTINCT FROM` を含む）で書く。式が違うと、プランナーが部分索引を使えない。
並びのキーがテナントの中で一意でなければ、一意なカラムを索引の末尾に置き、同じ値の行の順序を決める。

| 索引 | 並び | 末尾で順序を決めるカラム |
| --- | --- | --- |
| `users_tenant_username_id_active_idx` | 削除されていない User のユーザー名 | `id` |
| `applications_tenant_name_id_idx` | Application の名前。名前はテナントの中で一意ではない | `id` |
| `oauth2_clients_pkey` | `client_id`。管理画面が従来から使う並び | なし（`client_id` はテナント内で一意） |
| `audit_events_tenant_occurred_idx` | 発生時刻の降順 | `id`。同じ時刻のイベントを並べる |
| `authentication_event_buckets_window_idx` | 集計の窓の開始時刻の降順 | `kind` と `key_hash`。件数は一意ではないので使わない |
| `risky_sign_ins_tenant_idx`、`risky_sign_ins_tenant_state_idx` | サインインの時刻の降順。後者は確認の状態で絞り込む | `id` |
| `provisioning_tasks_connection_idx` | 接続ごとの作成時刻の降順 | `id` |

## 期限付きの状態の耐久性

現在のスキーマでは、すべてのテーブルで状態を永続化する。
認証や認可の途中状態は、再起動や復旧をはさんでも有効期限まで引き継ぐ。
再送検知、流量制限、冪等要求の記録も、期限までは判定に使う。
たとえば流量制限のカウンタが失われると、上限に達した利用者に新しい枠を与えてしまう。

性能目標を下回った場合は、計測で特定した原因に応じて、更新の往復、ロックを保持する時間、容量、期限切れデータの掃除を見直す。
別のストアを検討する場合は、期限前に状態が消えないこと、ストアに到達できないときの判定、ストアをまたいだ更新の整合性、切り替え時の確定済みの書き込みの保持を確かめる。

## カラム型の選択

カラム型の選択を一貫させるため、値の種類ごとに次の型を使う。

| 値の種類 | 採用する型と制約 | 使わない型 | 理由と補足 |
| --- | --- | --- | --- |
| 長さに上限がない自由形式の文字列 | `TEXT` | 制約のない `varchar` | `TEXT` と同じ意味の型を二通りに書かない |
| 長さに上限がある文字列 | `TEXT` + `CHECK (char_length(col) <= N)`。フォーマットが固定された識別子は `CHECK (... ~ regex)` を併せて置く | `varchar(N)` | 上限を型宣言へ分けず、他の `CHECK` と同じ書き方で並べる。`N` の決め方は[文字列長の上限](../application/api-guidelines.md#文字列長の上限)に従う |
| IdMagic が採番する UUID バージョン 4 の ID | `UUID` | `TEXT` | Go 側は `string` で保持し、pgx に登録するテキスト用符号器が両者を変換する |
| `kid`、`scim_id`、発行したトークンの `jti` など、IdMagic が生成する文字列の ID | `TEXT` + `CHECK (char_length(col) <= N AND octet_length(col) <= N)` を 1 つの制約として置く | `UUID` | 上限は外部の入力を拒否するためではなく、生成が壊れたことを検知するためのものであり、生成する値の長さより余裕を持たせる |
| `entity_id` や `wtrealm` など、外部が値を決める ID | `TEXT`。索引の鍵の成分になる場合は `CHECK (char_length(col) <= N AND octet_length(col) <= M)` を 1 つの制約として置く | `UUID` | IdMagic が採番する値ではなく、UUID とも限らない。同じカラムに `CHECK` を 2 つ並べると psqldef の差分が収束しない |
| 時刻 | `TIMESTAMPTZ`。マイクロ秒の精度を正とし、スキーマで丸めない | タイムゾーンのない `TIMESTAMP` | タイムゾーンの解釈を読み手に委ねない |
| 有限の値集合 | `TEXT` + `CHECK (col IN (...))` | PostgreSQL の列挙型 | 値の追加に `ALTER TYPE` が必要で、[宣言的なスキーマ](schema-management.md#宣言的スキーマ)の差分取りと相性が悪い |
| 構造を持つ付随データ | `JSONB` | 結合、絞り込み、外部キー、一意性の制約の対象になる値を `JSONB` の中に置くこと | `JSONB` の中の値には、カラムと同じ制約と索引を宣言できない |

## `tenant_id` の保持区分

`users.id` は全テナントで一意である。
同じ CIMD の `client_id` を複数のテナントが許可できるため、`oauth2_clients` とそれを参照する外部キーは `(tenant_id, client_id)` の組を使う。
IdMagic が採番するクライアント ID は、部分一意索引で全テナントにわたる一意性を保つ。
子のテーブルは、検索、制約、保持期間、監査のいずれかに必要な場合に `tenant_id` を持つ。

| テーブルの種類 | `tenant_id` の扱い | 該当するテーブルの例 | 理由 |
| --- | --- | --- | --- |
| テナントに属する Aggregate | `tenant_id` カラムを置く | `users`、`groups`、`oauth2_clients` | Aggregate がどのテナントに属するかを、そのレコード自身が示す |
| テナント単位で外部に由来する自然キー | `tenant_id` を複合主キーの一部にする | `scim_user_refs` と `scim_group_refs` の `(tenant_id, scim_id)`、`oauth2_clients` の `(tenant_id, client_id)` | 同じ外部 ID を複数のテナントが使える |
| テナント単位で外部の ID を持つ親の子 | `tenant_id` を複合外部キーの一部にする | `consents`、`refresh_tokens`、`oauth2_client_sessions` | 同じテナントのクライアントを参照する |
| 全体で一意な親の子のうち、親の ID を要求で受け取って作り、`tenant_id` も持つもの | `tenant_id` を複合外部キーの一部にする | `provisioning_connections` | 別のテナントの親を指す行を、保存の時点で拒否する。親の ID だけの外部キーでは、別のテナントの親でも通る |
| 全体で一意な親の子 | 全体で一意な鍵で識別する | `password_history` の `user_id` | 親からテナントを特定でき、テナントごとの検索や保持期間を必要としない |
| 全体で一意な親の子のうち、不透明な値を鍵として毎回照合するもの | `tenant_id` カラムを置き、フェイルクローズな多層防御の条件として使う | `authentication_sessions`、不透明なトークン、認可コード、チャレンジを鍵とする一時的な認証情報 | Cookie 値などの不透明な鍵をすべてのリクエストで照合するため、親への結合なしにテナント境界を確かめる。テナントごとの有効な一覧にも使う |

## 可逆な秘密情報のエンベロープ暗号

データベースに保存する必要がある可逆なシークレットは、平文で保存しない。差し替え可能な `EnvelopeCrypto` プロバイダーのマスターキーでテナントごとの `DataEncryptionKey`（DEK）をラップし、その DEK で各シークレットを AEAD 暗号化する。AEAD と鍵セットの処理は [Tink](https://developers.google.com/tink) に委ね、nonce、認証タグ、追加認証データの組み立てを自作しない。

追加認証データには `(tenant, context, table, record id, field)` と DEK のバージョンを使う。このため、暗号文を別のテナント、テーブル、フィールドへ複製しても復号できない。

- `EnvelopeCrypto`（AEAD と鍵セットのポートと、マスターキー提供元のアダプター）は、業務上の Aggregate ではない技術上の共通機能なので、`idmagic/shared/security` に置く。
- DataKeys モジュールは、ラップされた DEK のメタデータとライフサイクル（初期化、ローテーション、無効化、破棄）だけを担い、暗号処理のポート自体は定義しない。
- ローテーションでは新しい DEK のバージョンを以後の書き込み用に有効化し、直前のバージョンを復号可能な `retiring` のまま残す。Jobs のジョブ種別とハンドラーの登録簿に登録した再開可能な再暗号化ジョブがすべての参照を移行し終えた後にだけ、古いバージョンを破棄できる。

  再暗号化の移行ポートにより、各モジュールは自身の一括再暗号化処理と残件数の算出を登録する。これにより、DataKeys はこのポートを利用するモジュールのスキーマへ依存しない。ローテーションは登録された移行処理ごとにジョブを自動投入し、いずれかの移行処理が残件を報告している間はラップされた DEK の消去を拒否する。
- アンラップに失敗した場合、プロバイダーへ到達できない場合、追加認証データが一致しない場合、または改ざんを検知した場合は、フェイルクローズで復号を拒否する。呼び出し元は平文へフォールバックしたり、項目を読み飛ばしたりしない。
- 管理 API の冪等応答もシークレットを含み得るため、本文と保存対象のヘッダーを一緒に暗号化する。共有の受付記録は `http_idempotency_response` の移行処理として参加し、期限切れの行も実際に削除されるまでは鍵の参照に数える。
- マスターキーの提供元は、OpenBao（Vault Transit 互換の HTTP API）と、運用者が渡す Tink の鍵セットのファイル（`DATA_KEY_PROVIDER=static`）である。どちらも指定せずに起動することはできない。提供元の選び方は[マスター鍵の提供元](../../modules/data-keys/features/master-key.md)が定める。
- HTTP の接点は `system_admin` に限定した制御面の管理 API だけである。`GET /api/admin/v1/data-keys/health` は各テナントで有効な DEK のバージョンとステータス、マスターキー提供元の名前と到達性を報告する。緊急のローテーションと無効化も同じ境界で公開する。どの応答も鍵素材を返さない。破棄は内部操作とし、管理用エンドポイントを公開しない。

署名鍵の秘密鍵はこの規範の対象ではない。`signing_keys.private_jwk` に何が入るかは `KeyProvider` の選択で決まり、その規範は [SigningKeys の集約](../../modules/signing-keys/data.md#集約) が定める。

DEK の破棄では `tenant_data_encryption_keys` のレコードを削除せず、`wrapped_dek` を `NULL` にして暗号学的に消去する。これにより、鍵素材を失った後も `active`、`retiring`、`disabled`、`destroyed` というライフサイクルの履歴を参照できる。
