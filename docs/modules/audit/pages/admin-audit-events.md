# 監査イベント

テナントの操作と関係者を検索して確認する。

- URL：`/admin/audit_events`（ID：`admin-audit-events`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [監査](../../../reference/ui-pages/admin/audit/README.md)
- 入口：管理メニュー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/audit/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 日時、種類、結果、主体と対象による検索。条件は URL に保持
- イベントの詳細と関係者からの再検索
- 結果のページ送り
- 出力ジョブの開始、再取得、停止とダウンロード
- IP のデータの提供元

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| search | 検索・再取得・ページ送り | 常時 | Audit.ListAdminAuditEvents、Authentication.ListIPDataSources | 条件に合う監査イベントを表示する | このページ |
| detail | 詳細または関係者を選択 | 常時 | なし | イベント詳細またはその関係者を含む検索結果を表示する | このページ |
| exportCsv | 出力を開始・再取得・キャンセル | 常時 | Audit.StartAdminAuditExport、Audit.ListAdminAuditExports、Audit.CancelAdminAuditExport | 検索条件に対応する出力ジョブを更新する | このページ |
| download | 出力を取得 | 出力が完了し期限内 | Audit.DownloadAdminAuditExport | 監査イベントのファイルを取得する | ダウンロード（external） |
