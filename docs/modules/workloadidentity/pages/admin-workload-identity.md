# ワークロード ID 発行元

Agent が動く環境（SPIRE、Kubernetes など）が発行する ID を信頼する設定を、複数の Agent で共有する発行元として管理する。

- URL：`/admin/workload-identity`（ID：`admin-workload-identity`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [ワークロード ID 発行元](../../../reference/ui-pages/admin/workload/README.md)
- 入口：Agent 一覧のタブ
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/workloadidentity/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- エージェントとワークロード ID 発行元のタブ
- SPIFFE、OIDC、WAG、Claude Managed Agents の発行元の名前、種類、発行者またはトラストドメインと状態
- テナント全体の WAG の受け入れ状態と確認付きの変更
- 再取得、登録と詳細

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| refresh | 再取得 | WorkloadIdentity.ListWorkloadTrustBundles、WorkloadIdentity.ListWagProviders、WorkloadIdentity.GetWagSettings | ワークロード ID 発行元の一覧を更新する | このページ |
| wagSettings | WAG の受け入れ状態の変更を確認 | WorkloadIdentity.PutWagSettings | テナント全体の受け入れ状態を更新する | このページ |
| wagDetail | WAG の発行元の詳細 | なし | 移動先を表示する | [WAG 発行元の詳細](admin-wag-provider-detail.md) |
| create | 登録 | なし | 移動先を表示する | [ワークロード ID 発行元の登録](admin-workload-trust-bundle-create.md) |
| detail | 詳細 | なし | 移動先を表示する | [ワークロード ID 発行元の詳細](admin-workload-trust-bundle-detail.md) |
