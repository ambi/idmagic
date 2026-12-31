# IdManagement のデータ

この文書は、IdManagement の Aggregate の永続化、保持と削除を扱う。
カラムと索引の定義はスキーマファイル（`infra/schema/postgres.sql`）が、データの区分ごとの消え方はシステムの[データライフサイクル設計](../../design/data/lifecycle.md)が定める。

## 集約

主体の Aggregate root は `User`、`Group`、`Agent` の三つであり、属性定義の集合も独立した Aggregate として持つ。

| Aggregate | 境界の内側にあるもの | 他の Aggregate との関係 |
| --- | --- | --- |
| `User` | 属性（`attributes`）、必須操作 | `Group` のメンバーになる。`Agent` の所有者になる |
| `Group` | `GroupMembership`、`DynamicGroupRule`、`GroupRoleDelegation`、上流管理の印 | メンバーの `User` を ID で参照する |
| `Agent` | `AgentCredentialBinding` | 所有者の `User` または `Group` と、バインドする `OAuth2Client` を ID で参照する |
| `AgentObservation` | 外部の主体の報告の属性と、管理者の決定 | 確認した `Agent` を ID で参照する。`Agent` の第二の正本ではない |
| `TenantUserAttributeSchema`、`TenantGroupAttributeSchema` | User と Group のカスタム属性の定義 | `Tenant` を `tenant_id` で参照する |

