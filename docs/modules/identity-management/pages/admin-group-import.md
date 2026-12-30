# グループの CSV インポート

CSV の内容を確認してグループを取り込む。

- URL：`/admin/groups/import`（ID：`admin-group-import`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [グループ管理](../../../reference/ui-pages/admin/groups/README.md)
- 入口：グループ一覧
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- テンプレート、ファイル選択とプレビュー
- 適用確認と行ごとの結果
- エラーのページ送りと部分失敗

## 操作

| 操作 | 起点 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| preview | ready | プレビュー | IdManagement.ImportAdminGroups、IdManagement.GetAdminGroupImport | 完了まで状態を取得して行ごとの問題を表示する | このページ（preview） |
| confirm | preview | 適用を確認 | なし | 確認ダイアログを表示する | このページ（confirm） |
| cancel | confirm | キャンセル | なし | プレビューへ戻る | このページ（preview） |
| apply | confirm | 確認して適用 | IdManagement.ApplyAdminGroupImport、IdManagement.GetAdminGroupImport | 適用結果と失敗した行を表示する | このページ（success） |
| back | ready | 戻る | なし | 移動先を表示する | [グループ一覧](admin-groups.md) |

## 固有の表示状態

| 状態 | 表示 |
| --- | --- |
| preview | 取り込み前の内容と行ごとの問題を表示する。 |
| confirm | 取り込みの適用対象と影響を確認するダイアログを表示する。 |
