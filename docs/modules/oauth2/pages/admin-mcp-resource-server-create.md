# MCP サーバーの登録

名前と URL で MCP サーバーを登録する。

- URL：`/admin/mcp-resource-servers/new`（ID：`admin-mcp-resource-server-create`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [Agent 管理](../../../reference/ui-pages/admin/agents/README.md)
- 入口：MCP サーバーの一覧
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/oauth2/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 名前、URL とスコープ
- MCP サーバーのメタデータからのスコープの取得

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| discover | スコープを取得 | 常時 | OAuth2.DiscoverAdminMcpServerMetadata | MCP サーバーが公開するスコープを欄に加えるか、取得できない理由を示す | このページ |
| save | 登録 | 登録が成功 | OAuth2.CreateAdminMcpResourceServer | 割当を決める画面を開く | [MCP サーバーの割り当て](admin-mcp-resource-server-assignments.md) |
| cancel | キャンセル | 常時 | なし | 移動先を表示する | [MCP サーバー](admin-mcp-resource-servers.md) |
