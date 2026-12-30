# MCP サーバーの詳細

MCP サーバーの登録と、使えるユーザーとエージェントを確かめる。

- URL：`/admin/mcp-resource-servers/$resourceServerId`（ID：`admin-mcp-resource-server-detail`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [Agent 管理](../../../reference/ui-pages/admin/agents/README.md)
- 入口：MCP サーバーの一覧
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/oauth2/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- MCP サーバーの URL、状態、登録したスコープと、MCP Gateway との連携
- 使えるユーザー（ユーザーと人の Group）と、許すスコープ
- 使えるエージェント（Agent、エージェントの Group）と、許すスコープ
- Claude Code、Codex、VS Code の接続の手順

## 操作

| 操作 | 契機 | 結果 | 到達先 |
| --- | --- | --- | --- |
| assignments | 割り当てを変更 | 移動先を表示する | [MCP サーバーの割り当て](admin-mcp-resource-server-assignments.md) |
| edit | 編集 | 移動先を表示する | [MCP サーバーの編集](admin-mcp-resource-server-edit.md) |
| back | 戻る | 移動先を表示する | [MCP サーバー](admin-mcp-resource-servers.md) |
