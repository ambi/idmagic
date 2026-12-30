# システム監査イベント

テナントを横断した操作と結果を調べる。

- URL：`/system/audit-events`（ID：`system-audit-events`）
- 分類：[システムコンソール](../../../reference/ui-pages/system/README.md) / [監査](../../../reference/ui-pages/system/audit/README.md)
- 入口：システム管理メニュー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/audit/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- テナント、日時、種類と関係者による検索
- イベントの詳細、ページ送りと関係者からの再検索
- 出力ジョブの開始、再取得、停止とダウンロード
- 必要な認証保証への再認証
- IP のデータの提供元

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| search | 検索・再取得・ページ送り | 常時 | Audit.ListSystemAuditEvents、Authentication.ListIPDataSources | 条件に合うシステム監査イベントを表示する | このページ |
| detail | 詳細または関係者を選択 | 常時 | なし | 詳細または関係者で絞り込んだ結果を表示する | このページ |
| exportCsv | 出力を開始・再取得・キャンセル | 常時 | Audit.StartSystemAuditExport、Audit.ListSystemAuditExports、Audit.CancelSystemAuditExport | 出力ジョブを更新する | このページ |
| download | 出力を取得 | 出力が完了し期限内 | Audit.DownloadSystemAuditExport | 監査ファイルを取得する | ダウンロード（external） |
