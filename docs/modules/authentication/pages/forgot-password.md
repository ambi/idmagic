# パスワード再設定の依頼

登録したメールアドレスへ再設定の案内を依頼する。

- URL：`/forgot_password`（ID：`forgot-password`）
- 分類：[認証](../../../reference/ui-pages/authentication/README.md) / [アカウント復旧](../../../reference/ui-pages/authentication/recovery/README.md)
- 入口：認可フロー、メールのリンクまたは直接アクセス
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/authentication/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- メールアドレス
- 送信後の案内
- ログインへの戻り先

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- |
| send | 案内を送信 | 送信要求を受理 | Authentication.RequestPasswordReset | 対象の存在を明かさず案内を表示する | 通知メール（external） | 再設定リンク |
| back | ログインへ戻る | 常時 | なし | 移動先を表示する | [ログイン](login.md) | なし |
| failure | 案内を送信 | 要求を受理できない | なし | 入力を残して問題を表示する | このページ（error） | 対象の識別子と操作の入力値 |
