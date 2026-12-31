# プロビジョニングタスクの実行

## 概要

この文書は、`worker` がプロビジョニングタスクを実行して下流へ反映する仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | 実行の時点の属性による下流への反映、409 の衝突と 404 の消失の解決、一時的な失敗の再試行、配信不能、属性の対応付けの検証 |
| 行為者 | System（`worker` の Job のハンドラー）、テナント管理者（配信不能のタスクの再試行） |
| 扱わないもの | タスクを作ることは[同期](synchronization.md)が扱う |

## モデル

タスクは、実行の時点の User と Group から属性を読む状態に基づく仕組みである。
下流のリソースは IdMagic を記録の正とする写し（Mirror）であり、下流での手動の変更は、次のタスクで上書きされる。

## 状態遷移

### ProvisioningTaskLifecycle

`ProvisioningTask.status` の状態遷移を表す。`pending` で作成し、ディスパッチャーが Jobs の `Job` を投入して関連付けると `in_flight` に遷移する。関連付けられずに残っていた `Job` が始まった場合は、その `Job` が自身を関連付けて `in_flight` にしてから実行する。Jobs 側で再試行している間は `in_flight` のまま保持し、`succeeded` または `dead_letter` で終了する。

実行開始時に隔離または無効を観測した場合は、前の `job_id` を保った `pending` に戻し、有効かつ非隔離へ戻った後の再投入を待つ。
管理者が `dead_letter` のタスクを再試行すると、同じタスクを前の `job_id` を保った `pending` に戻し、次の投入で新しいジョブを関連付ける。

遷移の表の管理者による再試行、隔離による保留、無効化による保留は遷移の契機の名前であり、ドメインイベントとしては発行しない。

<!-- spec:state-machine idmagic/provisioning/testdata/ProvisioningTaskLifecycle.statemachine.json -->

| State | Kind | Meaning |
| --- | --- | --- |
| pending | initial | 作成直後または再試行の後。Job の関連付けを待つ |
| in_flight | — | Job を関連付け、Jobs 側の再試行を含めて実行中である |
| succeeded | terminal | 下流への反映が完了した |
| dead_letter | — | 実行できずに終了した。管理者が再試行できる |

| From | Event | Guard | To | Effects |
| --- | --- | --- | --- | --- |
| pending | ProvisioningTaskStarted | — | in_flight | job_id を設定する |
| in_flight | UserProvisioned | `source_type == 'user'` | succeeded |  |
| in_flight | UserDeprovisioned | `source_type == 'user'` | succeeded |  |
| in_flight | GroupPushed | `source_type == 'group'` | succeeded |  |
| in_flight | UserProvisioningFailed | — | dead_letter |  |
| in_flight | 隔離による保留 | — | pending | 前の job_id を保持する |
| dead_letter | 管理者による再試行 | — | pending | 前の job_id を保持する |
| in_flight | 無効化による保留 | — | pending | 前の job_id を保持する |

| State | ディスパッチ | 試行の成功 | 試行の失敗 | 管理者による再試行 | 隔離による保留 | 無効化による保留 |
| --- | --- | --- | --- | --- | --- | --- |
| pending | → in_flight（隔離中または無効なら何もしない） | 何もしない | 何もしない | 拒否：409 provisioning_conflict | 何もしない | 何もしない |
| in_flight | 何もしない | → succeeded | 何もしない（一時的な失敗で、試行が上限未満）<br>→ dead_letter（試行が上限に達したか、必須の属性を解決できない） | 拒否：409 provisioning_conflict | → pending | → pending |
| succeeded | 何もしない | 何もしない | 何もしない | 拒否：409 provisioning_conflict | 何もしない | 何もしない |
| dead_letter | 何もしない | 何もしない | 何もしない | → pending | 何もしない | 何もしない |

<!-- /spec:state-machine -->

## 操作

### worker によるタスクの実行

#### REQ-PROVISIONING-007 下流の 409 衝突は既存リソースへの関連付けとして解決する

- `worker` が作成のタスクで下流へ POST して 409 を受けたとき、Provisioning は、`conflict_match_attribute`（デフォルト `userName`）で下流の既存のリソースを探し、`RemoteResourceLink` を作り、タスクを `succeeded` にし、`UserProvisioned` を発行する。
- `RemoteResourceLink` がある間、`worker` がタスクを実行したとき、Provisioning は、そのリンクのリソースを PATCH で更新する。
- 下流の応答を待つ間に新しいバージョンのタスクがリンクを保存したとき、Provisioning は、古いタスクの結果でリンクを置き換えない。
- `worker` がタスクを実行するとき、Provisioning は、実行の時点の User と Group の属性を読み、下流での手動の変更を上書きする。
- **例**：EX-PROVISIONING-007-01

#### REQ-PROVISIONING-008 下流で消失したリソースは、無効化のタスクを除き、404 の検出後に再作成する

