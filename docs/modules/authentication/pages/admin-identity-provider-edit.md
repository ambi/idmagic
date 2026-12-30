# 外部 IdP の編集

接続と属性マッピングを変更し試す。

- URL：`/admin/identity-providers/$id/edit`（ID：`admin-identity-provider-edit`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [フェデレーション](../../../reference/ui-pages/admin/federation/README.md)
- 入口：一覧または詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/authentication/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 現在の接続設定
- メタデータの取得候補
- サンプルのクレームによるマッピングの試行

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| preview | メタデータ取得またはマッピングの試行 | 常時 | Authentication.PreviewIdentityProviderMetadata、Authentication.PreviewIdentityProviderMapping | 候補または変換結果を表示する | このページ |
| save | 保存 | 更新が成功 | Authentication.UpdateIdentityProviderConnection | 詳細へ戻る | [外部 IdP の詳細](admin-identity-provider-detail.md) |
| cancel | キャンセル | 常時 | なし | 移動先を表示する | [外部 IdP の詳細](admin-identity-provider-detail.md) |
