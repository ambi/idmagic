# ユーザーの CSV インポート

CSV をプレビューしてから確認を経て適用し、行ごとの結果を確認する。

- URL：`/admin/users/import`（ID：`admin-user-import`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [ユーザー管理](../../../reference/ui-pages/admin/users/README.md)
- 入口：管理コンソールのユーザー一覧または対象ユーザーの詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- テンプレートのダウンロード
- ファイル選択
- プレビュー
- 適用の確認ダイアログ
- 行と列ごとの結果と問題

## 操作

| 操作 | 起点 | 契機 | 条件 | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- |
| preview | ready | プレビュー | プレビューのジョブが完了 | 適用前の内容と行ごとの問題を表示する | このページ（preview） | CSV 内容 |
| confirm | preview | 取り込みを適用 | プレビューが完了 | 適用前の確認ダイアログを表示する | このページ（confirm） | プレビューのジョブ ID |
| cancelApply | confirm | キャンセル | 適用を取りやめる | 確認を閉じてプレビューへ戻る | このページ（preview） | 対象の識別子と操作の入力値 |
| apply | confirm | 取り込みの適用を確認 | 確認が成立し適用が完了 | 処理件数と失敗した行を表示する | このページ（success） | プレビューのジョブ ID |
| partial | confirm | 取り込みの適用を確認 | 一部の行の処理が失敗 | 成功と失敗を分けて表示する | このページ（partial） | 対象の識別子と操作の入力値 |
| back | ready | 一覧へ戻る | 常時 | 移動先を表示する | [ユーザー一覧](admin-users.md) | なし |

## 固有の表示状態

| 状態 | 表示 |
| --- | --- |
| preview | 取り込み前の内容と行ごとの問題を表示する。 |
| confirm | 取り込みの適用対象と影響を確認するダイアログを表示する。 |
