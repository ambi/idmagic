# 認可フロー内のパスワードの変更

ログインを継続する前にパスワードを変更する。

- URL：`/change_password`（ID：`required-password-change`）
- 分類：[認証](../../../reference/ui-pages/authentication/README.md) / [サインイン](../../../reference/ui-pages/authentication/sign-in/README.md)
- 入口：必須操作 update_password を持つ利用者のログイン
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/authentication/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 現在と新しいパスワード
- パスワードの表示切り替え
- ポリシー違反

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| save | 変更して続ける | 更新が成功 | Authentication.ChangeRequiredPassword | 中断した認可か元の画面へ進む | 呼び出し元アプリケーション（external） |
| failure | 変更して続ける | 現在のパスワードが違う、ポリシー違反または更新失敗 | なし | 変更せず理由を表示する | このページ（error） |
| forgot | 現在のパスワードがわからない | 常時 | なし | 移動先を表示する | [パスワード再設定の依頼](forgot-password.md) |
