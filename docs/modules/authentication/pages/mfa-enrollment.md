# 認可フロー内の MFA 登録

ログインを継続する前に TOTP を登録する。

- URL：`/mfa-enrollment`（ID：`mfa-enrollment`）
- 分類：[認証](../../../reference/ui-pages/authentication/README.md) / [サインイン](../../../reference/ui-pages/authentication/sign-in/README.md)
- 入口：MFA 登録を要求する認可フロー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/authentication/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 登録用 QR と設定キー
- 確認コード
- 登録結果

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| start | 登録を開始 | 開始要求が成功 | Authentication.StartBrowserMfaEnrollment | QR と設定キーを表示する | このページ |
| confirm | 登録を完了 | コードの確認成功 | Authentication.ConfirmBrowserMfaEnrollment | 認可トランザクションの次の表示へ進む | 呼び出し元アプリケーション（external） |
| failure | 確認 | コードや登録要求の拒否 | なし | 登録せずエラーを表示する | このページ（error） |
