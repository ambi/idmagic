# ユーザー一覧

ユーザーを検索し、対象の確認と管理の入口を示す。

- URL：`/admin/users`（ID：`admin-users`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [ユーザー管理](../../../reference/ui-pages/admin/users/README.md)
- 入口：管理コンソールのユーザー一覧または対象ユーザーの詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 検索語と状態による絞り込み。条件は URL に保持する
- ユーザー名、表示名、メールアドレス、状態と実効ロール
- 総件数、ページ送りと再取得
- 選択したユーザーの概要、必須アクション、ロールと出どころ、所属グループ
- 無効化、削除の予約、完全削除と復元の確認
- 作成と CSV の入口

## 操作

| 操作 | 契機 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- |
| search | 検索または絞り込み | IdManagement.ListAdminUsers | 条件に合う一覧を表示する | このページ | query、status、cursor |
| select | ユーザーを選択 | なし | 選択したユーザーの概要を表示する | このページ | 対象の識別子と操作の入力値 |
| status | 無効化を確認または有効化 | IdManagement.DisableAdminUser、IdManagement.EnableAdminUser | 状態を変更して一覧を再取得する | このページ | 対象の識別子と操作の入力値 |
| lifecycle | 削除・完全削除を確認または復元 | IdManagement.DeleteAdminUser、IdManagement.RestoreAdminUser | 削除の予約、完全削除または復元を行い一覧を再取得する | このページ | 対象の識別子と操作の入力値 |
| edit | 編集 | なし | 移動先を表示する | [ユーザーの編集](admin-user-edit.md) | ユーザー ID |
| group | 所属グループを開く | なし | 移動先を表示する | [グループ一覧](admin-groups.md) | グループ ID |
| detail | 詳細 | なし | 移動先を表示する | [ユーザー詳細](admin-user-detail.md) | ユーザー ID |
| create | ユーザーを追加 | なし | 移動先を表示する | [ユーザーの追加](admin-user-create.md) | なし |
| importCsv | CSV インポート | なし | 移動先を表示する | [ユーザーの CSV インポート](admin-user-import.md) | なし |
| exportCsv | CSV エクスポート | なし | 移動先を表示する | [ユーザーの CSV エクスポート](admin-user-export.md) | なし |
