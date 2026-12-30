# グループ属性の追加

新しいグループ属性を登録する。

- URL：`/admin/tenant/group_attributes/new`（ID：`admin-group-attribute-create`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [設定](../../../reference/ui-pages/admin/settings/README.md)
- 入口：グループ属性の定義
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/tenancy/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 属性の型と表示・編集の設定
- 保存とキャンセル

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| save | 保存 | 定義の更新が成功 | Tenancy.GetTenantGroupAttributeSchema、Tenancy.UpdateTenantGroupAttributeSchema | グループ属性の一覧へ戻る | [グループ属性の定義](admin-tenant-group-attributes.md) |
| cancel | キャンセル | 常時 | なし | 移動先を表示する | [グループ属性の定義](admin-tenant-group-attributes.md) |
