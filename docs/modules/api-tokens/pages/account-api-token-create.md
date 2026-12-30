# 本人の API トークンの発行

許可された権限の範囲でトークンを発行する。

- URL：`/account/api-tokens/new`（ID：`account-api-token-create`）
- 分類：[アカウントポータル](../../../reference/ui-pages/account/README.md) / [API トークン](../../../reference/ui-pages/account/api-tokens/README.md)
- 入口：本人の API トークン一覧
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/api-tokens/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 説明、スコープと有効日数
- 必要な再認証
- 発行したトークンの一度だけの表示とコピー

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| issue | 発行 | 必要な再認証と発行が成功 | ApiTokens.IssuePersonalApiToken | 生成したトークンを表示する | このページ（success） |
| back | キャンセルまたは一覧へ | 常時 | なし | 移動先を表示する | [本人の API トークン](account-api-tokens.md) |