- `worker` が作成または更新のタスクで下流へ PATCH して 404 を受けたとき、Provisioning は、下流へ新たに POST し、`RemoteResourceLink.remote_id` を更新し、タスクを `succeeded` にし、`UserProvisioned` を発行する。
- `worker` が無効化のタスクで下流へ PATCH して 404 を受けたとき、Provisioning は、下流へ POST せず、`RemoteResourceLink` を消し、タスクを `succeeded` にし、`UserDeprovisioned` を発行しない。
- **例**：EX-PROVISIONING-008-01、EX-PROVISIONING-008-02

#### REQ-PROVISIONING-009 下流の一時的な 429 と 5xx はバックオフして再試行し、復旧後に収束する

- 下流が 429 か 5xx を返し、Job の試行が上限未満の場合、Provisioning は、Jobs の再試行を予定し、タスクを `in_flight` のまま残す。
- 下流が `Retry-After` を伴う 429 を返した場合、Provisioning は、`Retry-After` の時間まで次の試行の待ち時間を延ばす。
- 下流の復旧の後の試行が成功したとき、Provisioning は、タスクを `succeeded` にし、`UserProvisioned` を発行する。
- **例**：EX-PROVISIONING-009-01

#### REQ-PROVISIONING-018 必須の属性マッピングを解決できないプロビジョニングタスクはフェイルクローズで失敗する

- 必須の属性マッピングの値を対象から解決できない場合、Provisioning は、下流へ何も送らず、試行の上限を待たずにタスクを `dead_letter` にし、`UserProvisioningFailed` を発行する。
- **例**：EX-PROVISIONING-018-01

#### REQ-PROVISIONING-020 隔離中または無効の接続のタスクは送信せず保持し、有効かつ非隔離へ戻った後に再開する

