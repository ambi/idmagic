# ロール詳細

一つのロールの説明、権限と付与先を確認する。

- URL：`/admin/roles/$name`（ID：`admin-role-detail`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [ユーザー管理](../../../reference/ui-pages/admin/users/README.md)
- 入口：ロール一覧
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 説明と種類
- 組み込みの定義の操作と対象範囲
- 付与人数とユーザー名

## 操作

| 操作 | 契機 | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- |
| users | 付与ユーザーを開く | 移動先を表示する | [ユーザー一覧](admin-users.md) | ロール名の検索条件 |
| back | 戻る | 移動先を表示する | [ロール一覧](admin-roles.md) | なし |
