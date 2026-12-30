# プロビジョニングの概要

テナント内の接続状態を一覧で確認する。

- URL：`/admin/provisioning`（ID：`admin-provisioning`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [プロビジョニング](../../../reference/ui-pages/admin/provisioning/README.md)
- 入口：管理メニュー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/provisioning/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 接続先、状態とエラー
- 対象アプリケーションの同期管理への入口

## 操作

| 操作 | 契機 | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- |
| detail | 接続先を開く | 移動先を表示する | [アプリケーションのプロビジョニング](admin-application-provisioning.md) | アプリケーション ID |
