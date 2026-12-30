# 署名鍵の稼働状態

全テナントの署名鍵の状態を確認する。

- URL：`/system/keys`（ID：`system-key-health`）
- 分類：[システムコンソール](../../../reference/ui-pages/system/README.md) / [鍵](../../../reference/ui-pages/system/keys/README.md)
- 入口：システム管理メニュー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/signing-keys/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- テナント別の有効鍵と更新状態
- 再取得と失敗の表示

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| refresh | 再取得 | SigningKeys.ListTenantKeyHealth | テナントごとの署名鍵の状態を更新する | このページ |
