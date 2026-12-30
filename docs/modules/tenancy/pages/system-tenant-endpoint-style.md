# テナントの入口方式

テナントの URL 方式を影響を確認して変更する。

- URL：`/system/tenants/$realm/endpoint-style`（ID：`system-tenant-endpoint-style`）
- 分類：[システムコンソール](../../../reference/ui-pages/system/README.md) / [テナント](../../../reference/ui-pages/system/tenants/README.md)
- 入口：テナント詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/tenancy/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 現在と変更後の URL 方式
- 既存連携への影響と変更確認
- 再認証とキャンセル

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| save | 変更を確認して保存 | 更新が成功 | Tenancy.SetTenantEndpointStyle | 変更後の詳細へ戻る | [テナント詳細](system-tenant-detail.md) |
| cancel | キャンセル | 常時 | なし | 移動先を表示する | [テナント詳細](system-tenant-detail.md) |
