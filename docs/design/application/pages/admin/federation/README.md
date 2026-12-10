# フェデレーション

この文書は、フェデレーションのページ一覧を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[UI ページ](../../README.md) / [管理コンソール](../README.md)

## ページ一覧

| ページ | URL | 目的 |
| --- | --- | --- |
| [外部 IdP の一覧](../../../../../modules/authentication/pages/admin-identity-providers.md) | `/admin/identity-providers` | 外部認証の接続状態と設定を管理する |
| [外部 IdP の詳細](../../../../../modules/authentication/pages/admin-identity-provider-detail.md) | `/admin/identity-providers/$id` | 認証先の接続、マッピングと状態を確認する |
| [外部 IdP の登録](../../../../../modules/authentication/pages/admin-identity-provider-create.md) | `/admin/identity-providers/new` | 接続方式、認証先と属性マッピングを登録する |
| [外部 IdP の編集](../../../../../modules/authentication/pages/admin-identity-provider-edit.md) | `/admin/identity-providers/$id/edit` | 接続と属性マッピングを変更し試す |
| [SAML IdP プロファイル](../../../../../modules/saml/pages/admin-saml-idp-profiles.md) | `/admin/settings/saml-idp-profiles` | 共有または専用の IdP 識別子を管理する |
| [SAML IdP プロファイルの追加](../../../../../modules/saml/pages/admin-saml-idp-profile-create.md) | `/admin/settings/saml-idp-profiles/new` | 名前と共有方式を指定してプロファイルを作る |
| [SAML IdP プロファイルの詳細](../../../../../modules/saml/pages/admin-saml-idp-profile-detail.md) | `/admin/settings/saml-idp-profiles/$profileId` | 識別子、接続先と利用状態を確認する |
| [SAML IdP プロファイルの編集](../../../../../modules/saml/pages/admin-saml-idp-profile-edit.md) | `/admin/settings/saml-idp-profiles/$profileId/edit` | プロファイルの名前を変更する |
| [Microsoft Entra ID の登録](../../../../../modules/ws-federation/pages/admin-entra-id-register.md) | `/admin/applications/entra-id/new` | Entra のテナントに対応する Microsoft Entra ID のアプリを登録する |
| [Entra ドメインの追加](../../../../../modules/ws-federation/pages/admin-entra-federation-add.md) | `/admin/applications/$applicationId/entra/new` | ドメインの信頼を登録する |
| [ドメインの詳細](../../../../../modules/ws-federation/pages/admin-entra-federation-domain.md) | `/admin/applications/$applicationId/entra/$domain` | 設定を適用し、確認ファイルを照合してサインインを確認する |
| [Entra ドメインの編集](../../../../../modules/ws-federation/pages/admin-entra-federation-edit.md) | `/admin/applications/$applicationId/entra/$domain/edit` | ドメインの信頼設定を更新する |
