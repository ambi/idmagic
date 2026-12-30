# 署名鍵

テナントの JWT 署名鍵と更新を管理する。

- URL：`/admin/keys`（ID：`admin-keys`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [鍵](../../../reference/ui-pages/admin/keys/README.md)
- 入口：管理メニュー
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/signing-keys/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 公開鍵、状態と有効期間
- 選択した鍵の詳細
- ローテーションと無効化の確認
- XML 署名鍵への入口

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| rotate | 再取得またはローテーションを確認 | SigningKeys.ListAdminKeys、SigningKeys.RotateTenantSigningKey | 現在の鍵と新しい鍵を表示する | このページ |
| disable | 無効化を確認 | SigningKeys.DisableTenantKey | 鍵の状態を更新する | このページ |
| xml | XML 署名鍵へ | なし | 移動先を表示する | [XML フェデレーションの署名鍵](admin-xml-federation-key.md) |
