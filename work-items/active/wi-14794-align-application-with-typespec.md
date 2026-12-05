---
status: pending
authors: [tn]
risk: medium
reversibility: reversible
created_at: 2026-12-05
priority: p2
group: api-contract
depends_on: [wi-12283-detect-undeclared-errors-and-unread-operations]
change_kind: bugfix
affected_spec:
  - { path: spec/modules/application/main.tsp, symbol: IdMagic.Application.Operations.AssignApplication }
---

# Application の割り当て応答の `updated_at` を実装と TypeSpec でそろえる

## 動機

`AssignApplication` の成功応答にある `updated_at` が TypeSpec にない。
検出元は [[wi-12283-detect-undeclared-errors-and-unread-operations]] の許容リストである。

## 対象範囲

- 新規の割り当てと既存の割り当てについて、返すタイムスタンプとその意味を確認する。
- 公開契約で必要な項目を決め、割り当ての応答を TypeSpec とそろえる。

## 対象外

- ほかの Context の照合結果と静的解析器の対応範囲の拡大。

## 設計

TypeSpec の応答と機能要件を基準に、ハンドラーから書き込みまでの経路を確かめる。
契約または実装の修正により解消した項目を許容リストから外す。
汎用の Problem Details や名前の似たモデルで一律に吸収すると、呼び出し元が使えるコードや項目を特定できない。

## 計画

1. 既存の要件、TypeSpec、実装とテストを確認し、食い違いごとに合わせる側を決める。
2. 公開の応答または発行されたイベントを観測する検査を追加し、照合を通す。

## タスク

- [ ] T001 [Spec] 照合結果と公開契約を確認する。
- [ ] T002 [Acceptance] 契約と実装をそろえ、該当する許容項目を取り除く。

## 検証

- `mise run check-contract-drift`

## リスク

共有の応答型や変換を変更すると、ほかの操作にも影響する。
共有する呼び出し元を確かめ、変更したメディア型と応答を操作単位で検証する。
