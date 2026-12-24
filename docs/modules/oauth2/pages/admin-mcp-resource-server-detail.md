# MCP サーバーの利用者と AI アプリ

この文書は、MCP サーバーの利用者と AI アプリの操作と状態を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[OAuth2](../README.md) / [ページ一覧](README.md) / MCP サーバーの利用者と AI アプリ

分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [Agent 管理](../../../reference/ui-pages/admin/agents/README.md)

`admin-mcp-resource-server-detail`　`/admin/mcp-resource-servers/$resourceServerId`

社員の AI アプリから MCP サーバーを使うための許可を一か所で終える

| 項目 | 内容 |
| --- | --- |
| 主担当 | [OAuth2](../README.md) |
| 利用者 | テナント管理者 |
| 入口 | MCP サーバーの一覧 |
| 利用条件 | 対象テナントの管理権限で参照し、操作の認可は API が判断する。 |
| 表示内容 | MCP サーバーの URL、段階ごとの段階のスコープと変更度、Gateway の上流の規則による段階ごとのツール、MCP サーバーを中継する Gateway の画面へのリンク、許可した AI アプリと AI アプリごとの接続の手順、利用者、Group、Agent、WAG 発行ポリシーへの段階の割当と、検索による追加、利用者と Agent の組が実行できるかの結論、本人の代理で動く Agent には本人と Agent の両方の割当が要ることの説明 |

利用手順は[OAuth2 のページ一覧](README.md)にまとめる。

個々の入力項目は実装の画面が持ち、受理範囲は API 契約と[共通の UI 設計](../../../design/application/user-interface.md)の検証の分担が定める。

## 操作と結果の詳細

| 操作 | 起点 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- | --- |
| addApp | ready | AI アプリを追加 | 常時 | IdMagic.Application.Operations.CreateAdminApplication、IdMagic.Application.Operations.UpdateApplicationOidcConfig、IdMagic.OAuth2.Operations.UpdateAdminMcpResourceServer | 同じ URL のアプリケーションを使うか作り、接続先の AI アプリに加える | [MCP サーバーの利用者と AI アプリ](admin-mcp-resource-server-detail.md) / ready | 対象の識別子と操作の入力値 |
| removeApp | ready | AI アプリを外す | 常時 | IdMagic.OAuth2.Operations.UpdateAdminMcpResourceServer | 接続先の AI アプリから除く | [MCP サーバーの利用者と AI アプリ](admin-mcp-resource-server-detail.md) / ready | 対象の識別子と操作の入力値 |
| assign | ready | 主体と段階を選んで割当を確定 | 常時 | IdMagic.Authorization.Operations.WriteMcpAssignments、IdMagic.Authorization.Operations.ListMcpAssignments | その主体の段階を置き換えて一覧を更新する | [MCP サーバーの利用者と AI アプリ](admin-mcp-resource-server-detail.md) / ready | 対象の識別子と操作の入力値 |
| revoke | ready | 割当の取消を確定 | 常時 | IdMagic.Authorization.Operations.WriteMcpAssignments、IdMagic.Authorization.Operations.ListMcpAssignments | その主体の段階の割当を削除して一覧を更新する | [MCP サーバーの利用者と AI アプリ](admin-mcp-resource-server-detail.md) / ready | 対象の識別子と操作の入力値 |
| check | ready | 利用者と Agent を選んで確認 | 常時 | IdMagic.Authorization.Operations.CheckMcpAssignment | 段階ごとの結論を表示する | [MCP サーバーの利用者と AI アプリ](admin-mcp-resource-server-detail.md) / ready | 対象の識別子と操作の入力値 |
| edit | ready | 編集 | 常時 | UI 内の操作 | 移動先を表示する | [MCP サーバーの編集](admin-mcp-resource-server-edit.md) / ready | なし |
| back | ready | 戻る | 常時 | UI 内の操作 | 移動先を表示する | [MCP サーバー](admin-mcp-resource-servers.md) / ready | なし |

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
