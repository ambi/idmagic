# MCP サーバーの利用割当

この文書は、MCP サーバーの利用割当の操作と状態を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[OAuth2](../README.md) / [ページ一覧](README.md) / MCP サーバーの利用割当

分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [Agent 管理](../../../reference/ui-pages/admin/agents/README.md)

`admin-mcp-agent-access`　`/admin/mcp-resource-servers/$resourceServerId/access`

接続先の操作を使える Agent、利用者、Group、WAG 発行ポリシーを確認し、利用者、Group と WAG 発行ポリシーの割当を管理する

| 項目 | 内容 |
| --- | --- |
| 主担当 | [OAuth2](../README.md) |
| 利用者 | テナント管理者 |
| 入口 | リソースサーバー一覧 |
| 利用条件 | 対象テナントの管理権限で参照し、操作の認可は API が判断する。 |
| 表示内容 | 対象サーバーと Agent のアクセス概要、Agent のリソース割り当ての編集へのリンク、操作ごとの利用者、Group と WAG 発行ポリシーの割当と対象の範囲、利用者や Group の割当だけでは Agent が実行できないことの説明、WAG 発行ポリシーへの割当では Agent の割当が要らないことの説明 |

利用手順は[OAuth2 のページ一覧](README.md)にまとめる。

個々の入力項目は実装の画面が持ち、受理範囲は API 契約と[共通の UI 設計](../../../design/application/user-interface.md)の検証の分担が定める。

## 操作と結果の詳細

| 操作 | 起点 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- | --- |
| assign | ready | 利用者、Group か WAG 発行ポリシーの割当を追加 | 常時 | IdMagic.Authorization.Operations.WriteRelationTuples | 操作の割当と対象の範囲を書いて一覧を更新する | [MCP サーバーの利用割当](admin-mcp-agent-access.md) / ready | 対象の識別子と操作の入力値 |
| revoke | ready | 割当の取消を確定 | 常時 | IdMagic.Authorization.Operations.WriteRelationTuples | その主体の操作の割当と対象の範囲を削除して一覧を更新する | [MCP サーバーの利用割当](admin-mcp-agent-access.md) / ready | 対象の識別子と操作の入力値 |
| edit | ready | Agent のアクセスを編集 | 常時 | UI 内の操作 | 移動先を表示する | [Agent のリソースの編集](../../identity-management/pages/admin-agent-resources-edit.md) / ready | Agent ID と対象サーバー |
| back | ready | 戻る | 常時 | UI 内の操作 | 移動先を表示する | [MCP リソースサーバー](admin-mcp-resource-servers.md) / ready | なし |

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

- [TypeSpec の定義](../../../../spec/modules/oauth2/pages.tsp)
- [共通の UI 設計](../../../design/application/user-interface.md)
- [共通の UI 規則](../../../design/application/user-interface.md)

[OAuth2のページ一覧へ戻る](README.md)
