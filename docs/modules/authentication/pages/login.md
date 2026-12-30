# ログイン

資格情報または既存の認証手段で認証を開始する。

- URL：`/login`（ID：`login`）
- 分類：[認証](../../../reference/ui-pages/authentication/README.md) / [サインイン](../../../reference/ui-pages/authentication/sign-in/README.md)
- 入口：認可フロー、メールのリンクまたは直接アクセス
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/authentication/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- ユーザー名とパスワード
- Windows 統合認証の入口
- 外部 IdP の入口
- パスワード再設定の入口

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- |
| signIn | ログイン | 第二要素が必要 | Authentication.SubmitBrowserLogin | 第二要素の選択と入力を表示する | [二要素認証](totp.md) | 認可トランザクション、return_to |
| complete | ログイン | 認証が成立し追加の対話が不要 | Authentication.SubmitBrowserLogin | 認可の結果を返す | 呼び出し元アプリケーション（external） | 認可コードと state |
| federate | 外部 IdP を選択 | 常時 | なし | 選択した IdP の認証へ進む | 外部 IdP（external） | IdP の識別子、return_to |
| reset | パスワードを忘れた | 常時 | なし | 移動先を表示する | [パスワード再設定の依頼](forgot-password.md) | なし |
| failure | ログイン | 認証の失敗 | なし | 失敗を表示して入力を保持する | このページ（error） | 対象の識別子と操作の入力値 |
