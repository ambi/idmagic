# テナントのクォータ

テナントの上限と使用量を確認し上限を変更する。

- URL：`/system/tenants/$realm/quota`（ID：`system-tenant-quota`）
- 分類：[システムコンソール](../../../reference/ui-pages/system/README.md) / [テナント](../../../reference/ui-pages/system/tenants/README.md)
- 入口：テナント詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/tenancy/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 現在の使用量と上限
- 再認証、保存とキャンセル

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| save | 保存 | 更新が成功 | Tenancy.UpdateTenantQuota | 変更後の詳細へ戻る | [テナント詳細](system-tenant-detail.md) |
| cancel | キャンセル | 常時 | なし | 移動先を表示する | [テナント詳細](system-tenant-detail.md) |
