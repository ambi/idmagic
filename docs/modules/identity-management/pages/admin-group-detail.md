# グループ詳細

グループの属性とメンバーを確認する。

- URL：`/admin/groups/$groupId`（ID：`admin-group-detail`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [グループ管理](../../../reference/ui-pages/admin/groups/README.md)
- 入口：グループへの直接アクセス
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- Group の種別、ロール、属性と管理元
- メンバーの一覧。エージェントの Group では Agent の一覧
- メンバーの CSV 出力の入口
- 削除の確認

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- |
| edit | 編集 | 常時 | なし | 移動先を表示する | [グループの編集](admin-group-edit.md) | なし |
| exportMembers | メンバーを出力する | 常時 | なし | 移動先を表示する | [グループメンバーの CSV エクスポート](admin-group-members-export.md) | なし |
| member | メンバーのユーザーを開く | 常時 | なし | 移動先を表示する | [ユーザー一覧](admin-users.md) | ユーザー名 |
| delete | 削除を確認 | 確認後に削除が成功 | IdManagement.DeleteGroup | 一覧へ戻る | [グループ一覧](admin-groups.md) | なし |
| back | 戻る | 常時 | なし | 移動先を表示する | [グループ一覧](admin-groups.md) | なし |
