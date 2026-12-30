# ユーザー属性の定義

ユーザーのカスタム属性の型と公開範囲を管理する。

- URL：`/admin/tenant/attributes`（ID：`admin-tenant-attributes`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [設定](../../../reference/ui-pages/admin/settings/README.md)
- 入口：管理メニュー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/tenancy/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 型、表示名、編集・閲覧範囲と並び順
- 一意性と大小文字の比較設定
- 属性を編集するダイアログと削除の確認
- 新規定義への入口

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| create | 追加 | なし | 移動先を表示する | [ユーザー属性の追加](admin-tenant-attribute-create.md) |
| save | 編集を保存または削除を確認 | Tenancy.UpdateTenantUserAttributeSchema | 属性の定義を更新する | このページ |
| refresh | 再取得 | Tenancy.GetTenantUserAttributeSchema | 現在の定義を表示する | このページ |
