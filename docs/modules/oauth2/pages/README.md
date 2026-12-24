# OAuth2 のページ

この文書は、OAuth2 が主担当となるページの設計を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[OAuth2 のモジュール設計](../README.md) / [UI 全体の索引](../../../reference/ui-pages/README.md)

## 同意と承認

| ページ | URL | 目的 |
| --- | --- | --- |
| [同意と委任](admin-consents.md) | `/admin/consents` | 利用者の同意を確認して取り消し、Agent への委任を確認する |
| [アプリケーションへの同意](consent.md) | `/consent` | 開示する情報と認可詳細を確認して許可または拒否する |
| [デバイスの認可](device.md) | `/device` | デバイスのコードを指定して認可を許可または拒否する |
| [本人の同意と Agent への委任](account-applications.md) | `/account/applications` | アプリケーションへの同意を取り消し、Agent の委任を管理する |
| [本人宛ての承認依頼](account-approvals.md) | `/account/approvals` | Agent の実行や認可の依頼を確認して承認または拒否する |

## 認可

| ページ | URL | 目的 |
| --- | --- | --- |
| [Cross App Access](admin-cross-app-access.md) | `/admin/cross-app-access` | Cross App Access の発行と受け入れの許可を管理する |
| [発行の許可の追加](admin-cross-app-access-new-issue.md) | `/admin/cross-app-access/new-issue` | 対象アプリと発行できる範囲を登録する |
| [受け入れの許可の追加](admin-cross-app-access-new-redeem.md) | `/admin/cross-app-access/new-redeem` | 受け入れる発行者と利用範囲を登録する |

## Agent 管理

| ページ | URL | 目的 |
| --- | --- | --- |
| [MCP サーバー](admin-mcp-resource-servers.md) | `/admin/mcp-resource-servers` | AI アプリが使う MCP サーバーを管理する |
| [MCP サーバーの登録](admin-mcp-resource-server-create.md) | `/admin/mcp-resource-servers/new` | 名前と URL だけで MCP サーバーを登録する |
| [MCP サーバーの編集](admin-mcp-resource-server-edit.md) | `/admin/mcp-resource-servers/$resourceServerId/edit` | MCP サーバーの名前と状態を更新する |
| [MCP サーバーの利用者と AI アプリ](admin-mcp-resource-server-detail.md) | `/admin/mcp-resource-servers/$resourceServerId` | 社員の AI アプリから MCP サーバーを使うための許可を一か所で終える |
| [中継する MCP サーバー](gateway-servers.md) | `/gateway/servers` | IdMagic の Gateway が中継する MCP サーバーを管理する |
| [中継する MCP サーバーの追加](gateway-server-create.md) | `/gateway/servers/new` | 中継、ツールの規則と外部サービスを一度の保存で登録する |
| [中継する MCP サーバーの設定](gateway-server-detail.md) | `/gateway/servers/$serverId` | 使い始めるまでの手順を確かめ、中継の設定を変える |
| [集約](gateway-aggregations.md) | `/gateway/aggregations` | 中継する複数の MCP サーバーをまとめた公開 URL を管理する |
| [集約の追加](gateway-aggregation-create.md) | `/gateway/aggregations/new` | まとめる MCP サーバーとツールを選んで公開する |
| [集約の設定](gateway-aggregation-detail.md) | `/gateway/aggregations/$serverId` | 使い始めるまでの手順を確かめ、集約の内容を変える |
| [自分で運用するゲートウェイ](gateway-self-hosted.md) | `/gateway/self-hosted` | 管理者が配置して動かす IdMagic の Gateway を管理する |
| [自分で運用するゲートウェイの登録](gateway-self-hosted-create.md) | `/gateway/self-hosted/new` | 名前だけでゲートウェイを登録し、資格情報を得る |
| [自分で運用するゲートウェイの設定](gateway-self-hosted-detail.md) | `/gateway/self-hosted/$gatewayId` | 守る MCP サーバーを決め、配置に使う設定の例を得る |
