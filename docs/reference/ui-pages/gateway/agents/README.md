# Agent 管理

この文書は、Agent 管理のページ一覧を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[UI ページ](../../README.md) / [ゲートウェイ コンソール](../README.md)

## ページ一覧

| ページ | URL | 目的 |
| --- | --- | --- |
| [中継する MCP サーバー](../../../../modules/oauth2/pages/gateway-servers.md) | `/gateway/servers` | IdMagic の Gateway が中継する MCP サーバーを管理する |
| [中継する MCP サーバーの追加](../../../../modules/oauth2/pages/gateway-server-create.md) | `/gateway/servers/new` | 中継、ツールの規則と外部サービスを一度の保存で登録する |
| [中継する MCP サーバーの設定](../../../../modules/oauth2/pages/gateway-server-detail.md) | `/gateway/servers/$serverId` | 使い始めるまでの手順を確かめ、中継の設定を変える |
| [集約](../../../../modules/oauth2/pages/gateway-aggregations.md) | `/gateway/aggregations` | 中継する複数の MCP サーバーをまとめた公開 URL を管理する |
| [集約の追加](../../../../modules/oauth2/pages/gateway-aggregation-create.md) | `/gateway/aggregations/new` | まとめる MCP サーバーとツールを選んで公開する |
| [集約の設定](../../../../modules/oauth2/pages/gateway-aggregation-detail.md) | `/gateway/aggregations/$serverId` | 使い始めるまでの手順を確かめ、集約の内容を変える |
| [自分で運用するゲートウェイ](../../../../modules/oauth2/pages/gateway-self-hosted.md) | `/gateway/self-hosted` | 管理者が配置して動かす IdMagic の Gateway を管理する |
| [自分で運用するゲートウェイの登録](../../../../modules/oauth2/pages/gateway-self-hosted-create.md) | `/gateway/self-hosted/new` | 名前だけでゲートウェイを登録し、資格情報を得る |
| [自分で運用するゲートウェイの設定](../../../../modules/oauth2/pages/gateway-self-hosted-detail.md) | `/gateway/self-hosted/$gatewayId` | 守る MCP サーバーを決め、配置に使う設定の例を得る |
