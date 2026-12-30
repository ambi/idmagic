# Directory Connector の登録

接続を登録し、登録トークンを取得する。

- URL：`/admin/directory-connectors/new`（ID：`admin-directory-connector-create`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [ディレクトリ連携](../../../reference/ui-pages/admin/directories/README.md)
- 入口：ディレクトリ同期の一覧
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/sourcing/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 接続名の登録
- 認証専用 Connector の SCIM 取り込み元とカスタム属性の設定
- 登録トークンの一度だけの表示
- 登録後のセットアップ案内

## 操作

| 操作 | 起点 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| save | ready | 登録 | Sourcing.CreateDirectoryConnector | 登録トークンを表示する | このページ（success） |
| detail | success | 詳細へ | なし | 移動先を表示する | [Directory Connector の詳細](admin-directory-connector-detail.md) |
| cancel | ready | キャンセルまたは戻る | なし | 移動先を表示する | [ディレクトリ同期](admin-directory-connectors.md) |
