# SAML IdP プロファイルの編集

プロファイルの名前を変更する。

- URL：`/admin/settings/saml-idp-profiles/$profileId/edit`（ID：`admin-saml-idp-profile-edit`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [フェデレーション](../../../reference/ui-pages/admin/federation/README.md)
- 入口：プロファイル詳細
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/saml/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 現在の表示名
- 保存とキャンセル

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| save | 保存 | 更新が成功 | Saml.UpdateSamlIdentityProviderProfile | 詳細へ戻る | [SAML IdP プロファイルの詳細](admin-saml-idp-profile-detail.md) |
| cancel | キャンセル | 常時 | なし | 移動先を表示する | [SAML IdP プロファイルの詳細](admin-saml-idp-profile-detail.md) |
