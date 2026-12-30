# テナント一覧

テナントの状態と管理の入口を確認する。

- URL：`/system/tenants`（ID：`system-tenants`）
- 分類：[システムコンソール](../../../reference/ui-pages/system/README.md) / [テナント](../../../reference/ui-pages/system/tenants/README.md)
- 入口：システムコンソール
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/tenancy/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- テナントの一覧と再取得
- 詳細、編集と新規作成
- 有効化と無効化の確認、再認証

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| refresh | 再取得 | Tenancy.ListTenants | 現在のテナント一覧を表示する | このページ |
| create | 追加 | なし | 移動先を表示する | [テナントの追加](system-tenant-create.md) |
| detail | 詳細 | なし | 移動先を表示する | [テナント詳細](system-tenant-detail.md) |
| edit | 編集 | なし | 移動先を表示する | [テナントの基本情報の編集](system-tenant-edit.md) |
| status | 有効化または無効化を確認 | Tenancy.EnableTenant、Tenancy.DisableTenant | 状態を変更し一覧を再取得する | このページ |
