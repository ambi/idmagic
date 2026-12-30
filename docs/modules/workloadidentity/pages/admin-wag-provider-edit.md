# WAG 発行元の編集

名前と公開鍵の取得元を一回で保存する。

- URL：`/admin/workload-identity/wag-providers/$providerId/edit`（ID：`admin-wag-provider-edit`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [ワークロード ID 発行元](../../../reference/ui-pages/admin/workload/README.md)
- 入口：WAG 発行元の詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/workloadidentity/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 変更できない発行元の識別条件と識別クレーム
- 公開鍵の取得元と既存の鍵を保持する選択
- 保存とキャンセル

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| save | 保存 | 更新が成功 | WorkloadIdentity.UpdateWagProvider | 詳細を再取得し成功を通知する | [WAG 発行元の詳細](admin-wag-provider-detail.md) |
| cancel | キャンセル | 常時 | なし | 移動先を表示する | [WAG 発行元の詳細](admin-wag-provider-detail.md) |
