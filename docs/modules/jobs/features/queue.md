# 永続キュー

## 概要

この文書は、ジョブの投入、取得、リース、再試行、配信不能、レーンの隔離、テナントの境界の仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | 投入と重複の排除、レーンごとの取得とリース、ハートビート、再試行と配信不能、レーンの登録の検証、実行の文脈のテナントへの固定 |
| 行為者 | System（ジョブを投入するモジュールのユースケースと、`worker` の実行環境） |
| 扱わないもの | ジョブの参照と取り消しは[ジョブの管理](admin.md)が扱う |

## モデル

配送の保証は少なくとも 1 回である。
取得のたびに `attempts` を増やし、リースの所有者と期限を設定する。
完了を報告できるのは、リースの所有者だけである。
ハンドラーは冪等でなければならず、重複排除のキーと、利用側自身の一貫性の境界を使う。

`dedup_key` を伴う投入は、`(tenant_id, dedup_key)` に一致する未終端のジョブがあれば新しく作らず、既存の参照を返す。

レーンが与えるのは順序ではなく、キャパシティの隔離である。
`bulk` の滞留がどれだけ積み上がっても、`latency_sensitive` の実行枠を奪わない。
レーンの中に数値の優先度はない。
取得の候補はおおむね `run_at` の古い順だが、並行の実行、複数のプロセス、同じ時刻のジョブがあるので、開始の順序も完了の順序も保証しない。

