# グループ一覧

グループを選び、ロールと所属人数を確認する。

- URL：`/admin/groups`（ID：`admin-groups`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [グループ管理](../../../reference/ui-pages/admin/groups/README.md)
- 入口：管理メニュー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- ページ送りと再取得
- 選択したグループの詳細と削除の確認
- 作成、CSV 取り込みと出力への入口

## 操作

| 操作 | 契機 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- |
| refresh | 選択または再取得 | IdManagement.ListGroups | 選択対象の詳細と一覧を表示する | このページ | 対象の識別子と操作の入力値 |
| create | 追加 | なし | 移動先を表示する | [グループの追加](admin-group-create.md) | なし |
| detail | 詳細 | なし | 移動先を表示する | [グループ詳細](admin-group-detail.md) | なし |
| edit | 編集 | なし | 移動先を表示する | [グループの編集](admin-group-edit.md) | なし |
| exportMembers | メンバーを出力する | なし | 移動先を表示する | [グループメンバーの CSV エクスポート](admin-group-members-export.md) | なし |
| member | メンバーのユーザーを開く | なし | 移動先を表示する | [ユーザー一覧](admin-users.md) | ユーザー名 |
| delete | 削除を確認 | IdManagement.DeleteGroup | 対象を削除して一覧を更新する | このページ | 対象の識別子と操作の入力値 |
| importCsv | CSV 取り込み | なし | 移動先を表示する | [グループの CSV インポート](admin-group-import.md) | なし |
| exportCsv | CSV 出力 | なし | 移動先を表示する | [グループの CSV エクスポート](admin-group-export.md) | なし |
