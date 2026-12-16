# AI エージェントの使い方

この文書は、AI エージェントの使い方の操作と状態を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[Frontend](../README.md) / [ページ一覧](README.md) / AI エージェントの使い方

分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [Agent 管理](../../../reference/ui-pages/admin/agents/README.md)

`admin-ai-agents`　`/admin/ai-agents`

使い方を選び、その使い方で最初に設定する画面へ進む

| 項目 | 内容 |
| --- | --- |
| 主担当 | [Frontend](../README.md) |
| 利用者 | テナント管理者 |
| 入口 | 管理メニュー |
| 利用条件 | 対象テナントの管理権限で参照し、操作の認可は API が判断する。 |
| 表示内容 | 社員の AI アプリ、アプリ間の ID 連携、自律エージェント、外部 SaaS の代理実行の内容と IdMagic の役割、承認と記録、棚卸し、停止、監査への入口 |

利用手順は[Frontend のページ一覧](README.md)にまとめる。

個々の入力項目は実装の画面が持ち、受理範囲は API 契約と[共通の UI 設計](../../../design/application/user-interface.md)の検証の分担が定める。

## 操作と結果の詳細

| 操作 | 起点 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- | --- |
| employeeAiApps | ready | 社員の AI アプリ | リンクを選択したとき | UI 内の操作 | 接続先の一覧へ進む | [MCP リソースサーバー](../../oauth2/pages/admin-mcp-resource-servers.md) / ready | 対象の識別子とテナントの文脈 |
| crossApp | ready | アプリ間の ID 連携 | リンクを選択したとき | UI 内の操作 | アプリ間アクセスの一覧へ進む | [アプリ間アクセスの規則](../../oauth2/pages/admin-cross-app-access.md) / ready | 対象の識別子とテナントの文脈 |
| autonomous | ready | 自律エージェント | リンクを選択したとき | UI 内の操作 | エージェントの登録へ進む | [Agent の登録](../../identity-management/pages/admin-agent-create.md) / ready | 対象の識別子とテナントの文脈 |
| externalSaas | ready | 外部 SaaS の代理実行 | リンクを選択したとき | UI 内の操作 | 外部サービス接続の一覧へ進む | [外部サービスの接続定義](../../token-vault/pages/admin-token-vault.md) / ready | 対象の識別子とテナントの文脈 |
| approvals | ready | 承認と記録 | リンクを選択したとき | UI 内の操作 | 同意と委任の一覧へ進む | [同意と Agent 委任の管理](../../oauth2/pages/admin-consents.md) / ready | 対象の識別子とテナントの文脈 |
| inventory | ready | 棚卸し | リンクを選択したとき | UI 内の操作 | エージェントの棚卸しへ進む | [Agent の棚卸し](../../identity-management/pages/admin-agent-inventory.md) / ready | 対象の識別子とテナントの文脈 |
| stop | ready | 停止 | リンクを選択したとき | UI 内の操作 | エージェントの一覧へ進む | [Agent 一覧](../../identity-management/pages/admin-agents.md) / ready | 対象の識別子とテナントの文脈 |
| audit | ready | 監査 | リンクを選択したとき | UI 内の操作 | 監査イベントへ進む | [監査イベント](../../audit/pages/admin-audit-events.md) / ready | 対象の識別子とテナントの文脈 |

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

- [TypeSpec の定義](../../../../spec/modules/frontend/pages.tsp)
- [共通の UI 設計](../../../design/application/user-interface.md)
- [共通の UI 規則](../../../design/application/user-interface.md)

[Frontendのページ一覧へ戻る](README.md)