境界の内側にあるものは、その Aggregate root を経由せずに参照しない。
`User` の実効ロールは、直接付与したロールと、所属する `Group` から付与可能なロールの和集合である。
自動所属の Group は、現在のロール一覧と規則の式への明示承認がある業務ロールだけを加える。
判定は [REQ-IDMANAGEMENT-092](features/group.md#実効ロールの解決) が定める。

### 値オブジェクト

| 値 | 使う項目 | 正規化 | 比較 | 一意性の範囲 |
| --- | --- | --- | --- | --- |
| 名前 | `User` の `preferred_username`、`Group` の `name`、`Agent` の `name` | 前後の空白を除き、残りを入力された表記のまま保存し、表示する | Unicode の case folding をした値どうしで比較し、大文字と小文字を区別しない | 同じテナントの、削除されていない同じ種類の Aggregate |
| メールアドレス | `User` の `email` | 前後の空白を除き、残りを表記のまま保存する。空になる値は設定しない | 名前と同じく、case folding をした値どうしで比較する | 同じテナントの削除されていない `User` |

- **判断**：名前を大文字と小文字を区別せずに比較するのは、主要な IdP（Okta、Entra ID、Google Workspace、AWS IAM）と SCIM の `userName`（`caseExact: false`）に合わせるためである。表記を保つのは、Okta と Entra ID と同じく、利用者が入力した表記を表示するためである。
- **判断**：比較には小文字への変換ではなく case folding（Unicode のデフォルトの caseless matching）を使う。小文字への変換では、`ß` と `SS`、語末の `ς` と `Σ` のように、大文字と小文字だけが異なる表記が一致しない。
- **判断**：メールアドレスをテナントの中で一意にするのは、Google Workspace、Keycloak、Auth0 と同じく、メールアドレスで User を一人に決められるようにするためである。
- メールアドレスとして受け付けるのは、表示名と山括弧を含まない addr-spec として読める値である。RFC 6532 の国際化されたアドレスも受け付ける。`Group` の `email` も同じ書式に従う。
- **判断**：書式は RFC 5322 と RFC 6532 の addr-spec の構文に従い、ドメインにドットを求めるような独自の制約を足さない。国際化されたアドレスを受け付けるのは、上流の IdP と SCIM が渡すアドレスで User の作成を失敗させないためであり、比較に case folding を使うこととも合う。

## 永続化

| Aggregate | 永続化の単位 |
| --- | --- |
| `User` | 一つの Aggregate を一つのレコードとして保存する。属性は疎な対応表として保存し、値を設定したキーだけが領域を使う |
| `Group` | `Group` を経由して保存し、メンバーシップと規則を単独で変えない |
| `Agent` | `Agent` を経由して保存する |
| `AgentObservation` | テナント、`issuer`、`subject` の組に一行を保存する。確認は `agents` への外部キー（`ON DELETE SET NULL`）で表す |

User の状態の一次情報は、`lifecycle.status` と `status_changed_at` の組だけである。
遷移の時刻の記録は、`UserDisabled` や `UserDeleted` などのイベントに残す。

CSV の行の確定は、IdManagement の行、同じ Tx の Tenancy の使用量、Audit の監査、Authentication のパスワードの履歴をまとめて保存する。
他モジュールのテーブルへ直接書かず、所有者の `RecordWriterInTxCapturing` と `PasswordHistoryWriterInTx` を組み立て地点が渡す。

PostgreSQL の保存先の構築と、CSV の行の確定に必要な依存の組み立てを分ける。
後者は、同じトランザクションに参加する各所有者の操作を必須の依存として受け取る。

監査の検索対象は、User の行では対象 User、Group とメンバーシップの行では行為者とし、payload の意味と区別して明示する。

## 保持と削除

| データ | 保持と削除 |
| --- | --- |
| `User` | 完全削除は物理削除ではなく、Tombstone へ置き換える。`sub` は保持し、再利用しない。ユーザー名の一意性の索引は削除済みの User を除外するので、Tombstone の値は将来の User と衝突せず、解放した名前は再び使える |
| CSV の成果物 | テナント単位の不変な成果物ストアに保存し、上限付きのまとまりで書く。成果物と同じ大きさの単一のデータベース値を作らない。Batch は、入力の期限を過ぎた非終端のインポートを Jobs の公開操作で取り消してから、成果物を分割片ごと消す。保持期限と消去要求との関係は REQ-IDMANAGEMENT-080 が定める |
| データエクスポートのファイル | 状態 `expired` へ遷移すると、ファイル本体を消し、メタデータと監査記録だけを残す |
| `AgentObservation` | 最終の観測時刻から 180 日を過ぎた未決定と除外の観測を、Batch の保持期限の削除が消す。確認した観測は Agent がある間は残す（REQ-IDMANAGEMENT-102） |

保持期限の判定には、成果物ストアが返す保存時刻を使う。
適用のジョブは、同じテナントと種類のプレビューから入力の参照を解決する。
掃引は非終端のインポートをページ単位で読み、Jobs に取り消しを委ね、枠の返却とイベントの発行を保つ。
参照の確認または取り消しの失敗は、その実行の成果物の削除を止める。
取り消しと削除は一つのトランザクションではなく、失敗後の掃引が未完了のジョブから再開する。

## 排他と一意性

IdManagement は、User、Group、Agent、動的グループの規則を、新しい行だけを作る操作と、行を `FOR UPDATE` で固定して読み直した最新の値へ変更を当てる操作で保存する。
保存先は、先に読んだ Aggregate で既存の行を置き換える操作を持たない。

Group の更新は `role_delegation` を変えず、`upstream_managed` を解除しない。
承認と取消しだけが、専用の保存操作で `role_delegation` と更新時刻を変える。

所属経由の参照は、Group と現在の規則を同じ読み取りで取得し、承認のロール一覧と式を照合する。
User を記録するほかのモジュールのために、トランザクションに参加する書き込み先も同じ更新操作を公開する。

書き手ごとの保存の形は[同時の更新と排他](../../design/data/database.md#同時の更新と排他)に従う。

同時に重なってはならない結果は、次の仕組みで守る。

| 守る結果 | 仕組み |
| --- | --- |
| 名前の一意性 | User、Group、Agent の表に、[名前](#値オブジェクト)の比較キー（Go の一つの関数で作る case folding の値）を保存する列を置き、テナントとその列の組に一意索引を張る。User の索引は削除されていない行に限る。アプリケーションの判定と制約が同じキーを使うので、データベースのロケールに左右されない |
| メールアドレスの一意性 | 制約を置かず、作成と更新のユースケースが比較キーの列で検索して判定する。SCIM の取り込みは重複を書けるためである |
| `unique` の属性の値の一意性 | User の保存が、同じトランザクションで一意性の表（`user_unique_attribute_values`）に、削除されていない User の比較キーを書く。表の主キー（テナント、属性のキー、比較キー）の違反は保存の失敗になる。`case_insensitive` の比較キーはユーザー名と同じ正規化を使う。保存はテナントの属性スキーマの行を共有の固定で読み、属性の一意性と比較規則を変更するスキーマの保存は、排他の固定で既存の値を表へ写す |
| 同じメンバーシップを二つ作らない | Group と User の組の一意性の制約と `ON CONFLICT DO NOTHING` |
| テナントのリソース上限 | 使用量の加算を、上限の条件付きの一つの更新文で行う。上限を超える加算は行を更新せず、上限の超過として返る |
| User の変更と所属を一緒に確定する | User の保存が、同じトランザクションで所属も改める。全件の再評価は、テナントの助言ロックで進行中の保存を待ってから読む（[User の変更と全件の再評価の競合](features/dynamic-group.md#user-の変更と全件の再評価の競合)） |
| 同じ再評価のジョブを重ねない | ジョブの `dedup_key` と、`queued` と `running` のジョブに限った部分一意索引 |
| 観測の決定を上書きしない | 未決定の行だけを更新する条件付きの更新 |
| 観測の件数の上限 | テナントの助言ロックの下で数えてから保存する |
| CSV の適用と同時の変更 | 適用は現在の状態に対して計画をやり直す（[CSV の転送の実現方式](features/csv-transfer.md#実現方式)） |

それ以外の更新は後勝ちである。
二人の管理者が同じ User を同時に読んで更新すると、後に保存した更新が先の更新の項目を上書きする。

## テナントの属性スキーマ

`TenantUserAttributeSchema` は `Tenant` に埋め込まず、`tenant_id` をキーとする独立した Aggregate にする。
スキーマはテナントの設定より頻繁に変わり、テナントを削除するときに明示的なカスケードが要るからである。

`TenantGroupAttributeSchema` も独立して保存する。
User のスライスは `tenant_user_attribute_schemas`、Group のスライスは `tenant_group_attribute_schemas` の型、検証、保存と管理ユースケースを担当する。
HTTP はそれらのユースケースを呼び、Tenancy の管理用の型や保存先の変換を経由しない。

参照の照会とスキーマの保存を新しいトランザクションへまとめず、既存値の一意性の検査とテナント削除の cascade は保存先が担う。

## テーブルの説明

### `users`

- `lifecycle`：状態を設定していない User は、空文字の `status` を持つ。
- `users_tenant_lifecycle_status_active_idx`：状態で絞り込んだ件数の索引。空文字の `status` を `active` として扱う。
- `users_tenant_purge_candidates_idx`：保持期限の削除が読む完全削除の候補（`pending_deletion` の User と、`pending_purge` を持つ User）に限る索引。

### `email_change_tokens`

メールアドレス変更の確認トークン。
Authentication の `password_reset_tokens` と同じ規範に従う。

- `new_email`：用途ごとのペイロード。トークンの共通の処理は中身を解釈しない。

### `agents`

- `kind`：デフォルト値を持たない。区分は承認なしでトークンを発行してよいかを決める（REQ-OAUTH2-050）ので、省略をデフォルト値で補うとどちらへ倒しても誤る。登録時に必ず与える。

### `agent_observations`

外部の発見器がカタログした未確認の観測。
Agent の第二の正本ではなく、認可とトークンの発行はこの表を読まない。

- `confirmed_agent_id`：値があれば確認済みを表す。Agent の削除と同じ確定で解除する。
