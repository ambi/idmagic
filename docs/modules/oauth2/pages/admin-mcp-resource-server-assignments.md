# MCP サーバーの割り当て

MCP サーバーを使えるユーザーとエージェントを決める。

- URL：`/admin/mcp-resource-servers/$resourceServerId/assignments`（ID：`admin-mcp-resource-server-assignments`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [Agent 管理](../../../reference/ui-pages/admin/agents/README.md)
- 入口：MCP サーバーの詳細または登録の完了
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/oauth2/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 使えるユーザーと許すスコープの変更、取り消しと、検索による追加
- 使えるエージェントと許すスコープの変更、取り消しと、検索による追加
- 代理で使うにはユーザーとエージェントの両方の割当が要ることの説明

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| assign | 主体とスコープを選んで割当を確定 | Authorization.WriteMcpAssignments、Authorization.ListMcpAssignments | その主体の割当を置き換えて一覧を更新する | このページ |
| revoke | 割当の取消を確定 | Authorization.WriteMcpAssignments、Authorization.ListMcpAssignments | その主体の割当を削除して一覧を更新する | このページ |
| back | MCP サーバーの詳細 | なし | 移動先を表示する | [MCP サーバーの詳細](admin-mcp-resource-server-detail.md) |
