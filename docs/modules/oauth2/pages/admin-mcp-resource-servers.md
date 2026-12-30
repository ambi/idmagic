# MCP サーバー

ユーザーとエージェントが使う MCP サーバーを管理する。

- URL：`/admin/mcp-resource-servers`（ID：`admin-mcp-resource-servers`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [Agent 管理](../../../reference/ui-pages/admin/agents/README.md)
- 入口：管理メニュー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/oauth2/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 名前、URL と状態
- 選択した対象の詳細、編集と削除の確認

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| refresh | 再取得または削除を確認 | OAuth2.ListAdminMcpResourceServers、OAuth2.DeleteAdminMcpResourceServer | MCP サーバーの一覧を更新する | このページ |
| create | 登録 | なし | 移動先を表示する | [MCP サーバーの登録](admin-mcp-resource-server-create.md) |
| edit | 編集 | なし | 移動先を表示する | [MCP サーバーの編集](admin-mcp-resource-server-edit.md) |
| detail | 詳細 | なし | 移動先を表示する | [MCP サーバーの詳細](admin-mcp-resource-server-detail.md) |
