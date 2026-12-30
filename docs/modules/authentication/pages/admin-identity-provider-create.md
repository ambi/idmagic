# 外部 IdP の登録

接続方式、認証先と属性マッピングを登録する。

- URL：`/admin/identity-providers/new`（ID：`admin-identity-provider-create`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [フェデレーション](../../../reference/ui-pages/admin/federation/README.md)
- 入口：外部 IdP 一覧
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/authentication/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 方式別の設定とメタデータ取得候補
- 属性とロールの対応
- 作成とキャンセル

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| preview | メタデータを取得 | 常時 | Authentication.PreviewIdentityProviderMetadata | 設定に適用できる候補を表示する | このページ |
| save | 登録 | 登録が成功 | Authentication.CreateIdentityProviderConnection | 接続の詳細へ進む | [外部 IdP の詳細](admin-identity-provider-detail.md) |
| cancel | キャンセル | 常時 | なし | 移動先を表示する | [外部 ID プロバイダーの一覧](admin-identity-providers.md) |
