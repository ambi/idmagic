# ログイン履歴とセッション

本人のログイン履歴を確認し不要なセッションを失効させる。

- URL：`/account/activity`（ID：`account-activity`）
- 分類：[アカウントポータル](../../../reference/ui-pages/account/README.md) / [セキュリティ](../../../reference/ui-pages/account/security/README.md)
- 入口：アカウントポータル
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/authentication/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 現在と他のセッション、期限、端末情報
- ログインの日時、認証手段、結果

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| revoke | 対象のセッションを失効 | 再認証と失効が成功 | Authentication.RevokeMySession | 対象を一覧から除く。現在のセッションなら再ログインへ進む | このページ |
| revokeOthers | 他のセッションをすべて失効 | 再認証が成功 | Authentication.RevokeMyOtherSessions | 現在以外のセッションを一覧から除く | このページ |
