# パスワードの再設定

メールのリンクから新しいパスワードを設定する。

- URL：`/reset_password`（ID：`reset-password`）
- 分類：[認証](../../../reference/ui-pages/authentication/README.md) / [アカウント復旧](../../../reference/ui-pages/authentication/recovery/README.md)
- 入口：認可フロー、メールのリンクまたは直接アクセス
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/authentication/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 新しいパスワード
- リンクの有効性
- 変更の完了とログインへの入口

## 操作

| 操作 | 起点 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- | --- |
| reset | ready | 変更 | 変更に成功 | Authentication.ResetPasswordWithToken | 変更完了とログインの入口を表示する | このページ（success） | token、new_password |
| backAfterReset | success | ログインへ戻る | パスワードの変更後 | なし | ログインの入口を表示する | [ログイン](login.md) | なし |
| back | ready | ログインへ戻る | 常時 | なし | 移動先を表示する | [ログイン](login.md) | なし |
| failure | ready | 変更 | 期限切れ、使用済みまたは変更の拒否 | なし | 問題を表示し、必要なら再設定の依頼へ案内する | このページ（error） | 対象の識別子と操作の入力値 |
