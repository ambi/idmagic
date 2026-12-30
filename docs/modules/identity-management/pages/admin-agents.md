# Agent 一覧

Agent を選び、状態と責任者を確認する。

- URL：`/admin/agents`（ID：`admin-agents`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [Agent 管理](../../../reference/ui-pages/admin/agents/README.md)
- 入口：管理メニュー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- エージェントとワークロード ID 発行元のタブ
- 一覧、ページ送りと再取得
- 選択対象の詳細と削除の確認
- 追加と棚卸しへの入口

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| refresh | 選択または再取得 | 常時 | IdManagement.ListAgents | 一覧と選択した Agent を表示する | このページ |
| issuers | ワークロード ID 発行元のタブ | 常時 | なし | 移動先を表示する | [ワークロード ID 発行元](../../workloadidentity/pages/admin-workload-identity.md) |
| create | 登録 | 常時 | なし | 移動先を表示する | [Agent の登録](admin-agent-create.md) |
| detail | 詳細 | 常時 | なし | 移動先を表示する | [Agent 詳細](admin-agent-detail.md) |
| edit | 編集 | 緊急停止していない | なし | 移動先を表示する | [Agent の編集](admin-agent-edit.md) |
| resources | MCP サーバーの割り当て | 常時 | なし | 移動先を表示する | [Agent への MCP サーバーの割り当て](admin-agent-resources.md) |
| credentials | 資格情報 | 常時 | なし | 移動先を表示する | [Agent の資格情報](admin-agent-credentials.md) |
| inventory | 棚卸し | 常時 | なし | 移動先を表示する | [Agent の棚卸し](admin-agent-inventory.md) |
| delete | 削除を確認 | 常時 | IdManagement.DeleteAgent | 対象を削除し一覧を更新する | このページ |
