# ロール一覧

この文書は、ロール一覧の操作と状態を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[IdManagement](../README.md) / [ページ一覧](README.md) / ロール一覧

分類：[管理コンソール](../../../design/application/pages/admin/README.md) / [ユーザー管理](../../../design/application/pages/admin/users/README.md)

`admin-roles`　`/admin/roles`

テナントで割り当てられるロールを定義し、意味と付与人数を確認する

| 項目 | 内容 |
| --- | --- |
| 主担当 | [IdManagement](../README.md) |
| 利用者 | テナント管理者 |
| 入口 | 管理メニュー、ユーザーとグループの編集 |
| 利用条件 | 対象テナントの管理権限で参照し、操作の認可は API が判断する。 |
| 表示内容 | 組み込みの定義とテナントの定義の名前、説明、種類と付与人数、組み込みの定義が許可する管理 API の操作、名前と説明を指定する作成のダイアログ、テナントの定義の説明の編集のダイアログ、削除の確認と、割り当てが残るときの案内 |

利用手順は[IdManagement のページ一覧](README.md)にまとめる。

個々の入力項目は実装の画面が持ち、受理範囲は API 契約と[共通の UI 設計](../../../design/application/user-interface.md)の検証の分担が定める。

## 操作と結果の詳細

| 操作 | 起点 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- | --- |
| refresh | ready | 再取得または選択 | 常時 | IdMagic.IdManagement.Operations.ListRoleDefinitions、IdMagic.OAuth2.Operations.ListAdminRolePolicies | 定義と付与されたユーザーを表示する | [ロール一覧](admin-roles.md) / ready | 対象の識別子と操作の入力値 |
| create | ready | 追加 | 作成が成功 | IdMagic.IdManagement.Operations.CreateRoleDefinition | 一覧を再取得して通知する | [ロール一覧](admin-roles.md) / ready | 対象の識別子と操作の入力値 |
| update | ready | 説明を保存 | 更新が成功 | IdMagic.IdManagement.Operations.UpdateRoleDefinition | 一覧を再取得して通知する | [ロール一覧](admin-roles.md) / ready | 対象の識別子と操作の入力値 |
| delete | ready | 削除を確認 | 削除が成功 | IdMagic.IdManagement.Operations.DeleteRoleDefinition | 一覧を再取得して通知する | [ロール一覧](admin-roles.md) / ready | 対象の識別子と操作の入力値 |
| failure | ready | 作成、保存または削除 | 拒否または通信失敗 | UI 内の操作 | 入力を保持してダイアログに問題を表示する | [ロール一覧](admin-roles.md) / error | 対象の識別子と操作の入力値 |
| detail | ready | 詳細 | 常時 | UI 内の操作 | 移動先を表示する | [ロール詳細](admin-role-detail.md) / ready | なし |
| users | ready | 付与ユーザーを開く | 常時 | UI 内の操作 | 移動先を表示する | [ユーザー一覧](admin-users.md) / ready | なし |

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
| empty | 対象がないことと、作成または検索条件を変える入口を示す。 |

## 関連する設計

- [TypeSpec の定義](../../../../spec/modules/identity-management/pages.tsp)
- [共通の UI 設計](../../../design/application/user-interface.md)
- [共通の UI 規則](../../../design/application/user-interface.md)

[IdManagementのページ一覧へ戻る](README.md)
