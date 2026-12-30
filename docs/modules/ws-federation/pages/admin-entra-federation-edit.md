# Entra ドメインの編集

ドメインの信頼設定を更新する。

- URL：`/admin/applications/$applicationId/entra/$domain/edit`（ID：`admin-entra-federation-edit`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [フェデレーション](../../../reference/ui-pages/admin/federation/README.md)
- 入口：ドメイン詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/ws-federation/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 現在の設定と変更
- 保存とキャンセル

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| save | 保存 | 保存が成功 | WsFederation.ConfigureEntraFederation | ドメイン詳細へ戻る | [ドメインの詳細](admin-entra-federation-domain.md) |
| cancel | キャンセル | 常時 | なし | 移動先を表示する | [ドメインの詳細](admin-entra-federation-domain.md) |
