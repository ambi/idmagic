# MCP サーバーの編集

MCP サーバーの登録を更新する。

- URL：`/admin/mcp-resource-servers/$resourceServerId/edit`（ID：`admin-mcp-resource-server-edit`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [Agent 管理](../../../reference/ui-pages/admin/agents/README.md)
- 入口：MCP サーバーの一覧または詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/oauth2/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 名前、URL、状態とスコープ
- MCP サーバーのメタデータからのスコープの取得
- MCP Gateway との連携の、承認と交換を行うクライアントと交換先

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| discover | スコープを取得 | 常時 | OAuth2.DiscoverAdminMcpServerMetadata | MCP サーバーが公開するスコープを欄に加えるか、取得できない理由を示す | このページ |
| save | 保存 | 更新が成功 | OAuth2.UpdateAdminMcpResourceServer | 詳細へ戻る | [MCP サーバーの詳細](admin-mcp-resource-server-detail.md) |
| cancel | キャンセル | 常時 | なし | 移動先を表示する | [MCP サーバーの詳細](admin-mcp-resource-server-detail.md) |
