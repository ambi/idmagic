# ディレクトリ同期

ディレクトリとの接続状態を確認する。

- URL：`/admin/directory-connectors`（ID：`admin-directory-connectors`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [ディレクトリ連携](../../../reference/ui-pages/admin/directories/README.md)
- 入口：管理メニュー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/sourcing/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 接続名、状態と最終接続
- 作成、詳細と再取得

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| refresh | 再取得 | Sourcing.ListDirectoryConnectors | 接続状態を更新する | このページ |
| create | 登録 | なし | 移動先を表示する | [Directory Connector の登録](admin-directory-connector-create.md) |
| detail | 詳細 | なし | 移動先を表示する | [Directory Connector の詳細](admin-directory-connector-detail.md) |
