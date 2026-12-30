# ロール一覧

テナントで割り当てられるロールを定義し、意味と付与人数を確認する。

- URL：`/admin/roles`（ID：`admin-roles`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [ユーザー管理](../../../reference/ui-pages/admin/users/README.md)
- 入口：管理メニュー、ユーザーとグループの編集
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 組み込みの定義とテナントの定義の名前、説明、種類と付与人数
- 組み込みの定義が許可する管理 API の操作
- 名前と説明を指定する作成のダイアログ
- テナントの定義の説明の編集のダイアログ
- 削除の確認と、割り当てが残るときの案内

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| refresh | 再取得または選択 | 常時 | IdManagement.ListRoleDefinitions、OAuth2.ListAdminRolePolicies | 定義と付与されたユーザーを表示する | このページ |
| create | 追加 | 作成が成功 | IdManagement.CreateRoleDefinition | 一覧を再取得して通知する | このページ |
| update | 説明を保存 | 更新が成功 | IdManagement.UpdateRoleDefinition | 一覧を再取得して通知する | このページ |
| delete | 削除を確認 | 削除が成功 | IdManagement.DeleteRoleDefinition | 一覧を再取得して通知する | このページ |
| failure | 作成、保存または削除 | 拒否または通信失敗 | なし | 入力を保持してダイアログに問題を表示する | このページ（error） |
| detail | 詳細 | 常時 | なし | 移動先を表示する | [ロール詳細](admin-role-detail.md) |
| users | 付与ユーザーを開く | 常時 | なし | 移動先を表示する | [ユーザー一覧](admin-users.md) |
