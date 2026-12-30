# Agent の編集

基本情報を変更する。

- URL：`/admin/agents/$agentId/edit`（ID：`admin-agent-edit`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [Agent 管理](../../../reference/ui-pages/admin/agents/README.md)
- 入口：Agent 詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 名前、説明、責任者と人の承認の要否の変更

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| save | 保存 | 更新が成功 | IdManagement.UpdateAgent | 詳細へ戻る | [Agent 詳細](admin-agent-detail.md) |
| retry | 保存を再試行 | 保存が失敗 | なし | 入力を保って再試行する | このページ |
| cancel | キャンセル | 常時 | なし | 移動先を表示する | [Agent 詳細](admin-agent-detail.md) |
