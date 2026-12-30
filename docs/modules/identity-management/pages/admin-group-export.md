# グループの CSV エクスポート

グループ情報を CSV で取得する。

- URL：`/admin/groups/exports`（ID：`admin-group-export`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [グループ管理](../../../reference/ui-pages/admin/groups/README.md)
- 入口：グループ一覧
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 出力列の選択
- ジョブの状態、キャンセルと期限内の取得

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| start | 出力を開始または再取得 | 常時 | IdManagement.StartGroupCsvExport、IdManagement.ListGroupExports | ジョブの状態と進捗を表示する | このページ |
| cancel | キャンセル | 常時 | IdManagement.CancelGroupExport | 停止可能なジョブの停止を要求する | このページ |
| download | ダウンロード | 完了し保持期限内 | IdManagement.DownloadGroupExportFile | CSV を取得する | ダウンロード（external） |
| back | 戻る | 常時 | なし | 移動先を表示する | [グループ一覧](admin-groups.md) |
