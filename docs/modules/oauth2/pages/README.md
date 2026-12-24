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
| [MCP リソースサーバー](admin-mcp-resource-servers.md) | `/admin/mcp-resource-servers` | AI アプリが使う MCP の接続先と、ツール以外の操作の規則を管理する |
| [MCP リソースサーバーの登録](admin-mcp-resource-server-create.md) | `/admin/mcp-resource-servers/new` | 接続方法を選び、MCP サーバーを一度の保存で登録する |
| [MCP リソースサーバーの編集](admin-mcp-resource-server-edit.md) | `/admin/mcp-resource-servers/$resourceServerId/edit` | 接続先の名前、スコープ、規則、状態を更新する |
| [接続先](admin-mcp-resource-server-detail.md) | `/admin/mcp-resource-servers/$resourceServerId` | 社員の AI アプリから接続先を使うための許可を一か所で終える |
| [ゲートウェイ](admin-mcp-gateways.md) | `/admin/mcp-gateways` | MCP サーバーを中継する Gateway の配置、上流、集約を管理する |
| [ゲートウェイの登録](admin-mcp-gateway-create.md) | `/admin/mcp-gateways/new` | 配置方法と Gateway のクライアントを選んで Gateway を登録する |
| [ゲートウェイの詳細](admin-mcp-gateway-detail.md) | `/admin/mcp-gateways/$gatewayId` | Gateway の上流と集約を編集し、接続と配置の手順を得る |
