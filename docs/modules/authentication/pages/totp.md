# 二要素認証

利用可能な認証手段で第二要素を確認する。

- URL：`/totp`（ID：`totp`）
- 分類：[認証](../../../reference/ui-pages/authentication/README.md) / [サインイン](../../../reference/ui-pages/authentication/sign-in/README.md)
- 入口：認可フロー、メールのリンクまたは直接アクセス
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/authentication/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- TOTP、パスキーと回復コードの切り替え
- 認証コードの入力
- デバイスを記憶する選択

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- |
| verify | 認証 | 第二要素が成立し認可が完了 | Authentication.SubmitBrowserTotp、Authentication.SubmitBrowserRecoveryCode、Authentication.SubmitBrowserWebAuthn | 認可の結果を返す | 呼び出し元アプリケーション（external） | 認可トランザクション |
| failure | 認証 | コードまたはパスキーの確認に失敗 | なし | 選択した手段と問題を表示する | このページ（error） | 対象の識別子と操作の入力値 |