- **判断**：レーンを種類の登録で決める理由は、[実行レーンを呼び出し元ではなく JobKind の登録で決める](../decisions.md#実行レーンを呼び出し元ではなく-jobkind-の登録で決める)。
- **判断**：少なくとも 1 回とする理由は、[配送を少なくとも 1 回とし冪等性をハンドラーに任せる](../decisions.md#配送を少なくとも-1-回とし冪等性をハンドラーに任せる)。

## 状態遷移

### JobLifecycle

`worker` が取得すると `queued` から `running` へ遷移する。実行に失敗した場合、`attempts` が `max_attempts` 未満ならバックオフを伴って `queued` に戻り、上限に達していれば配信不能を表す `failed` へ遷移する。リースを持つ `worker` が止まり、リースの期限を過ぎた `running` のジョブは、別の `worker` が取得し直す。`succeeded`、`failed`、`canceled` は不可逆の終端状態である。

<!-- spec:state-machine backend/jobs/testdata/JobLifecycle.statemachine.json -->

| State | Kind | Meaning |
| --- | --- | --- |
| queued | initial | 取得待ち。`run_at` に達すると自分のレーンの `worker` が取得できる |
| running | — | `worker` がリースを持ってハンドラーを実行している |
| succeeded | terminal | ハンドラーが正常終了した |
| failed | terminal | 試行上限に達し、配信不能として確定した |
| canceled | terminal | 終端に達する前に取り消した |

| From | Event | Guard | To | Effects |
| --- | --- | --- | --- | --- |
| queued | JobStarted | — | running |  |
| running | JobStarted | `lease_expires_at` を過ぎた | running |  |
| running | JobSucceeded | — | succeeded |  |
| running | JobFailed | `attempts >= max_attempts` | failed |  |
| running | JobRetried | `attempts < max_attempts` | queued |  |
| queued | JobCanceled | — | canceled |  |
| running | JobCanceled | — | canceled |  |

| State | 取得 | 成功の報告 | 失敗の報告 | 取り消し |
| --- | --- | --- | --- | --- |
| queued | → running（`run_at` に達した）<br>何もしない（`run_at` の前） | 何もしない | 何もしない | → canceled |
| running | → running（リースの期限を過ぎた）<br>何もしない（リースの期限の前） | → succeeded | → queued（`attempts` が上限未満）<br>→ failed（`attempts` が上限） | → canceled |
| succeeded | 何もしない | 何もしない | 何もしない | 拒否：409 job_not_cancelable |
| failed | 何もしない | 何もしない | 何もしない | 拒否：409 job_not_cancelable |
| canceled | 何もしない | 何もしない | 何もしない | 拒否：409 job_not_cancelable |

<!-- /spec:state-machine -->

## 操作

### 利用側のモジュールによるジョブの投入

#### REQ-JOBS-002 ジョブを投入すると `worker` が実行して成功する

- 利用側のモジュールがジョブを投入したとき、Jobs は、`max_attempts`（省略時は 5）、`run_at`（省略時は投入の時刻）、種類に登録したレーンを持つ `queued` のジョブを作り、`JobEnqueued` を発行する。
- `worker` が `run_at` に達した `queued` のジョブを取得したとき、Jobs は、`attempts` を一つ増やし、リースの所有者と期限（デフォルト 5 分後）を設定して `running` にし、`JobStarted` を発行する。
- ハンドラーが正常に終わったとき、Jobs は、ジョブを `succeeded` にし、`result` を保持し、`JobSucceeded` を発行する。
- Jobs は、ジョブを少なくとも 1 回配送し、開始の順序と完了の順序を保証しない。
- **例**：EX-JOBS-002-01

#### REQ-JOBS-007 同じ dedup_key の lifecycle_workflow_run は重複して投入されない

- `(tenant_id, dedup_key)` に一致する終端でないジョブがある間、同じ `dedup_key` の投入を受けたとき、Jobs は、新しいジョブを作らず、既存のジョブの参照を返す。
- **例**：EX-JOBS-007-01

#### REQ-JOBS-008 API プロセスでの投入に失敗しても定期ディスパッチャーが未関連付けの実行を回収する

- `worker` のプロセスの定期のディスパッチャーが `job_id` のない `queued` の実行を走査したとき、Jobs は、`dedup_key=lifecycle-workflow-run:{run_id}` でジョブを投入させ、その実行に関連付けさせる。
- **例**：EX-JOBS-008-01

### worker によるジョブの実行

#### REQ-JOBS-003 同じ Job を再試行してもハンドラーの副作用は 1 回分だけ観測される

- 同じジョブを再び配送したとき、Jobs は、ハンドラーに `dedup_key` と利用側の一貫性の境界で冪等に判定させ、外部への通知を重複させない。
- **例**：EX-JOBS-003-01

#### REQ-JOBS-004 `worker` が異常終了してもリース失効後に別の `worker` が再取得する

- リースの所有者でない `worker` が完了を報告した場合、Jobs は、ジョブを変えない。
- `running` のジョブのリースの期限を過ぎた後、別の `worker` が取得したとき、Jobs は、`attempts` を一つ増やし、新しいリースで `running` を続ける。
- **例**：EX-JOBS-004-01

#### REQ-JOBS-009 bulk レーンに未処理ジョブが滞留しても latency_sensitive ジョブは専用実行枠で取得される

- `worker` がジョブを取得するとき、Jobs は、自分のレーンのジョブだけを `run_at` の古い順に取得し、ほかのレーンの滞留に実行枠を譲らない。
- `bulk` のレーンに滞留がある間、`latency_sensitive` のジョブを投入したとき、Jobs は、`latency_sensitive` のレーンの `worker` に直ちに取得させる。
- **例**：EX-JOBS-009-01

#### REQ-JOBS-011 レーンのカラムを省略したレコードは `default` レーンで補完され取得対象になる

- レーンを省略してジョブを保存したとき、Jobs は、`default` のレーンを補い、`default` のレーンの `worker` に取得させる。
- **例**：EX-JOBS-011-01

#### REQ-JOBS-005 ハンドラーが失敗し続けると `max_attempts` 到達時に配信不能となる

- ハンドラーが失敗し、`attempts` が `max_attempts` 未満の場合、Jobs は、ジョブを `queued` に戻し、30 秒から倍々に増えて最大 30 分となる値を待ち時間の上限とし、0 以上上限以下の一様乱数で選んだ待ち時間の後を `run_at` にして、`JobFailed` と `JobRetried` を発行する。
- ハンドラーが失敗し、`attempts` が `max_attempts` に達した場合、Jobs は、ジョブを `failed` にしてエラーを保持し、`JobFailed` を発行し、以後 `running` にしない。
- **例**：EX-JOBS-005-01

#### REQ-JOBS-006 他テナントの Job は `worker` のテナント境界を越えない

- `worker` がハンドラーを実行するとき、Jobs は、実行の文脈のテナントをジョブの `tenant_id` に固定する。
- ハンドラーが実行の文脈と異なるテナントの Aggregate を操作しようとした場合、Jobs は、その操作を拒否させる。
- **例**：EX-JOBS-006-01、EX-JOBS-006-02

### worker の起動

#### REQ-JOBS-010 レーン未登録の JobKind は `worker` 起動時に拒否される

- レーンを登録していないジョブの種類のハンドラーがある場合、Jobs は、`worker` の起動を失敗させる。
- 同じジョブの種類に異なるレーンを重ねて登録しようとした場合、Jobs は、`worker` の起動を失敗させる。
- **例**：EX-JOBS-010-01、EX-JOBS-010-02

## セキュリティ上の考慮

投入と取得を行う HTTP のエンドポイントは公開しない。
`EnqueueJob`、`ClaimJobs`、`HeartbeatJob`、`CompleteJob`、`FailJob` はいずれも同じプロセスの中の Go の呼び出しであり、テナント管理者や API アクセストークンから直接呼べる経路はない。
あるテナントが別のテナントのジョブを投入したり、実行枠を奪ったりすることはできない。

ハンドラーの実行の文脈は、その Job の `tenant_id` に固定する。
ハンドラーが誤って別のテナントの Aggregate の識別子を渡されても、実行の文脈のテナントと一致しないので、操作は拒否される。
`worker` のプロセスはすべてのテナントのジョブを実行するが、1 件のジョブを処理する間に見えるのは一つのテナントの範囲だけである。

## 実現方式

### アーキテクチャ

業務のハンドラーと、成功、再試行、最終失敗の確定を受け取る通知処理を、ジョブの種類ごとに一緒に登録する。
通知処理は、保存に成功した後のジョブを受け取り、利用側のモジュールが結果を自分のイベントへ変換する。
保存の失敗、取り消し、リースの喪失では通知処理を呼ばない。
通知は保存と同じトランザクションには参加せず、保存後の停止による欠落を許容する作用に使う。

各レーンは、独自の並行数の上限を持つ独立した実行ループを備え、空いている実行枠の数だけジョブを一括で取得して、ハンドラーを並行に実行する（デフォルトは 4 枠）。
1 つのプロセスで複数のレーンの実行ループを同時に起動することもでき、これは `JOB_WORKER_LANES` が未設定の場合の互換の動作である。
本番のデフォルトは、一つのレーンの実行ループだけを持つ専用の Deployment を並べる構成であり、`infra/k8s/base/worker.yaml` が `idmagic-worker-{latency-sensitive,default,bulk}` の三つを定義する。

実行ループは、空き枠があれば自分のレーンを定期的にポーリングし、実行の時刻に達した `queued` のジョブと、リースの切れた `running` のジョブを取得する。
PostgreSQL では `FOR UPDATE SKIP LOCKED` を同じ文の `running` への更新と組み合わせるので、二つの `worker` が同じジョブに有効なリースを同時に持つことはない。
実行中のハンドラーは、リースの期間の 3 分の 1 ごとにハートビートを送る。
ポーリングを採る理由は、[永続キューの設計判断](../decisions.md#永続キューを-postgresql-に置き-for-update-skip-locked-でリースする)に記す。

`dedup_key` の一意性は、アプリケーションの検査ではなく部分一意索引が保証するので、同時に投入した二つの要求のうち片方だけがレコードを作る。

`worker` の中のライフサイクルワークフローの割り当ての処理は、定期のバッチではなく回復の経路である。
同じトランザクションで確定したものの Job と関連付けられなかった `WorkflowRun` を走査し直し、永続キューへ安全に引き渡す。

### 信頼性

失敗したジョブは、指数的に後ろ倒しした `run_at` とともに `queued` へ戻り、`max_attempts` に達すると `failed` として確定する。
取得の間隔、プロセスの中の並行度、リース、再試行の間隔はプロセス全体の設定である（`JOB_POLL_INTERVAL`、`JOB_WORKER_CONCURRENCY`、`JOB_LEASE_DURATION`、`JOB_BACKOFF_BASE`、`JOB_BACKOFF_CAP`）。
`JobKind` ごとの品質の制御も、利用側ごとの順序や流量の制限も提供しない。

SIGTERM や SIGINT を受けると、`worker` は取得をやめ、停止の猶予期間まで実行中のハンドラーを待つ。
猶予期間の後は終了し、回復は明示的な再投入ではなく、リースの自然な期限切れによって起こる。
`failed` のジョブをやり直す手段は提供しないので、原因を直した後は、投入したモジュールの操作から作業をやり直す。
