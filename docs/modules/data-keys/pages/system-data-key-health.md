# 暗号化鍵の稼働状態

全テナントの保存データの暗号化鍵の状態を確認する。

- URL：`/system/data-keys`（ID：`system-data-key-health`）
- 分類：[システムコンソール](../../../reference/ui-pages/system/README.md) / [鍵](../../../reference/ui-pages/system/keys/README.md)
- 入口：システム管理メニュー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/data-keys/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- テナント別の鍵の状態と更新状況
- 再取得と失敗の表示。変更操作はこのページに置かない

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| refresh | 再取得 | DataKeys.ListTenantDataKeyHealth | 暗号化鍵の状態を更新する | このページ |
