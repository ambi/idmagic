# 本人の API トークン

本人が発行したトークンと権限を確認する。

- URL：`/account/api-tokens`（ID：`account-api-tokens`）
- 分類：[アカウントポータル](../../../reference/ui-pages/account/README.md) / [API トークン](../../../reference/ui-pages/account/api-tokens/README.md)
- 入口：本人のポータル
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/api-tokens/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 説明、スコープ、有効期限と失効状態
- 発行の入口と失効の確認

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| refresh | 再取得 | ApiTokens.ListPersonalApiTokens | 本人のトークンを更新する | このページ |
| create | 発行 | なし | 移動先を表示する | [本人の API トークンの発行](account-api-token-create.md) |
| revoke | 失効を確認 | ApiTokens.RevokePersonalApiToken | 対象を失効として表示する | このページ |
