# ワークロード ID 発行元の登録

外部発行者と検証に使う信頼情報を登録する。

- URL：`/admin/workload-identity/new`（ID：`admin-workload-trust-bundle-create`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [ワークロード ID 発行元](../../../reference/ui-pages/admin/workload/README.md)
- 入口：ワークロード ID 発行元
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/workloadidentity/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- OIDC、SPIFFE、WAG、Claude Managed Agents の種類の選択
- GitHub Actions、GitLab CI、Kubernetes、SPIFFE のテンプレートの選択
- OIDC の発行者、SPIFFE のトラストドメイン
- 署名の検証に使う鍵の、URL からの取得か貼り付けかの選択と、選んだ方の入力
- SPIFFE の発行者と最大有効期間の詳細設定
- 検証した主体を発行するトークンに載せるかの選択
- 発行者メタデータの取得候補
- WAG の発行者、区別クレーム、aud_tenant、識別クレームと公開鍵の取得元

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| discover | メタデータを取得 | 常時 | WorkloadIdentity.DiscoverWorkloadIssuerMetadata | 発行者の設定候補を表示する | このページ |
| save | 登録 | 作成が成功 | WorkloadIdentity.RegisterWorkloadTrustBundle | 一覧へ戻る | [ワークロード ID 発行元](admin-workload-identity.md) |
| saveWag | WAG の発行元を登録 | 作成が成功 | WorkloadIdentity.CreateWagProvider | 詳細を再取得し成功を通知する | [WAG 発行元の詳細](admin-wag-provider-detail.md) |
| cancel | キャンセル | 常時 | なし | 移動先を表示する | [ワークロード ID 発行元](admin-workload-identity.md) |
