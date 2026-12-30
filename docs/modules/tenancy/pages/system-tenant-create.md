# テナントの追加

テナントの識別子と初期設定を登録する。

- URL：`/system/new-tenant`（ID：`system-tenant-create`）
- 分類：[システムコンソール](../../../reference/ui-pages/system/README.md) / [テナント](../../../reference/ui-pages/system/tenants/README.md)
- 入口：テナント一覧
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/tenancy/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 識別子、表示名と初期設定
- 再認証、作成とキャンセル

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| save | 追加 | 必要な再認証と登録が成功 | Tenancy.CreateTenant | 作成したテナントの詳細へ進む | [テナント詳細](system-tenant-detail.md) |
| cancel | キャンセル | 常時 | なし | 移動先を表示する | [テナント一覧](system-tenants.md) |
