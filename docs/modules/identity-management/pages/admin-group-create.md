# グループの追加

グループの基本情報とカスタム属性を登録する。

- URL：`/admin/groups/new`（ID：`admin-group-create`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [グループ管理](../../../reference/ui-pages/admin/groups/README.md)
- 入口：グループ一覧
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 人の Group かエージェントの Group かの選択
- 名前、説明、メールと定義済みのロール
- admin を加える作成の前の確認
- 定義に応じたグループ属性

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| save | 追加 | 登録が成功 | IdManagement.CreateGroup | 作成したグループの詳細へ進む | [グループ詳細](admin-group-detail.md) |
| cancel | キャンセル | 常時 | なし | 移動先を表示する | [グループ一覧](admin-groups.md) |