- タスクの実行開始時に接続が隔離中または無効の場合、Provisioning は、資格情報を取得せず下流へ何も送らず、タスクを前の `job_id` を持つ `pending` に戻して保持する。
- 隔離または無効化によってタスクを保留したとき、Provisioning は、タスクの成功と失敗のイベントを発行せず、接続の連続失敗数を変えず、フル同期を完了させない。
- 接続が有効かつ非隔離へ戻り、保留したタスクを再投入したとき、Provisioning は、同じタスクを新しいジョブで実行する。
- 保留済みまたは新しいジョブを関連付けたタスクに対して古いジョブを再実行された場合、Provisioning は、下流へ何も送らず、タスクと接続を変えない。
- 保留の保存に失敗した場合、Provisioning は、ジョブへエラーを返し、タスクの成功と失敗のイベントを発行せず、接続の連続失敗数を変えない。
- **判断**：保持する理由と再開の境界は、[無効化を未完了タスクの一時停止として扱う](../decisions.md#無効化を未完了タスクの一時停止として扱う)。

#### REQ-PROVISIONING-022 削除済みタスクのジョブは送信も記録もせず正常終了する

- ジョブの実行時に対象のプロビジョニングタスクが削除済みの場合、Provisioning は、資格情報を取得せず下流へ何も送らず、ジョブを正常終了する。
- 削除済みタスクのジョブを終了するとき、Provisioning は、タスクの成功と失敗のイベントを発行せず、接続の連続失敗数を変えず、フル同期を完了させない。
- 接続を同じ Application に再登録した後に削除前のタスクのジョブを実行された場合、Provisioning は、新しい接続とタスクを変更せず、下流へ何も送らず正常終了する。
- タスクの取得に失敗した場合、Provisioning は、再試行できるようジョブへエラーを返し、下流へ何も送らない。

#### REQ-PROVISIONING-010 試行上限を超えたプロビジョニングタスクは dead_letter となり、管理者が手動で再試行できる

- 最後の試行も失敗した場合、Provisioning は、タスクを `dead_letter` にし、`UserProvisioningFailed` を発行する。
- 下流の応答を待つ間に別のジョブがタスクを `succeeded` か `dead_letter` にしたとき、Provisioning は、遅れて終わったジョブの結果でタスクを変えず、そのジョブのイベントを発行しない。
- 管理者が `dead_letter` のタスクを再試行したとき、Provisioning は、タスクを前の `job_id` を持つ `pending` に戻し、`last_error` を消し、200 とタスクを返す。
- 断念したジョブが Jobs で終わる前に再試行したタスクを投入するとき、Provisioning は、そのジョブではなく新しいジョブを関連付ける。
- 管理者がタスクを一覧または取得したとき、Provisioning は、接続のタスクを `status` と `source_type` の絞り込みとカーソルで返す。
- `dead_letter` でないタスクの再試行を要求された場合、Provisioning は、409 と `provisioning_conflict` で拒否する。
- 未知の `status` か `source_type`、別の絞り込みで発行したカーソルを受けた場合、Provisioning は、400 と `invalid_request` で拒否する。
- **例**：EX-PROVISIONING-010-01、EX-PROVISIONING-010-02

### 管理者によるユーザーごとの確認

#### REQ-PROVISIONING-023 管理者はユーザーの停止が連携先ごとにどこまで反映されたかを確認できる

- 管理者がユーザーのプロビジョニングの状況を要求したとき、Provisioning は、そのユーザーを適用範囲に含む接続、下流にリンクのある接続、いまの停止のタスクがある接続だけを、アプリケーションの名前とともに返す。
- 接続を返すとき、Provisioning は、ユーザーの無効化に対してその接続が行うことを、下流の停止、接続の再開まで保留、何もしない、のいずれかで示す。
- 接続を返すとき、Provisioning は、下流にリソースがないか、有効か、停止済みかを、`RemoteResourceLink` に記録した最後の反映で示す。
- ユーザーが有効でない間、接続を返すとき、Provisioning は、ユーザーの状態がいまの値に変わった後に作った最新の無効化または削除のタスクを返し、その状態から待機、実行中、成功、失敗を示す。
- ユーザーが有効でなく、該当するタスクがない間、接続を返すとき、Provisioning は、以前の停止が成功していても、記録なしと示す。
- ユーザーが有効な間、接続を返すとき、Provisioning は、過去の停止のタスクを返さない。
- 存在しないユーザーか別のテナントのユーザーを指定された場合、Provisioning は、404 と `user_not_found` で拒否する。
- `admin` のロールを持たない利用者に要求された場合、Provisioning は、403 と `access_denied` で拒否する。
- 管理画面で管理者がユーザーの無効化の確認を開いたとき、Provisioning は、IdMagic の中で止まるものとは分けて、連携先ごとに行うことを示す。
- 管理画面が状況を取得できない場合、Provisioning は、確認できないことを示し、無効化の操作を妨げない。
- **判断**：記録なしが表すことは、[停止の記録の読み方](#停止の記録の読み方)に書く。

## セキュリティ上の考慮

`worker` が下流へ示すのは、接続に保存した資格情報だけである。

## 実現方式

### 停止の記録の読み方

タスクには保持期間がなく、接続を削除したときにだけ消える。
したがって接続がある限り、記録なしは、いまの停止に対するタスクをまだ作っていないことを表し、古い記録が消えたことは表さない。

タスクを作っていない理由は、いまの適用範囲、接続の状態、無効化の機能の有無と、下流のリンクから読み取れる。
停止した時点で適用範囲の外だったかどうかは記録していないので、示すのは現在の値である。
削除した接続の結果は残らないので、示さない。
猶予期間つきの削除の予約はタスクではないので、期限が来てタスクになるまで記録なしと示す。

停止の成功は、IdMagic が下流の応答を受けたことを表す。
下流が独自に持つ認証セッションの失効は表さない。

### 信頼性

ディスパッチャーは、ジョブの投入、`active_jobs` の加算、タスクへの関連付けを、タスクごとに一つのトランザクションで確定する。
ジョブは確定するまで worker から見えないので、関連付けより先に始まることはない。
途中で停止すれば三つとも巻き戻り、タスクは次の周期で投入し直される。
別のディスパッチャーが先に関連付けていたときも、自身の投入を巻き戻す。
イベントは確定の後に発行する。

ローリング更新の途中では、投入と関連付けを別々に確定する旧バージョンの worker も動く。
その worker が残した未関連付けのジョブは、次の投入の重複排除で見つかれば、新しいジョブの代わりに関連付けられる。
先に始まった場合は、自身の重複排除キーが `pending` のタスクの次の投入のキーと一致すれば、ディスパッチャーと同じ条件付きの更新で自身を関連付ける。
関連付けは一方だけが成功するので、`ProvisioningTaskStarted` は一度だけ発行される。
キーが一致しないジョブは古いジョブなので、何もせず完了する。

保留は関連付けたジョブの一致を条件にタスクを pending に戻し、前の job_id を記録する。
次の関連付けも、走査時に読んだ前の job_id と保存済みの値の一致を条件とし、遅れて関連付ける worker による古いジョブへの巻き戻しを防ぐ。
走査の索引は前の job_id の有無で絞らず、保留も pending の走査対象に含める。

次の投入ではタスクの冪等キーに前の job_id を添えた重複排除キーを使う。
解除と前のジョブの完了が競合しても、実行中の古いジョブへ再び関連付けないためである。

前のジョブは保留の保存後に完了し、プロビジョニングの成功や失敗として扱わない。
管理者の再試行も前の job_id を残す。タスクが `dead_letter` になってからジョブが Jobs で終わるまでの間に再試行すると、同じ重複排除キーでは終わりかけのジョブが返り、タスクが `in_flight` のまま残るためである。

保留後に worker が停止して古いジョブを再実行しても、タスクの状態と job_id の照合で何もせず完了できる。
