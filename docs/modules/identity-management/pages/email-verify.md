# メールアドレスの確認

メールに含まれるトークンで変更を確認する。

- URL：`/account/email/verify`（ID：`email-verify`）
- 分類：[認証](../../../reference/ui-pages/authentication/README.md) / [プロフィール](../../../reference/ui-pages/authentication/profile/README.md)
- 入口：確認メールのリンク
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/identity-management/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 確認の実行ボタン
- 確認成功、無効・期限切れなどの結果

## 操作

| 操作 | 契機 | 条件 | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| confirm | メールアドレスを確認 | トークンが有効で確認成功 | 確認完了を表示する | このページ（success） |
| failure | 確認 | トークンがない、期限切れ、使用済みまたは拒否 | 確認できない理由を表示する | このページ（error） |
