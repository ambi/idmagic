# Agent 管理

この文書は、Agent 管理のページ一覧を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[UI ページ](../../README.md) / [管理コンソール](../README.md)

## ページ一覧

| ページ | URL | 目的 |
| --- | --- | --- |
| [Agent 一覧](../../../../modules/identity-management/pages/admin-agents.md) | `/admin/agents` | Agent を選び、状態と責任者を確認する |
| [Agent の棚卸し](../../../../modules/identity-management/pages/admin-agent-inventory.md) | `/admin/agents/inventory` | 責任者、資格情報、利用状態の問題を見つける |
| [Agent の登録](../../../../modules/identity-management/pages/admin-agent-create.md) | `/admin/agents/new` | 責任者と認証の方法を指定する |
| [Agent 詳細](../../../../modules/identity-management/pages/admin-agent-detail.md) | `/admin/agents/$agentId` | Agent の責任者、状態と利用を管理する |
| [Agent の編集](../../../../modules/identity-management/pages/admin-agent-edit.md) | `/admin/agents/$agentId/edit` | 基本情報を変更する |
| [Agent の資格情報](../../../../modules/identity-management/pages/admin-agent-credentials.md) | `/admin/agents/$agentId/credentials` | 認証に使う資格情報を作成または関連付ける |
| [Agent への MCP サーバーの割り当て](../../../../modules/identity-management/pages/admin-agent-resources.md) | `/admin/agents/$agentId/resources` | Agent が使える MCP サーバーを割り当てる |
| [MCP サーバー](../../../../modules/oauth2/pages/admin-mcp-resource-servers.md) | `/admin/mcp-resource-servers` | ユーザーとエージェントが使う MCP サーバーを管理する |
| [MCP サーバーの登録](../../../../modules/oauth2/pages/admin-mcp-resource-server-create.md) | `/admin/mcp-resource-servers/new` | 名前と URL で MCP サーバーを登録する |
| [MCP サーバーの編集](../../../../modules/oauth2/pages/admin-mcp-resource-server-edit.md) | `/admin/mcp-resource-servers/$resourceServerId/edit` | MCP サーバーの登録を更新する |
| [MCP サーバーの詳細](../../../../modules/oauth2/pages/admin-mcp-resource-server-detail.md) | `/admin/mcp-resource-servers/$resourceServerId` | MCP サーバーの登録と、使えるユーザーとエージェントを確かめる |
| [MCP サーバーの割り当て](../../../../modules/oauth2/pages/admin-mcp-resource-server-assignments.md) | `/admin/mcp-resource-servers/$resourceServerId/assignments` | MCP サーバーを使えるユーザーとエージェントを決める |
