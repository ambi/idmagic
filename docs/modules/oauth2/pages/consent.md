# アプリケーションへの同意

開示する情報と認可詳細を確認して許可または拒否する。

- URL：`/consent`（ID：`consent`）
- 分類：[認証](../../../reference/ui-pages/authentication/README.md) / [同意と承認](../../../reference/ui-pages/authentication/consent/README.md)
- 入口：認可トランザクション
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/oauth2/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 要求元アプリケーション
- スコープごとの説明
- 認可詳細
- 同意が有効な期間
- 許可と拒否

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| decide | 許可・拒否 | 判断の記録成功 | OAuth2.SubmitBrowserConsent | 認可トランザクションの結果を呼び出し元へ返す | 呼び出し元アプリケーション（external） |
| failure | 送信 | 拒否または通信失敗 | なし | 判断が完了していないことを表示し再試行できる | このページ（error） |
