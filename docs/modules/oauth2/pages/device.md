# デバイスの認可

デバイスのコードを指定して認可を許可または拒否する。

- URL：`/device`（ID：`device`）
- 分類：[認証](../../../reference/ui-pages/authentication/README.md) / [同意と承認](../../../reference/ui-pages/authentication/consent/README.md)
- 入口：デバイスが提示する確認用 URL
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/oauth2/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- ユーザーコードの入力。URL の user_code があれば事前に入力する
- 許可と拒否
- 認証切れとコードの問題

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| decide | 許可・拒否 | 判断の記録成功 | OAuth2.SubmitBrowserDevice | 承認または拒否の完了を表示する | [認証と承認の結果](../../frontend/pages/status.md) |
| expired | 送信 | authentication_required | なし | 認証が必要なことを案内する | [認証と承認の結果](../../frontend/pages/status.md) |
| failure | 送信 | コードまたは通信の問題 | なし | コードを保持して問題を表示する | このページ（error） |
