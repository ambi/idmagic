# IdGovernance

## 責務と境界

アイデンティティガバナンス（IGA）のポリシーとオーケストレーションを扱う。
JML を自動化する `LifecycleWorkflow` の定義、トリガーの評価、`WorkflowRun` の実行がここに属する。
アクセスの見直しでは、計画、各回の対象と担当者、判断、期限後の適用結果を保存する。

主体の状態は [IdManagement](../identity-management/README.md)、割り当ては [Application](../application/README.md) が管理する。
[Jobs](../jobs/README.md) が WorkflowRun の実行を再試行する。

このモジュールは、User の変更を契機にワークフローを評価し、記録の正を持つモジュールの状態を冪等に変える。
見直しの対象は各回の開始時に固定し、失効は状態の所有者の公開操作へ依頼する。
Group と Agent は IdManagement のモデルを使い、Application の割り当ては Application のモデルを使う。
それらの検証、監査、通知と失効は所有者に残し、このモジュールは変更後の状態を直接保存しない。

## 機能一覧

| 機能 | 内容 |
| --- | --- |
| [アクセスの見直し](features/access-review.md) | 一回または周期的な計画、確認担当者の回答、期限後の失効と結果の確認 |
| [ライフサイクルワークフローの定義](features/lifecycle-workflow.md) | 作成、編集、有効化と無効化、削除、取得、プレビュー |
| [ワークフローの実行](features/workflow-run.md) | User の変更による実行の捕捉、Job の関連付け、ステップの実行と再試行 |

## 文書

| 設計領域 | 文書 | 内容 |
| --- | --- | --- |
| アプリケーション設計 | [IdGovernance のページ](pages/README.md#ライフサイクル) | ライフサイクルワークフローとアクセスレビューを操作するページの表示内容、状態と操作 |
| データ設計 | [IdGovernance のデータ](data.md#集約) | Aggregate とその関係。テーブルの定義はスキーマファイルが扱う |
| 信頼性設計 | [ワークフローの実行の設計](features/workflow-run.md#信頼性) | Job の投入の失敗と再試行の扱いはワークフローの実行の設計が扱う |

| 文書 | 内容 |
| --- | --- |
| [IdGovernance の用語集](glossary.md) | このモジュールでの語義 |
| [設計判断](decisions.md) | 代替案を比べた重要な判断 |
| [リスク](risks.md) | 既知の欠陥、技術的負債、受容したリスク |
