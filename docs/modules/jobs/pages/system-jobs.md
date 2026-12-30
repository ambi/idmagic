# システムのジョブ

テナントを横断する非同期処理を調べる。

- URL：`/system/jobs`（ID：`system-jobs`）
- 分類：[システムコンソール](../../../reference/ui-pages/system/README.md) / [ジョブ](../../../reference/ui-pages/system/jobs/README.md)
- 入口：システム管理メニュー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/jobs/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- テナント、種類、状態と期間の絞り込み
- 追加取得とジョブの詳細
- キャンセルの確認と必要な再認証

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| search | 検索・再取得・追加取得 | 常時 | Jobs.ListSystemJobs | 対象ジョブを更新する | このページ |
| detail | ジョブを選択 | 常時 | なし | 選択したジョブの内容を表示する | このページ |
| cancel | キャンセルを確認 | 停止可能なジョブ | Jobs.CancelSystemJob | 停止を要求し状態を更新する | このページ |
