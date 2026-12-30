# Agent 詳細

Agent の責任者、状態と利用を管理する。

- URL：`/admin/agents/$agentId`（ID：`admin-agent-detail`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [Agent 管理](../../../reference/ui-pages/admin/agents/README.md)
- 入口：一覧または棚卸し
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 基本情報と責任者
- エージェントを動かす環境に設定する値
- 無効化、有効化、緊急停止と削除の確認
- 適用されるサインインポリシーと、テナントのデフォルトの上書き
- アクセスの節（本人からの委任、使える MCP サーバーと不足している設定、設定のあるガードレール）
- MCP サーバーの割り当てと資格情報の入口

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- |
| edit | 編集 | 常時 | なし | 移動先を表示する | [Agent の編集](admin-agent-edit.md) | なし |
| status | 有効化または無効化・緊急停止を確認 | 常時 | IdManagement.EnableAgent、IdManagement.DisableAgent、IdManagement.KillAgent | 状態を変更して詳細を再取得する | このページ | 対象の識別子と操作の入力値 |
| delete | 削除を確認 | 削除が成功 | IdManagement.DeleteAgent | 一覧へ戻る | [Agent 一覧](admin-agents.md) | なし |
| retryAccess | アクセスの情報を再試行 | アクセスの情報の読み取りが失敗 | IdManagement.GetAgentAccessSummary | アクセスの節を読み直す | このページ | 対象の識別子と操作の入力値 |
| signInPolicy | サインインポリシーの上書きを保存、またはテナントのデフォルトに戻す | 常時 | OAuth2.GetAdminAgentSignInPolicy、OAuth2.UpdateAdminAgentSignInPolicy | 適用される規則を表示する | このページ | 対象の識別子と操作の入力値 |
| server | 対象リソースサーバーを編集 | 常時 | なし | 移動先を表示する | [MCP サーバーの編集](../../oauth2/pages/admin-mcp-resource-server-edit.md) | なし |
| assign | MCP サーバーの画面で割り当てを確かめる | 常時 | なし | 移動先を表示する | [MCP サーバーの詳細](../../oauth2/pages/admin-mcp-resource-server-detail.md) | MCP サーバーの ID |
| user | 委任したユーザーを開く | 常時 | なし | 移動先を表示する | [ユーザー詳細](admin-user-detail.md) | ユーザー ID |
| resources | MCP サーバーの割り当て | 常時 | なし | 移動先を表示する | [Agent への MCP サーバーの割り当て](admin-agent-resources.md) | なし |
| credentials | 資格情報 | 常時 | なし | 移動先を表示する | [Agent の資格情報](admin-agent-credentials.md) | なし |
| back | 戻る | 常時 | なし | 移動先を表示する | [Agent 一覧](admin-agents.md) | なし |
