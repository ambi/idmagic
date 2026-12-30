# 外部 ID プロバイダーの一覧

外部認証の接続状態と設定を管理する。

- URL：`/admin/identity-providers`（ID：`admin-identity-providers`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [フェデレーション](../../../reference/ui-pages/admin/federation/README.md)
- 入口：管理メニュー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/authentication/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 接続方式、状態と選択対象の概要
- 接続テスト、有効化、無効化と削除確認

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| refresh | 再取得または接続テスト | Authentication.ListIdentityProviderConnections、Authentication.TestIdentityProviderConnection | 接続状態またはテスト結果を表示する | このページ |
| status | 有効化または無効化・削除を確認 | Authentication.ActivateIdentityProviderConnection、Authentication.DisableIdentityProviderConnection、Authentication.DeleteIdentityProviderConnection | 対象の状態と一覧を更新する | このページ |
| create | 登録 | なし | 移動先を表示する | [外部 IdP の登録](admin-identity-provider-create.md) |
| detail | 詳細 | なし | 移動先を表示する | [外部 IdP の詳細](admin-identity-provider-detail.md) |
| edit | 編集 | なし | 移動先を表示する | [外部 IdP の編集](admin-identity-provider-edit.md) |
