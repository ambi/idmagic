# 外部 IdP の詳細

認証先の接続、マッピングと状態を確認する。

- URL：`/admin/identity-providers/$id`（ID：`admin-identity-provider-detail`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [フェデレーション](../../../reference/ui-pages/admin/federation/README.md)
- 入口：外部 IdP 一覧
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/authentication/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 接続設定と属性マッピング
- 接続テスト、有効化と停止・削除の確認

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| edit | 編集 | 常時 | なし | 移動先を表示する | [外部 IdP の編集](admin-identity-provider-edit.md) |
| test | 接続をテスト | 常時 | Authentication.TestIdentityProviderConnection | テスト結果を表示する | このページ |
| toggle | 有効化または無効化を確認 | 常時 | Authentication.ActivateIdentityProviderConnection、Authentication.DisableIdentityProviderConnection | 接続状態を更新する | このページ |
| delete | 削除を確認 | 削除が成功 | Authentication.DeleteIdentityProviderConnection | 一覧へ戻る | [外部 ID プロバイダーの一覧](admin-identity-providers.md) |
| back | 戻る | 常時 | なし | 移動先を表示する | [外部 ID プロバイダーの一覧](admin-identity-providers.md) |
