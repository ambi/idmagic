# OAuth2 のページ

この文書は、OAuth2 が主担当となるページの設計を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[OAuth2 のモジュール設計](../README.md) / [UI 全体の索引](../../../reference/ui-pages/README.md)

## 同意と承認

| ページ | URL | 目的 |
| --- | --- | --- |
| [同意と委任](admin-consents.md) | `/admin/consents` | ユーザーの同意を確認して取り消し、Agent への委任を確認する |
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
| [MCP サーバー](admin-mcp-resource-servers.md) | `/admin/mcp-resource-servers` | ユーザーとエージェントが使う MCP サーバーを管理する |
| [MCP サーバーの登録](admin-mcp-resource-server-create.md) | `/admin/mcp-resource-servers/new` | 名前と URL で MCP サーバーを登録する |
| [MCP サーバーの編集](admin-mcp-resource-server-edit.md) | `/admin/mcp-resource-servers/$resourceServerId/edit` | MCP サーバーの登録を更新する |
| [MCP サーバーの詳細](admin-mcp-resource-server-detail.md) | `/admin/mcp-resource-servers/$resourceServerId` | MCP サーバーの登録と、使えるユーザーとエージェントを確かめる |
| [MCP サーバーの割り当て](admin-mcp-resource-server-assignments.md) | `/admin/mcp-resource-servers/$resourceServerId/assignments` | MCP サーバーを使えるユーザーとエージェントを決める |
