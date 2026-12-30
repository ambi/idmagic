# Directory Connector の詳細

接続の登録状態と取り込み結果を確認する。

- URL：`/admin/directory-connectors/$connectorId`（ID：`admin-directory-connector-detail`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [ディレクトリ連携](../../../reference/ui-pages/admin/directories/README.md)
- 入口：接続の一覧または登録後
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/sourcing/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 接続日時、鍵と登録期限
- 登録トークン再発行と無効化の確認
- 取り込み履歴と展開した失敗の詳細
- 委任認証への入口

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| reissue | 登録トークンの再発行を確認 | Sourcing.ReissueDirectoryConnectorEnrollment | 新しいトークンを一度だけ表示する | このページ |
| disable | 無効化を確認 | Sourcing.DisableDirectoryConnector | 接続の無効状態を表示する | このページ |
| delegation | 委任認証 | なし | 移動先を表示する | [ディレクトリの委任認証](admin-directory-delegated-authentication.md) |
| back | 戻る | なし | 移動先を表示する | [ディレクトリ同期](admin-directory-connectors.md) |
