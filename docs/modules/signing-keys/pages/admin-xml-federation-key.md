# XML フェデレーションの署名鍵

信頼先の更新を確認して共有 XML 署名鍵を切り替える。

- URL：`/admin/keys/xml-federation`（ID：`admin-xml-federation-key`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [鍵](../../../reference/ui-pages/admin/keys/README.md)
- 入口：署名鍵または Entra フェデレーション
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/signing-keys/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 現行、準備中と検証用の鍵
- Entra、WS-Federation と SAML の信頼先
- 証明書と手順のコピー
- 信頼先ごとと全体の更新確認
- 切り替え直前の再照合と準備の取消確認

## 操作

| 操作 | 起点 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- | --- |
| prepare | ready | 次の鍵を準備 | 常時 | SigningKeys.RotateTenantSigningKey | 準備した鍵と信頼先を再取得する | このページ（prepared） | 対象の識別子と操作の入力値 |
| activate | prepared | 切り替えを確認 | 全信頼先の更新確認があり再取得した内容が一致 | SigningKeys.RotateTenantSigningKey | 準備した鍵を署名に使い、表示を再取得する | このページ | 対象の識別子と操作の入力値 |
| cancel | prepared | 準備の取消を確認 | 常時 | SigningKeys.DisableTenantKey | 準備した鍵を無効にして再取得する | このページ | 対象の識別子と操作の入力値 |
| entra | ready | Microsoft Entra ID のアプリ | 常時 | なし | 移動先を表示する | [アプリケーション詳細](../../application/pages/admin-application-detail.md) | アプリ |
| domain | ready | 信頼先のドメインを開く | 常時 | なし | 移動先を表示する | [ドメインの詳細](../../ws-federation/pages/admin-entra-federation-domain.md) | ドメイン |
| back | ready | 署名鍵へ戻る | 常時 | なし | 移動先を表示する | [署名鍵](admin-keys.md) | なし |

## 固有の表示状態

| 状態 | 表示 |
| --- | --- |
| prepared | 次の鍵と各信頼先の更新確認を表示する。 |
