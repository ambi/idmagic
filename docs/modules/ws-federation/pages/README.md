# WsFederation のページ

この文書は、WsFederation が主担当となるページの設計を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[WsFederation のモジュール設計](../README.md) / [UI 全体の索引](../../../design/application/pages/README.md)

## フェデレーション

| ページ | URL | 目的 |
| --- | --- | --- |
| [Microsoft Entra ID 連携](admin-entra-federation.md) | `/admin/federation/entra` | Microsoft 365 のサインインに使うドメインを管理する |
| [Entra ドメインを追加](admin-entra-federation-add.md) | `/admin/federation/entra/new` | ドメインの信頼を登録する |
| [ドメインの詳細](admin-entra-federation-domain.md) | `/admin/federation/entra/$domain` | 設定を適用し、確認ファイルを照合してサインインを確認する |
| [Entra ドメインを編集](admin-entra-federation-edit.md) | `/admin/federation/entra/$domain/edit` | ドメインの信頼設定を更新する |
