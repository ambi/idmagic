# Entra ドメインの追加

ドメインの信頼を登録する。

- URL：`/admin/applications/$applicationId/entra/new`（ID：`admin-entra-federation-add`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [フェデレーション](../../../reference/ui-pages/admin/federation/README.md)
- 入口：Microsoft Entra ID のアプリの詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/ws-federation/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- ドメインと信頼先の設定
- Immutable ID と移行の案内

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| save | 登録 | 保存が成功 | WsFederation.ConfigureEntraFederation | 登録したドメインへ進む | [ドメインの詳細](admin-entra-federation-domain.md) |
| cancel | キャンセル | 常時 | なし | 移動先を表示する | [アプリケーション詳細](../../application/pages/admin-application-detail.md) |
