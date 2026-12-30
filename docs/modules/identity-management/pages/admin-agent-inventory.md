# Agent の棚卸し

責任者、資格情報、利用状態の問題を見つける。

- URL：`/admin/agents/inventory`（ID：`admin-agent-inventory`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [Agent 管理](../../../reference/ui-pages/admin/agents/README.md)
- 入口：Agent 一覧
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 検出事項と休眠日数による絞り込み
- 責任者、最終利用と問題の一覧
- 対象 Agent の詳細
- 観測された Agent の候補、確認・除外・再開

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| filter | 絞り込みまたは再取得 | IdManagement.ListAgentInventory | 条件に合う棚卸し結果を表示する | このページ |
| observations | 観測を絞り込み・確認・除外・再開 | IdManagement.ListAgentObservations、IdManagement.ConfirmAgentObservation、IdManagement.ExcludeAgentObservation、IdManagement.ReopenAgentObservation | 観測の判断と対応する Agent を更新する | このページ |
| detail | 詳細 | なし | 移動先を表示する | [Agent 詳細](admin-agent-detail.md) |
| back | 戻る | なし | 移動先を表示する | [Agent 一覧](admin-agents.md) |
