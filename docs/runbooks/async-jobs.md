# 非同期ジョブの運用手順書

## 着手条件

`JobsLatencySensitiveClaimLatencyHigh`、`JobsFailureRatioBudgetBurn`、`JobsLatencySensitiveQueueDepthHigh` が発火したとき、またはジョブの滞留、失敗、取り消しの依頼に対応するときに使う。

長時間の処理は PostgreSQL 上の永続キューに積まれ、`idmagic-worker` が取り出して実行する。
API プロセスはジョブを投入するだけで実行しない。
管理 API が提供するのは参照と取り消しだけであり、再試行、再実行、強制完了はない。
ハンドラーが保証する冪等性の外から、副作用をもう一度起こさないためである。

## 実行レーン

ジョブの種別（`JobKind`）ごとに、実行レーンが一つに決まっている。

| レーン | 用途 |
| --- | --- |
| `latency_sensitive` | 遅延がそのまま利用者の待ち時間になる配信処理 |
| `default` | ほかの二つに当たらない処理 |
| `bulk` | 長時間かつ大量の処理。一括取り込みや再暗号化 |

汎用 Kubernetes の構成は、レーンごとの Deployment `idmagic-worker-{latency-sensitive,default,bulk}` を並べ、それぞれ `JOB_WORKER_LANES` で一つのレーンに固定する。
レーンが保証する隔離と順序の扱いは [Jobs の内部設計](../modules/jobs/features/queue.md#実現方式)が、環境変数の意味とデフォルト値は[設定リファレンス](../operations/configuration.md)が定める。

## 最初に確認すること

`worker` は、API プロセスとは別の管理専用のリスナーで `/metrics` を公開する。

| 指標 | 読み方 |
| --- | --- |
| `jobs_queue_depth{lane,status}` | レーンごとの滞留（`queued`）と実行中（`running`）の件数 |
| `jobs_claim_latency_seconds{lane}` | `run_at` を過ぎてから取得されるまでの待ち時間 |
| `jobs_duration_seconds{lane,outcome}` | ハンドラーが一回の試行に要した時間 |
| `jobs_outcome_total{lane,outcome}` | 確定した成否の件数。`outcome="failed"` は配信不能の件数 |
| `jobs_retry_total{lane}` | 再試行へ戻した回数 |

指標はテナントを区別しない。一つのテナントの滞留かどうかは、`system_admin` が `all_tenants=true` と `status=queued` で一覧を絞って確かめる。
空いた枠は実行中のジョブが少ないテナントから割り当てるので、一つのテナントの滞留だけなら、ほかのテナントの待ち時間は枠が一つ空くまでで済む。

待ち時間が長く実行時間が短ければ、実行枠が足りない。
逆なら、処理そのものかその依存先が遅い。

個々のジョブは、管理コンソールの「ジョブ」画面か管理 API で確認する。

```
GET  /api/admin/v1/jobs?status=failed&lane=bulk
GET  /api/admin/v1/jobs/{job_id}
POST /api/admin/v1/jobs/{job_id}/cancel
```

参照には `jobs:read`、取り消しには `jobs:cancel` のスコープが要る。ブラウザーのセッションで呼ぶ場合は `admin` ロールが要る。
参照できるのは自テナントのジョブだけである。`system_admin` ロールを持つ利用者が制御面（default）テナントの経路から `all_tenants=true` を指定した場合だけ、全テナントを横断できる。

応答は `params`、`result`、`dedup_key` を含まない。ハンドラーへの入力は、投入した機能の画面か、その機能が残す監査イベントで確かめる。

## 滞留しているレーンを増やす

滞留しているレーンの Deployment だけを増やす。

```
kubectl scale deployment/idmagic-worker-bulk --replicas=6
```

レーンの並行数（`JOB_WORKER_CONCURRENCY`）より先に、レプリカ数で調整する。
どちらもデータベース接続を増やすので、滞留の原因がデータベースにあるときは増やさず、[サイジング計算式](../design/performance/capacity.md#サイジング計算式)の接続予算を先に確かめる。

## 失敗したジョブを調べる

1. 一覧を `status=failed` で絞る。並ぶのは、試行の上限に達して確定したものだけである。再試行を待つジョブは `queued` のまま、`run_at` が未来になっている。
2. 詳細の `error` で、ハンドラーが最後に報告した理由を読む。`attempts` と `max_attempts` で、何回試して確定したかが分かる。
3. 同じ `kind` の失敗が一斉に増えているなら、そのハンドラーが依存する外部（SCIM の宛先、SMTP、鍵の提供元）を先に調べる。単発なら、その一件の入力を調べる。
4. ジョブの ID で監査イベントを検索し、`JobStarted`、`JobFailed`、`JobRetried` の並びを読む。`JobFailed` は試行ごとの理由を持つ。配信不能の確定は、`worker` のログにも `jobs: job dead-lettered` として `job_id`、`tenant_id`、`kind`、`lane`、`attempts` とともに残る。
5. 再実行が必要なら、取り込みをもう一度実行するなど、その仕事を要求した業務操作からやり直す。冪等性は `dedup_key` とハンドラーが担保する。

## ジョブを取り消す

取り消せるのは、`queued` または `running` のジョブだけである。
すでに終わったジョブの取り消しは `409` になる。

実行中のジョブを取り消しても、ハンドラーはその場では止まらない。
取り消しがリースを外し、次のハートビートか完了報告が失敗した時点で、ハンドラーが処理をやめる。
**すでに確定した副作用は元に戻らない。** 取り消した後の整合性は、投入元の機能の側で確かめる。

## worker を止める

`worker` は SIGTERM または SIGINT を受けると新しいジョブの取得をやめ、実行中のハンドラーを `DRAIN_GRACE_PERIOD_SECONDS` まで待って終了する。
Kubernetes の `terminationGracePeriodSeconds` は、これより長くする。短いと、待っている途中で SIGKILL が届く。

終わらなかったジョブは、リースが切れた後に別の `worker` が取り直す。
**手で再投入しない。** 止めた処理の完了と競合し、二重に実行されるおそれがある。

## 確認

発火したアラートが解消し、`jobs_queue_depth{status="queued"}` が発火前の水準へ戻ることを確かめる。
失敗を直した場合は、投入元からやり直した操作が `succeeded` になることを確かめる。

ジョブの記録を期限で消す処理はない。
監査イベントは[監査の記録の保持](../modules/audit/features/event-retention.md)に従って消える。
