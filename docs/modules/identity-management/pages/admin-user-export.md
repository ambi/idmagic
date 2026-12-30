# ユーザーの CSV エクスポート

出力ジョブを開始し、完了した CSV を取得する。

- URL：`/admin/users/exports`（ID：`admin-user-export`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [ユーザー管理](../../../reference/ui-pages/admin/users/README.md)
- 入口：管理コンソールのユーザー一覧または対象ユーザーの詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 出力列の選択
- ジョブの状態と進捗
- 再取得、キャンセルと期限内のダウンロード

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| start | 出力を開始 | 常時 | IdManagement.StartUserCsvExport | 出力ジョブを一覧へ追加する | このページ |
| refresh | 再取得 | 常時 | IdManagement.ListUserExports | ジョブの状態と進捗を更新する | このページ |
| cancel | キャンセル | 停止可能なジョブ | IdManagement.CancelUserExport | ジョブの停止を要求する | このページ |
| download | ダウンロード | 完了し保持期限内 | IdManagement.DownloadUserExportFile | CSV を取得する | ダウンロード（external） |
| back | 一覧へ戻る | 常時 | なし | 移動先を表示する | [ユーザー一覧](admin-users.md) |
