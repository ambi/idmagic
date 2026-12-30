# API アクセストークン

管理用トークンの範囲、有効期限と失効状態を確認する。

- URL：`/admin/api-tokens`（ID：`admin-api-tokens`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [API トークン](../../../reference/ui-pages/admin/api-tokens/README.md)
- 入口：管理メニュー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/api-tokens/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 説明、スコープ、期限と利用状態
- 発行への入口と失効の確認

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| refresh | 再取得 | ApiTokens.ListApiTokens | 現在のトークン一覧を表示する | このページ |
| create | 発行 | なし | 移動先を表示する | [API アクセストークンの発行](admin-api-token-create.md) |
| revoke | 失効を確認 | ApiTokens.RevokeApiToken | 対象トークンを失効として表示する | このページ |
