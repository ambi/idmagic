# Agent への MCP サーバーの割り当て

この文書は、Agent への MCP サーバーの割り当ての操作と状態を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[IdManagement](../README.md) / [ページ一覧](README.md) / Agent への MCP サーバーの割り当て

分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [Agent 管理](../../../reference/ui-pages/admin/agents/README.md)

`admin-agent-resources`　`/admin/agents/$agentId/resources`

Agent が使える MCP サーバーを割り当てる

| 項目 | 内容 |
| --- | --- |
| 主担当 | [IdManagement](../README.md) |
| 利用者 | テナント管理者 |
| 入口 | Agent 詳細または登録の完了 |
| 利用条件 | 対象テナントの管理権限で参照し、操作の認可は API が判断する。 |
| 表示内容 | MCP サーバーごとの許すスコープ、未割当の MCP サーバーの追加、スコープの変更と取り消し、ユーザーの代理で使うにはユーザーの割当も要ることの説明、Claude Code、Codex、VS Code のいずれかに追加するコマンド |

利用手順は[IdManagement のページ一覧](README.md)にまとめる。

個々の入力項目は実装の画面が持ち、受理範囲は API 契約と[共通の UI 設計](../../../design/application/user-interface.md)の検証の分担が定める。

## 操作と結果の詳細

| 操作 | 起点 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- | --- |
| assign | ready | 割り当て、範囲の変更または取り消しを確定 | 常時 | IdMagic.Authorization.Operations.WriteMcpAssignments、IdMagic.Authorization.Operations.ListMcpAssignments | その MCP サーバーの割当を置き換えて一覧を更新する | [Agent への MCP サーバーの割り当て](admin-agent-resources.md) / ready | 対象の識別子と操作の入力値 |
| server | ready | MCP サーバーの画面を開く | 常時 | UI 内の操作 | 移動先を表示する | [MCP サーバーの詳細](../../oauth2/pages/admin-mcp-resource-server-detail.md) / ready | MCP サーバーの ID |
| resourceServers | ready | MCP サーバーの一覧 | 常時 | UI 内の操作 | 移動先を表示する | [MCP サーバー](../../oauth2/pages/admin-mcp-resource-servers.md) / ready | なし |
| back | ready | 戻る | 常時 | UI 内の操作 | 移動先を表示する | [Agent 詳細](admin-agent-detail.md) / ready | なし |

## 表示状態

| 状態 | 表示 |
| --- | --- |
| ready | 取得した内容を表示する。 |
| loading | ページ移動中は直前の表示を保つ。初回の取得はルーターが扱う。 |
| error | 表示できなければ共通エラーを表示し、操作失敗は操作の近くに残す。 |
| forbidden | 権限不足を表示し、未反映の状態を保つ。 |
| expired | 認証が必要なページでは再認可し、復帰できなければログインへ移る。 |
| success | 成功した操作を一度通知し、表示内容を再取得する。 |

## 関連する設計

- [TypeSpec の定義](../../../../spec/idmagic/modules/identity-management/pages.tsp)
- [共通の UI 設計](../../../design/application/user-interface.md)
- [共通の UI 規則](../../../design/application/user-interface.md)

[IdManagementのページ一覧へ戻る](README.md)
