# ワークロード ID 発行元の詳細

発行者の信頼状態と利用している Agent を確認する。

- URL：`/admin/workload-identity/$trustBundleId`（ID：`admin-workload-trust-bundle-detail`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [ワークロード ID 発行元](../../../reference/ui-pages/admin/workload/README.md)
- 入口：ワークロード ID 発行元
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/workloadidentity/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 信頼情報と JWKS の更新結果
- 有効化、無効化と削除の確認
- 関連付けの一覧と Agent の資格情報へのリンク

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| edit | 編集 | 常時 | なし | 移動先を表示する | [ワークロード ID 発行元の編集](admin-workload-trust-bundle-edit.md) |
| refresh | 公開鍵を再取得 | 常時 | WorkloadIdentity.RefreshWorkloadTrustBundleJWKS | JWKS の更新結果を表示する | このページ |
| status | 有効化または無効化を確認 | 常時 | WorkloadIdentity.EnableWorkloadTrustBundle、WorkloadIdentity.DisableWorkloadTrustBundle | ワークロード ID 発行元の状態を更新する | このページ |
| delete | 削除を確認 | 削除が成功 | WorkloadIdentity.DeleteWorkloadTrustBundle | 一覧へ戻る | [ワークロード ID 発行元](admin-workload-identity.md) |
| credentials | Agent の資格情報を開く | 常時 | なし | 移動先を表示する | [Agent の資格情報](../../identity-management/pages/admin-agent-credentials.md) |
| back | 戻る | 常時 | なし | 移動先を表示する | [ワークロード ID 発行元](admin-workload-identity.md) |
