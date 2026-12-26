# Agent 詳細

この文書は、Agent 詳細の操作と状態を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[IdManagement](../README.md) / [ページ一覧](README.md) / Agent 詳細

分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [Agent 管理](../../../reference/ui-pages/admin/agents/README.md)

`admin-agent-detail`　`/admin/agents/$agentId`

Agent の責任者、状態と利用を管理する

| 項目 | 内容 |
| --- | --- |
| 主担当 | [IdManagement](../README.md) |
| 利用者 | テナント管理者 |
| 入口 | 一覧または棚卸し |
| 利用条件 | 対象テナントの管理権限で参照し、操作の認可は API が判断する。 |
| 表示内容 | 基本情報と責任者、エージェントを動かす環境に設定する値、無効化、有効化、緊急停止と削除の確認、適用されるサインインポリシーと、テナントのデフォルトの上書き、アクセスの節（本人からの委任、使える MCP サーバーと不足している設定、設定のあるガードレール）、MCP サーバーの割り当てと資格情報の入口 |

利用手順は[IdManagement のページ一覧](README.md)にまとめる。

個々の入力項目は実装の画面が持ち、受理範囲は API 契約と[共通の UI 設計](../../../design/application/user-interface.md)の検証の分担が定める。

## 操作と結果の詳細

| 操作 | 起点 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- | --- |
| edit | ready | 編集 | 常時 | UI 内の操作 | 移動先を表示する | [Agent の編集](admin-agent-edit.md) / ready | なし |
| status | ready | 有効化または無効化・緊急停止を確認 | 常時 | IdMagic.IdManagement.Operations.EnableAgent、IdMagic.IdManagement.Operations.DisableAgent、IdMagic.IdManagement.Operations.KillAgent | 状態を変更して詳細を再取得する | [Agent 詳細](admin-agent-detail.md) / ready | 対象の識別子と操作の入力値 |
| delete | ready | 削除を確認 | 削除が成功 | IdMagic.IdManagement.Operations.DeleteAgent | 一覧へ戻る | [Agent 一覧](admin-agents.md) / ready | なし |
| retryAccess | ready | アクセスの情報を再試行 | アクセスの情報の読み取りが失敗 | IdMagic.IdManagement.Operations.GetAgentAccessSummary | アクセスの節を読み直す | [Agent 詳細](admin-agent-detail.md) / ready | 対象の識別子と操作の入力値 |
| signInPolicy | ready | サインインポリシーの上書きを保存、またはテナントのデフォルトに戻す | 常時 | IdMagic.OAuth2.Operations.GetAdminAgentSignInPolicy、IdMagic.OAuth2.Operations.UpdateAdminAgentSignInPolicy | 適用される規則を表示する | [Agent 詳細](admin-agent-detail.md) / ready | 対象の識別子と操作の入力値 |
| server | ready | 対象リソースサーバーを編集 | 常時 | UI 内の操作 | 移動先を表示する | [MCP サーバーの編集](../../oauth2/pages/admin-mcp-resource-server-edit.md) / ready | なし |
| assign | ready | MCP サーバーの画面で割り当てを確かめる | 常時 | UI 内の操作 | 移動先を表示する | [MCP サーバーの詳細](../../oauth2/pages/admin-mcp-resource-server-detail.md) / ready | MCP サーバーの ID |
| user | ready | 委任したユーザーを開く | 常時 | UI 内の操作 | 移動先を表示する | [ユーザー詳細](admin-user-detail.md) / ready | ユーザー ID |
| resources | ready | MCP サーバーの割り当て | 常時 | UI 内の操作 | 移動先を表示する | [Agent への MCP サーバーの割り当て](admin-agent-resources.md) / ready | なし |
| credentials | ready | 資格情報 | 常時 | UI 内の操作 | 移動先を表示する | [Agent の資格情報](admin-agent-credentials.md) / ready | なし |
| back | ready | 戻る | 常時 | UI 内の操作 | 移動先を表示する | [Agent 一覧](admin-agents.md) / ready | なし |

## 表示状態

| 状態 | 表示 |
| --- | --- |
| ready | 取得した内容を表示する。 |
| loading | ページ移動中は直前の表示を保つ。初回の取得はルーターが扱う。 |
| error | 表示できなければ共通エラーを表示し、操作失敗は操作の近くに残す。 |
| forbidden | 権限不足を表示し、未反映の状態を保つ。 |
| expired | 認証が必要なページでは再認可し、復帰できなければログインへ移る。 |
| success | 成功した操作を一度通知し、表示内容を再取得する。 |
| invalid | 入力不備の表示は共通フォーム規則に従う。項目ごとの規則は別に定義する。 |
| submitting | 実行中の操作を示し、二重送信を防ぐ。 |

## 関連する設計

- [TypeSpec の定義](../../../../spec/idmagic/modules/identity-management/pages.tsp)
- [共通の UI 設計](../../../design/application/user-interface.md)
- [共通の UI 規則](../../../design/application/user-interface.md)

[IdManagementのページ一覧へ戻る](README.md)
