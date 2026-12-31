# ワークロード ID 発行元の編集

発行者の信頼情報を更新する。

- URL：`/admin/workload-identity/$trustBundleId/edit`（ID：`admin-workload-trust-bundle-edit`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [ワークロード ID 発行元](../../../reference/ui-pages/admin/workload/README.md)
- 入口：ワークロード ID 発行元の詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/workloadidentity/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 現在の発行者と検証設定
- 鍵の取得元の切り替えと、保存済みの貼り付けた鍵を空欄で保つこと
- 検証した主体を発行するトークンに載せるかの選択
- 保存とキャンセル

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| save | 保存 | 更新が成功 | WorkloadIdentity.UpdateWorkloadTrustBundle | 詳細へ戻る | [ワークロード ID 発行元の詳細](admin-workload-trust-bundle-detail.md) |
| cancel | キャンセル | 常時 | なし | 移動先を表示する | [ワークロード ID 発行元の詳細](admin-workload-trust-bundle-detail.md) |
