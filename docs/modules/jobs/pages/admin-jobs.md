# 非同期ジョブ

非同期処理の進捗と失敗を調べ、停止を要求する。

- URL：`/admin/jobs`（ID：`admin-jobs`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [ジョブ](../../../reference/ui-pages/admin/jobs/README.md)
- 入口：管理メニュー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/jobs/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 種類、状態と期間による絞り込み
- 追加取得と選択したジョブの詳細
- 進捗、失敗とキャンセルの確認

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| search | 検索・再取得・追加取得 | 常時 | Jobs.ListJobs | 対象ジョブと進捗を表示する | このページ |
| detail | ジョブを選択 | 常時 | なし | 選択したジョブの内容を表示する | このページ |
| cancel | キャンセルを確認 | 停止可能なジョブ | Jobs.CancelJob | 停止を要求し状態を更新する | このページ |
