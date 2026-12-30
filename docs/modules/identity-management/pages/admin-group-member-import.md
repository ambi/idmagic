# グループメンバーの CSV インポート

指定グループの所属を CSV で追加または除外する。

- URL：`/admin/groups/$groupId/members/import`（ID：`admin-group-member-import`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [グループ管理](../../../reference/ui-pages/admin/groups/README.md)
- 入口：グループ詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 所属の有無を指定する CSV とテンプレート
- プレビュー、確認、行ごとの適用結果と部分失敗

## 操作

| 操作 | 起点 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| preview | ready | プレビュー | IdManagement.ImportAdminGroupMembers、IdManagement.GetAdminGroupMemberImport | 行ごとの所属変更を表示する | このページ（preview） |
| confirm | preview | 適用を確認 | なし | 確認ダイアログを表示する | このページ（confirm） |
| cancel | confirm | キャンセル | なし | プレビューへ戻る | このページ（preview） |
| apply | confirm | 確認して適用 | IdManagement.ApplyAdminGroupMemberImport、IdManagement.GetAdminGroupMemberImport | 所属変更の結果と失敗した行を表示する | このページ（success） |
| back | ready | 戻る | なし | 移動先を表示する | [グループ詳細](admin-group-detail.md) |

## 固有の表示状態

| 状態 | 表示 |
| --- | --- |
| preview | 取り込み前の内容と行ごとの問題を表示する。 |
| confirm | 取り込みの適用対象と影響を確認するダイアログを表示する。 |
