# Provisioning のデータ

この文書は、Provisioning の Aggregate を扱う。

## 集約

| Aggregate | 境界の内側にあるもの | 他の Aggregate との関係 |
| --- | --- | --- |
| `ProvisioningConnection` | 接続先の `base_url`、認証、機能のトグル、スコープ、属性の対応付け、`DeprovisionPolicy`、信頼性の設定、健全性（隔離を含む）、`notification_email` | `Application` を一つ参照する |
| `RemoteResourceLink` | IdMagic の User または Group と、下流のリソース（リモートの ID、`externalId`、`etag`）の対応、下流で有効として反映したか、最後に反映したバージョン | `ProvisioningConnection` と、User または Group を参照する |
| `ProvisioningTask` | 操作の種類（`create`、`update`、`deactivate`、`delete`）、状態、冪等のキー、関連付けた Job | `ProvisioningConnection` を参照する |
| `ScheduledDeprovision` | 猶予期間つきの削除の予約。接続、User、削除のイベントのバージョン、期限、状態 | `ProvisioningConnection` と User を参照する |
| `FullResync` | フル同期の対象の数と状態 | `ProvisioningConnection` を参照し、`ProvisioningTask` を関連付ける |

- **判断**：反映済みの状態を `RemoteResourceLink` に持つ理由は、[反映済みの状態を RemoteResourceLink に保持する](decisions.md#反映済みの状態を-remoteresourcelink-に保持する)。

## テーブルの説明

### `provisioning_connections`

- `credential_oauth2_token_url`、`credential_oauth2_client_id`：`auth_method` が `oauth2_client_credentials` の接続がトークンを取得するための設定で、秘密ではない。秘密の client secret は `credential_secret` に暗号化して入る。`bearer_token` の接続では空文字である。
- `provisioning_connections_oauth2_credential_check`：上の二つが揃わない接続は `active` になれない。有効なまま置くと、動かない設定がプロビジョニングタスクの失敗としてしか現れず、原因が分からないまま残るためである。
- `provisioning_connections_application_fkey`：`tenant_id` を含めて `applications` を参照し、別のテナントのアプリケーションに接続を作れないようにする。
- `quarantine_reason`：連携先が返したエラー文。書き込み側が切り詰めるので、長さの制約で失敗するのは、切り詰めを通らない経路ができたときだけである。

### `provisioning_remote_links`

- `active`：下流のリソースを有効として反映したかを表す。照合がこれを User の有効状態と比べる。

### `provisioning_scheduled_deprovisions`

猶予期間つきの User の削除の予約。
期限が来るまでプロビジョニングタスクを作らず、再割り当てで取り消せる。

- `provisioning_scheduled_deprovisions_active_unique`：同じ接続と User に有効な予約を一つだけ置き、削除の通知が繰り返されても期限を延ばさない。

### `provisioning_full_resyncs`

Full Resync の一回分。
開始時に対象の数を確定し、対象のプロビジョニングタスクがすべて終端になると完了する。

### `provisioning_full_resync_tasks`

Full Resync が作ったプロビジョニングタスクとの関連付け。
一つのプロビジョニングタスクは高々一つの Full Resync に属する。
