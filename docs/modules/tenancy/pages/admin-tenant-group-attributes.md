# グループ属性の定義

グループのカスタム属性を管理する。

- URL：`/admin/tenant/group_attributes`（ID：`admin-tenant-group-attributes`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [設定](../../../reference/ui-pages/admin/settings/README.md)
- 入口：管理メニュー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/tenancy/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 型、表示と編集の設定
- 編集ダイアログ、削除の確認と新規定義

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| create | 追加 | なし | 移動先を表示する | [グループ属性の追加](admin-group-attribute-create.md) |
| save | 編集を保存または削除を確認 | Tenancy.UpdateTenantGroupAttributeSchema | グループ属性の定義を更新する | このページ |
| refresh | 再取得 | Tenancy.GetTenantGroupAttributeSchema | 現在の定義を表示する | このページ |
