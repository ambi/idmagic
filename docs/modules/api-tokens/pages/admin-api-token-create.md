# API アクセストークンの発行

用途と権限を指定してトークンを発行する。

- URL：`/admin/api-tokens/new`（ID：`admin-api-token-create`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [API トークン](../../../reference/ui-pages/admin/api-tokens/README.md)
- 入口：API アクセストークン一覧
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/api-tokens/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 説明、スコープと有効日数
- 発行したトークンの一度だけの表示とコピー

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| issue | 発行 | ApiTokens.IssueApiToken | 生成したトークンを表示する | このページ（success） |
| back | キャンセルまたは一覧へ | なし | 移動先を表示する | [API アクセストークン](admin-api-tokens.md) |
