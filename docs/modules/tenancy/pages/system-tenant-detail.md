# テナント詳細

状態、入口の方式とクォータを確認する。

- URL：`/system/tenants/$realm`（ID：`system-tenant-detail`）
- 分類：[システムコンソール](../../../reference/ui-pages/system/README.md) / [テナント](../../../reference/ui-pages/system/tenants/README.md)
- 入口：テナント一覧または保存後
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/tenancy/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 基本情報と状態
- 有効化と無効化の確認
- 基本情報、入口方式とクォータへの編集の入口

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| edit | 基本情報を編集 | なし | 移動先を表示する | [テナントの基本情報の編集](system-tenant-edit.md) |
| endpoint | 入口方式を変更 | なし | 移動先を表示する | [テナントの入口方式](system-tenant-endpoint-style.md) |
| quota | クォータを編集 | なし | 移動先を表示する | [テナントのクォータ](system-tenant-quota.md) |
| status | 有効化または無効化を確認 | Tenancy.EnableTenant、Tenancy.DisableTenant | 状態を変更し詳細を再取得する | このページ |
| back | 戻る | なし | 移動先を表示する | [テナント一覧](system-tenants.md) |
