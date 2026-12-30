# ユーザー属性の追加

新しいカスタム属性を登録する。

- URL：`/admin/tenant/attributes/new`（ID：`admin-tenant-attribute-create`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [設定](../../../reference/ui-pages/admin/settings/README.md)
- 入口：ユーザー属性の定義
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/tenancy/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 型、名前、公開範囲と入力の選択肢
- 一意性と大小文字の比較設定
- 保存とキャンセル

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| save | 保存 | 定義の更新が成功 | Tenancy.UpdateTenantUserAttributeSchema | ユーザー属性の一覧へ戻る | [ユーザー属性の定義](admin-tenant-attributes.md) |
| cancel | キャンセル | 常時 | なし | 移動先を表示する | [ユーザー属性の定義](admin-tenant-attributes.md) |
