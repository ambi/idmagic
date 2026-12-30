# SAML IdP プロファイル

共有または専用の IdP 識別子を管理する。

- URL：`/admin/settings/saml-idp-profiles`（ID：`admin-saml-idp-profiles`）
- 分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [フェデレーション](../../../reference/ui-pages/admin/federation/README.md)
- 入口：テナント設定の接続情報
- 生成元：[pages.tsp](../../../../spec/idmagic/modules/saml/pages.tsp)（`mise run generate-ui-pages` で生成する。手で編集しない）

## 表示内容

- プロファイルと利用するアプリ
- 再取得、作成と詳細

## 操作

| 操作 | 契機 | API | 結果 | 到達先 |
| --- | --- | --- | --- | --- |
| refresh | 再取得 | Saml.ListSamlIdentityProviderProfiles | プロファイルの一覧を更新する | このページ |
| create | 追加 | なし | 移動先を表示する | [SAML IdP プロファイルの追加](admin-saml-idp-profile-create.md) |
| detail | 詳細 | なし | 移動先を表示する | [SAML IdP プロファイルの詳細](admin-saml-idp-profile-detail.md) |
| back | 戻る | なし | 移動先を表示する | [テナント設定](../../tenancy/pages/admin-settings.md) |
