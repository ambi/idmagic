---
status: pending
authors: [tn]
risk: medium
reversibility: reversible
created_at: 2026-12-04
priority: p2
group: lifecycle-workflow
depends_on: []
change_kind: bugfix
affected_spec:
  - { path: docs/modules/identity-governance/features/workflow-run.md, requirement: REQ-IDGOVERNANCE-004 }
  - { path: docs/modules/identity-governance/features/lifecycle-workflow.md, requirement: REQ-IDGOVERNANCE-011 }
---

# 取り消しが先に確定したワークフロー実行のジョブをキューに残さない

## 動機

ディスパッチャーは未投入の実行を一覧し、ジョブを投入した後に `AttachJob` で実行と関連付ける。
一覧の取得後、投入の確定前に実行が取り消されると、`AttachJob` は関連付けを拒むが、先に投入したジョブは残り得る。
ワーカーは終端状態の実行をアクションの開始前に拒むため、この競合では不要なジョブと処理エラーが生じる。
[wi-38815](../done/wi-38815-verify-caller-promises-in-persistence-contracts.md) では、保存先で取り消し済みの実行への関連付けを拒む契約を検証した。

## 対象範囲

- 取消しが先に確定した実行には、新しいジョブの投入も関連付けも確定させない。
- 投入が先に確定した場合は、取り消し後にワーカーがそのジョブを取得しても、アクションを開始せずに処理を終える。
- 投入に失敗した待機中の実行を再試行できることと、並行のディスパッチャーがジョブを重複して作らないことを保つ。

## 対象外

- ワークフロー管理画面の境界条件と E2E の追加。[wi-223](wi-223-lifecycle-workflow-test-coverage.md) が扱う。
- すでに開始したステップの途中での中断と、既存のジョブ履歴を一括で修復する処理。

## 設計

実行の状態は IdGovernance が、キューへの投入と重複排除は Jobs が扱う。
取消しと投入を並べる境界の候補として、PostgreSQL では Jobs の既存のトランザクション用投入操作を使い、待機状態の確認・関連付けと投入を同じ確定に収める方式を調べる。
メモリ側の実現方法と、確定前の失敗でジョブだけが残らない条件は、着手時に両方の保存先で確認する。
投入前に実行を読み直すだけの方式では、その読み直しと投入の間に取消しが入り得る。
ワーカーで取り消し済みのジョブを正常に終了させる方式は、投入後に取り消されたジョブの扱いに使えるが、取消し後の新規投入は防げない。

## 計画

一覧の取得と投入の間に取消しを確定させる順序をテストで固定する。
取消しと投入のどちらが先に確定したかを保存先で判断できる境界を選び、キューと実行記録を両方読み戻して確認する。

## タスク

- [ ] T001 [Spec] REQ-IDGOVERNANCE-004 と REQ-IDGOVERNANCE-011 に対し、取消しと投入の確定順ごとに観測できる状態を決める。
- [ ] T002 [Verify] 取消しが先に確定すると、旧実装でジョブが残ることを、待ち時間を使わずに再現する。
- [ ] T003 [App] 採用した境界にディスパッチを通し、両方の確定順、投入失敗からの回復、重複排除を検査する。

## 検証

- `mise run test-go-package -- ./backend/idgovernance/internal/usecases` で確定順とワーカーの無作用を確認する。
- `mise run test-go-package -- ./backend/idgovernance/internal/db_memory` と `mise run test-go-package -- ./backend/idgovernance/internal/db_postgres` で実行とキューの保存結果を確認する。
- `mise run check-boundaries` で Jobs と IdGovernance の依存を確認する。

## リスク

確定の範囲を変えると、キューの上限や重複排除、投入失敗からの回復を壊し得る。
通常の Jobs の投入契約を再利用できるか確認し、成功と失敗の両方で関連付けと投入の結果を観測する。
