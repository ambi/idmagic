# ワークロード ID 発行元

この文書は、ワークロード ID 発行元のページ一覧を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[UI ページ](../../README.md) / [管理コンソール](../README.md)

## ページ一覧

| ページ | URL | 目的 |
| --- | --- | --- |
| [WAG 発行元の詳細](../../../../modules/workloadidentity/pages/admin-wag-provider-detail.md) | `/admin/workload-identity/wag-providers/$providerId` | 信頼登録を参照し、外部の主体を Agent に対応付ける |
| [WAG 発行元の編集](../../../../modules/workloadidentity/pages/admin-wag-provider-edit.md) | `/admin/workload-identity/wag-providers/$providerId/edit` | 名前と公開鍵の取得元を一回で保存する |
| [ワークロード ID 発行元](../../../../modules/workloadidentity/pages/admin-workload-identity.md) | `/admin/workload-identity` | Agent が動く環境（SPIRE、Kubernetes など）が発行する ID を信頼する設定を、複数の Agent で共有する発行元として管理する |
| [ワークロード ID 発行元の登録](../../../../modules/workloadidentity/pages/admin-workload-trust-bundle-create.md) | `/admin/workload-identity/new` | 外部発行者と検証に使う信頼情報を登録する |
| [ワークロード ID 発行元の詳細](../../../../modules/workloadidentity/pages/admin-workload-trust-bundle-detail.md) | `/admin/workload-identity/$trustBundleId` | 発行者の信頼状態と利用している Agent を確認する |
| [ワークロード ID 発行元の編集](../../../../modules/workloadidentity/pages/admin-workload-trust-bundle-edit.md) | `/admin/workload-identity/$trustBundleId/edit` | 発行者の信頼情報を更新する |
