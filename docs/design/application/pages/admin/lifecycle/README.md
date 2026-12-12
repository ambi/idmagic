# ライフサイクル

この文書は、ライフサイクルのページ一覧を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[UI ページ](../../README.md) / [管理コンソール](../README.md)

## ページ一覧

| ページ | URL | 目的 |
| --- | --- | --- |
| [ライフサイクルワークフロー](../../../../../modules/identity-governance/pages/admin-lifecycle-workflows.md) | `/admin/lifecycle-workflows` | 状態変化に応じた自動処理と実行結果を管理する |
| [ワークフローの追加](../../../../../modules/identity-governance/pages/admin-lifecycle-workflow-create.md) | `/admin/lifecycle-workflows/new` | 開始条件と順序付きの処理を定義する |
| [ワークフローの編集](../../../../../modules/identity-governance/pages/admin-lifecycle-workflow-edit.md) | `/admin/lifecycle-workflows/$workflowId/edit` | リビジョンを確認して処理の定義を変更する |
| [アクセスの見直し](../../../../../modules/identity-governance/pages/admin-access-reviews.md) | `/admin/access-reviews` | 見直し計画の一覧と次回の開始を確認する |
| [見直し計画の追加](../../../../../modules/identity-governance/pages/admin-access-review-create.md) | `/admin/access-reviews/new` | 何を、誰が、いつ見直し、未回答のときにどうするかを順に指定する |
| [見直し計画の編集](../../../../../modules/identity-governance/pages/admin-access-review-edit.md) | `/admin/access-reviews/$planId/edit` | 次回以降の見直しの条件を変更する |
| [見直し計画の詳細と結果](../../../../../modules/identity-governance/pages/admin-access-review-detail.md) | `/admin/access-reviews/$planId` | 計画の設定と、回ごとの進み具合と適用の結果を確認する |
