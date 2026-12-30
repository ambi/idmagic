# 本人のメールアドレス

現在の確認状態を確認し、新しいアドレスの確認を依頼する。

- URL：`/account/emails`（ID：`account-emails`）
- 分類：[アカウントポータル](../../../reference/ui-pages/account/README.md) / [プロフィール](../../../reference/ui-pages/account/profile/README.md)
- 入口：本人のポータル
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 現在のメールと確認状態
- 新しいメールアドレス。確認リンクの完了前は現在のアドレスを変えない
- 確認通知の送信結果

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| send | 確認メールを送信 | 依頼の受け付け成功 | IdManagement.RequestEmailChange | 送信結果を表示し、確認リンクをメールへ届ける | 通知メール（external） |
| failure | 送信 | 入力の拒否または送信失敗 | なし | 入力の近くに問題を表示する | このページ（error） |
