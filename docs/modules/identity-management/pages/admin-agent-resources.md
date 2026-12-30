# Agent への MCP サーバーの割り当て

Agent が使える MCP サーバーを割り当てる。

- URL：`/admin/agents/$agentId/resources`（ID：`admin-agent-resources`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [Agent 管理](../../../reference/ui-pages/admin/agents/README.md)
- 入口：Agent 詳細または登録の完了
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- MCP サーバーごとの許すスコープ
- 未割当の MCP サーバーの追加、スコープの変更と取り消し
- ユーザーの代理で使うにはユーザーの割当も要ることの説明
- Claude Code、Codex、VS Code のいずれかに追加するコマンド

## 操作

| 操作 | 契機 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- |
| assign | 割り当て、範囲の変更または取り消しを確定 | Authorization.WriteMcpAssignments、Authorization.ListMcpAssignments | その MCP サーバーの割当を置き換えて一覧を更新する | このページ | 対象の識別子と操作の入力値 |
| server | MCP サーバーの画面を開く | なし | 移動先を表示する | [MCP サーバーの詳細](../../oauth2/pages/admin-mcp-resource-server-detail.md) | MCP サーバーの ID |
| resourceServers | MCP サーバーの一覧 | なし | 移動先を表示する | [MCP サーバー](../../oauth2/pages/admin-mcp-resource-servers.md) | なし |
| back | 戻る | なし | 移動先を表示する | [Agent 詳細](admin-agent-detail.md) | なし |
