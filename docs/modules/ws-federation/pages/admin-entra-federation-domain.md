# ドメインの詳細

設定を適用し、確認ファイルを照合してサインインを確認する。

- URL：`/admin/applications/$applicationId/entra/$domain`（ID：`admin-entra-federation-domain`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [フェデレーション](../../../reference/ui-pages/admin/federation/README.md)
- 入口：Microsoft Entra ID のアプリの詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/ws-federation/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- アプリに割り当てがないときの警告
- 連携の状態と次の操作
- 適用用と確認専用のスクリプトのコピー
- 確認ファイルの取り込み
- 解除時の切り戻しと影響の確認

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| record | 観測結果を記録 | 常時 | WsFederation.RecordEntraFederationObservation | 信頼情報の照合結果を更新する | このページ |
| edit | 編集 | 常時 | なし | 移動先を表示する | [Entra ドメインの編集](admin-entra-federation-edit.md) |
| remove | 登録解除を確認 | 解除が成功 | WsFederation.RemoveEntraFederationDomain | アプリの詳細へ戻る | [アプリケーション詳細](../../application/pages/admin-application-detail.md) |
| keys | 署名鍵を管理 | 常時 | なし | 移動先を表示する | [XML フェデレーションの署名鍵](../../signing-keys/pages/admin-xml-federation-key.md) |
| back | Microsoft Entra ID のアプリへ戻る | 常時 | なし | 移動先を表示する | [アプリケーション詳細](../../application/pages/admin-application-detail.md) |
