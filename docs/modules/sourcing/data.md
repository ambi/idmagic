# Sourcing のデータ

この文書は、Sourcing の Aggregate を扱う。

## 集約

| Aggregate | 境界の内側にあるもの | 他の Aggregate との関係 |
| --- | --- | --- |
| `ScimUserRef` | テナント、SCIM の ID、内部の User の ID、作成したトークンの ID、sourceAnchor、任意の AD 認証の関連付けとその世代 | `User` と認証専用 `DirectoryConnector` を参照する |
| `ScimGroupRef` | テナント、SCIM の ID、内部の Group の ID | `Group` を参照する |
| `DirectoryConnector` | テナント、ID、表示名、状態、登録トークンのハッシュと有効期限、署名と暗号化それぞれの公開鍵と鍵の ID、委譲認証の有効状態、作成、登録、最終接続、無効化の時刻、完全再同期の無効化の件数と割合のしきい値、認証専用の場合は信頼する SCIM トークンの ID と AD UPN の保存先 | なし |
| `DirectoryUserCorrelation` | テナント、Connector、外部の不変 ID、内部の User の ID、最後に現れた実行 | `DirectoryConnector` と `User` を参照する |
| `DirectoryGroupCorrelation` | テナント、Connector、外部の不変 ID、内部の Group の ID、最後に現れた実行 | `DirectoryConnector` と `Group` を参照する |
| `PasswordChallenge` | tenant、Connector、設定の世代、暗号化鍵の ID、期限、配信前だけの暗号文、配信と結果の確定 | `DirectoryConnector` を参照する。結果は User の認証状態そのものではない |
| `IngestionRun` | テナント、ID、Connector、種類、状態、開始と完了の時刻、無効にした User の数、記録したバッチ（バッチの ID、項目のダイジェスト、項目ごとの結果、記録の時刻）、保留時の判定値と User と Group の候補、承認者と承認時刻、破棄時刻、候補ごとの適用の進捗、削除した Group の数、Group ごとに送られたメンバーの外部の不変 ID | `DirectoryConnector` を参照する |

- **判断**：取り込み元との対応（`ScimUserRef`、`ScimGroupRef`）は `User` と `Group` の Aggregate に埋め込まず、このモジュールの独立した Aggregate とする。埋め込むと、IdManagement の主体のモデルが取り込み元の存在を知ることになり、取り込み元の変更が IdManagement へ波及するからである。

用語集の `IdentitySource`、`IngestionRun`、`SourceCursor` は、取り込み元の種類が増えたときの概念であり、現在の `scim` の機能は実体を持たない。

`directory` の機能では `DirectoryConnector` が `IdentitySource` を兼ね、`DirectoryUserCorrelation` と `DirectoryGroupCorrelation` が `SourceCorrelation` に当たり、`IngestionRun` が実体を持つ。`SourceCursor` は Connector の手元だけにあり、実体を持たない。

- **判断**：`DirectoryUserCorrelation` は `ScimUserRef` とテーブルを共有しない。SCIM の対応は IdMagic が採番した ID を鍵とし、Directory の対応は Connector と外部の不変 ID の組を鍵とし、完全な再同期のために最後に現れた実行を持つ。共通するのは User を指すことだけである。
モジュールのルートにはファサードと組み立てだけを置き、複数の取り込み元に実在する共通点が判明するまでは、共通の機構を作らない。

## テーブルの説明

### `directory_connectors`

- `enrollment_token_hash`：未使用の登録トークンの SHA-256 の 16 進表記。登録と無効化で `NULL` にする。
- `scim_source_token_id`：信頼する SCIM の API トークンの ID。値がある Connector は認証専用になる。

### `scim_user_refs`

`source_token_id` と `source_anchor` は作成元から受け取った関連付けの根拠を記録する。
認証の対応は `delegation_connector_id` と `delegation_external_id` に保持する。
解除はこれらを空にして `delegation_revision` を進める。
既存の対応に作成元の記録がない場合は AD 認証の関連付けを拒否する。

### `directory_user_correlations`

- `external_id`：`objectGUID` や `entryUUID` のような外部の不変 ID。正規化せずに比べる。
- `ad_object_sid`：AD の利用者 SID。空の場合は Kerberos の自動対応に使えない。同じ Connector に複数の対応があれば検索を拒否する。
- `last_seen_run_id`：対応が最後に現れた取り込みの実行。完全な再同期の完了が、現れなかった対応を探すのに使う。

### `directory_password_challenges`

認証用の短命な配送状態。
平文とパスワードのハッシュを持たず、配信時に暗号文を消す。

### `directory_ingestion_runs`

- `batches`、`items`：記録したバッチの結果の和。バッチを記録するときに同じトランザクションで足す。

### `directory_ingestion_batches`

- `digest`：項目の SHA-256 の 16 進表記。同じ ID で項目の違う再送を拒否するのに使う。
- `results`：項目ごとの外部の不変 ID、結果、エラーコードの配列。
- `recorded_sequence`：記録した順に並べるための値。

## 所有者への書き込みと由来の表示

外部の表現を正規の Aggregate へ投影し、User と Group への書き込みは `IdentityWrites` から所有者へ委ねる。
作成時の対応表は、記録の作成と同じトランザクションで確定する。
由来の表示には `source_idmanagement` が実装する IdManagement の照会ポートを使う。表示側が受け取るのは SCIM の対応の有無である。
