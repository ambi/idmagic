# SAML IdP プロファイルの詳細

識別子、接続先と利用状態を確認する。

- URL：`/admin/settings/saml-idp-profiles/$profileId`（ID：`admin-saml-idp-profile-detail`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [フェデレーション](../../../reference/ui-pages/admin/federation/README.md)
- 入口：プロファイル一覧
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/saml/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- メタデータ、証明書と利用アプリ
- 編集と削除の確認

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| edit | 編集 | 常時 | なし | 移動先を表示する | [SAML IdP プロファイルの編集](admin-saml-idp-profile-edit.md) |
| delete | 削除を確認 | 削除が成功 | Saml.DeleteSamlIdentityProviderProfile | 一覧へ戻る | [SAML IdP プロファイル](admin-saml-idp-profiles.md) |
| back | 戻る | 常時 | なし | 移動先を表示する | [SAML IdP プロファイル](admin-saml-idp-profiles.md) |
