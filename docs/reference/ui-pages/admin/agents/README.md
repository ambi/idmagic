# Agent 管理

この文書は、Agent 管理のページ一覧を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[UI ページ](../../README.md) / [管理コンソール](../README.md)

## ページ一覧

| ページ | URL | 目的 |
| --- | --- | --- |
| [AI エージェントの使い方](../../../../modules/frontend/pages/admin-ai-agents.md) | `/admin/ai-agents` | 使い方を選び、その使い方で最初に設定する画面へ進む |
| [Agent 一覧](../../../../modules/identity-management/pages/admin-agents.md) | `/admin/agents` | Agent を選び、状態と責任者を確認する |
| [Agent の棚卸し](../../../../modules/identity-management/pages/admin-agent-inventory.md) | `/admin/agents/inventory` | 責任者、資格情報、利用状態の問題を見つける |
| [Agent の登録](../../../../modules/identity-management/pages/admin-agent-create.md) | `/admin/agents/new` | 責任者と初期の資格情報・アクセスを指定する |
| [Agent 詳細](../../../../modules/identity-management/pages/admin-agent-detail.md) | `/admin/agents/$agentId` | Agent の責任者、状態と利用を管理する |
| [Agent の編集](../../../../modules/identity-management/pages/admin-agent-edit.md) | `/admin/agents/$agentId/edit` | 基本情報とガードレールを一度に保存する |
| [Agent の資格情報](../../../../modules/identity-management/pages/admin-agent-credentials.md) | `/admin/agents/$agentId/credentials` | 認証に使う資格情報を作成または関連付ける |
| [Agent のリソース](../../../../modules/identity-management/pages/admin-agent-resources.md) | `/admin/agents/$agentId/resources` | リソースへの割り当てを読み取り専用で確認する |
| [Agent のアクセス概要](../../../../modules/identity-management/pages/admin-agent-access-summary.md) | `/admin/agents/$agentId/access` | Agent に関連する認証、委任、リソースへの権限を確認する |
| [MCP リソースサーバー](../../../../modules/oauth2/pages/admin-mcp-resource-servers.md) | `/admin/mcp-resource-servers` | MCP の接続先、認証とアクセス規則を管理する |
| [MCP リソースサーバーの登録](../../../../modules/oauth2/pages/admin-mcp-resource-server-create.md) | `/admin/mcp-resource-servers/new` | 接続先と認証・アクセス規則を登録する |
| [MCP リソースサーバーの編集](../../../../modules/oauth2/pages/admin-mcp-resource-server-edit.md) | `/admin/mcp-resource-servers/$resourceServerId/edit` | 接続先とツール・アクセス規則を更新する |
| [接続先](../../../../modules/oauth2/pages/admin-mcp-resource-server-detail.md) | `/admin/mcp-resource-servers/$resourceServerId` | 社員の AI アプリから接続先を使うための許可を一か所で終える |
