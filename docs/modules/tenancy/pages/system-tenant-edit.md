# テナントの基本情報の編集

表示情報と基本設定を変更する。

- URL：`/system/tenants/$realm/edit`（ID：`system-tenant-edit`）
- 分類：[システムコンソール](../../../reference/ui-pages/system/README.md) / [テナント](../../../reference/ui-pages/system/tenants/README.md)
- 入口：テナント詳細または一覧
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/tenancy/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 既存設定と未保存の変更
- 必要な再認証、保存とキャンセル

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| save | 保存 | 更新が成功 | Tenancy.UpdateTenant | 再取得した詳細へ戻る | [テナント詳細](system-tenant-detail.md) |
| cancel | キャンセル | 常時 | なし | 移動先を表示する | [テナント詳細](system-tenant-detail.md) |
