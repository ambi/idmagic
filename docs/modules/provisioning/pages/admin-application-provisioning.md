# アプリケーションのプロビジョニング

接続先の同期設定、状態と処理タスクを管理する。

- URL：`/admin/applications/$applicationId/provisioning`（ID：`admin-application-provisioning`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [プロビジョニング](../../../reference/ui-pages/admin/provisioning/README.md)
- 入口：アプリケーション詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/provisioning/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 未接続時の登録
- 接続設定、資格情報と属性対応
- 接続テスト、停止状態からの再開
- 個別実行と全件再同期
- 状態によるタスク一覧、詳細と再試行
- 接続解除の確認

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| save | 接続または設定を保存 | Provisioning.RegisterProvisioningConnection、Provisioning.UpdateProvisioningConnection | 接続状態と設定を更新する | このページ |
| test | 接続をテストまたは再開 | Provisioning.TestProvisioningConnection、Provisioning.ResumeProvisioningConnection | テスト結果または接続の状態を表示する | このページ |
| run | 個別実行または全件再同期 | Provisioning.ProvisionOnDemand、Provisioning.StartFullResync | 実行結果と開始したジョブを表示する | このページ |
| tasks | タスクを取得または再試行 | Provisioning.ListProvisioningTasks、Provisioning.GetProvisioningTask、Provisioning.RetryProvisioningTask | 対象タスクの詳細と状態を更新する | このページ |
| disconnect | 接続解除を確認 | Provisioning.DeleteProvisioningConnection | 接続情報を削除して未接続の表示に戻す | このページ |
| back | 戻る | なし | 移動先を表示する | [アプリケーション詳細](../../application/pages/admin-application-detail.md) |
