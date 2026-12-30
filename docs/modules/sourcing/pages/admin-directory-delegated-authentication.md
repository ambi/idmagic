# ディレクトリの委任認証

認証委任の設定と疎通を確認する。

- URL：`/admin/directory-connectors/$connectorId/delegated-authentication`（ID：`admin-directory-delegated-authentication`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [ディレクトリ連携](../../../reference/ui-pages/admin/directories/README.md)
- 入口：Directory Connector の詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/sourcing/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 有効状態、ドメインと失敗時の扱い
- 認証専用 Connector での SCIM User の関連付けと解除
- ユーザーとパスワードによる認証テスト
- テスト後にパスワードを消し結果を表示する

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| save | 保存 | Sourcing.ConfigureDirectoryDelegation | 委任認証の設定を更新する | このページ |
| test | 認証をテスト | Sourcing.TestDirectoryDelegation | 認証結果を表示し送信したパスワードを消す | このページ |
| link | 検証して関連付ける | Sourcing.LinkScimDirectoryUser | AD 認証の関連付けの成否を表示する | このページ |
| unlink | 関連付けの解除を確認 | Sourcing.UnlinkScimDirectoryUser | 解除の成否を表示する | このページ |
| back | 戻る | なし | 移動先を表示する | [Directory Connector の詳細](admin-directory-connector-detail.md) |
