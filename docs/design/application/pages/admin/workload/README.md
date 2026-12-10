# ワークロード ID 連携

この文書は、ワークロード ID 連携のページ一覧を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[UI ページ](../../README.md) / [管理コンソール](../README.md)

## ページ一覧

| ページ | URL | 目的 |
| --- | --- | --- |
| [ワークロード ID 連携](../../../../../modules/workloadidentity/pages/admin-workload-identity.md) | `/admin/workload-identity` | Agent が動く環境（SPIRE、Kubernetes など）が発行する ID を信頼する設定を、複数の Agent で共有するワークロード ID 連携先として管理する |
| [連携先の登録](../../../../../modules/workloadidentity/pages/admin-workload-trust-bundle-create.md) | `/admin/workload-identity/new` | 外部発行者と検証に使う信頼情報を登録する |
| [連携先の詳細](../../../../../modules/workloadidentity/pages/admin-workload-trust-bundle-detail.md) | `/admin/workload-identity/$trustBundleId` | 発行者の信頼状態と利用している Agent を確認する |
| [連携先の編集](../../../../../modules/workloadidentity/pages/admin-workload-trust-bundle-edit.md) | `/admin/workload-identity/$trustBundleId/edit` | 発行者の信頼情報を更新する |
