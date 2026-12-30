# SAML IdP プロファイルの追加

名前と共有方式を指定してプロファイルを作る。

- URL：`/admin/settings/saml-idp-profiles/new`（ID：`admin-saml-idp-profile-create`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [フェデレーション](../../../reference/ui-pages/admin/federation/README.md)
- 入口：プロファイル一覧
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/saml/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- 表示名と共有・専用の方式
- 作成とキャンセル

## 操作

| 操作 | 契機 | 条件 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- | --- |
| save | 追加 | 登録が成功 | Saml.CreateSamlIdentityProviderProfile | 作成した詳細へ進む | [SAML IdP プロファイルの詳細](admin-saml-idp-profile-detail.md) |
| cancel | キャンセル | 常時 | なし | 移動先を表示する | [SAML IdP プロファイル](admin-saml-idp-profiles.md) |
