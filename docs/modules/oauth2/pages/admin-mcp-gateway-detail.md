# MCP Gateway

この文書は、MCP Gatewayの操作と状態を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[OAuth2](../README.md) / [ページ一覧](README.md) / MCP Gateway

分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [Agent 管理](../../../reference/ui-pages/admin/agents/README.md)

`admin-mcp-gateway-detail`　`/admin/mcp-gateways/$gatewayId`

Gateway の上流と集約を編集し、接続と配置の手順を得る

| 項目 | 内容 |
| --- | --- |
| 主担当 | [OAuth2](../README.md) |
| 利用者 | テナント管理者 |
| 入口 | MCP Gateway の一覧 |
| 利用条件 | 対象テナントの管理権限で参照し、操作の認可は API が判断する。 |
| 表示内容 | 上流ごとの公開パス、接続先、上流 URL と認証（マネージド型）、下流の宛先（セルフホスト型）、上流を追加するときの接続先の作成または選択、マネージド型の上流の Gateway の規則（ツール名、変更度、条件、承認と上限）、MCP サーバーからのツールの取得と、注釈から提案した変更度、集約の公開パス、載せる上流とツール、マネージド型の公開 URL、対応条件と準備手順、セルフホスト型の設定ファイルの例 |

利用手順は[OAuth2 のページ一覧](README.md)にまとめる。

個々の入力項目は実装の画面が持ち、受理範囲は API 契約と[共通の UI 設計](../../../design/application/user-interface.md)の検証の分担が定める。

## 操作と結果の詳細

| 操作 | 起点 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- | --- |
| addUpstream | ready | 上流を追加 | 常時 | IdMagic.OAuth2.Operations.CreateAdminMcpResourceServer、IdMagic.OAuth2.Operations.UpdateAdminMcpGateway | 接続先を作るか選び、Gateway の上流に加える | [MCP Gateway](admin-mcp-gateway-detail.md) / ready | 対象の識別子と操作の入力値 |
| discover | ready | ツールを取得 | 常時 | IdMagic.OAuth2.Operations.DiscoverAdminMcpGatewayUpstreamTools | 発見したツールを規則の候補として表示する | [MCP Gateway](admin-mcp-gateway-detail.md) / ready | 対象の識別子と操作の入力値 |
| save | ready | 保存 | 常時 | IdMagic.OAuth2.Operations.UpdateAdminMcpGateway、IdMagic.OAuth2.Operations.GetAdminMcpGateway | 上流、規則、集約を保存して表示を更新する | [MCP Gateway](admin-mcp-gateway-detail.md) / ready | 対象の識別子と操作の入力値 |
| resourceServer | ready | 接続先を開く | 常時 | UI 内の操作 | 移動先を表示する | [接続先](admin-mcp-resource-server-detail.md) / ready | なし |
| back | ready | 戻る | 常時 | UI 内の操作 | 移動先を表示する | [MCP Gateway](admin-mcp-gateways.md) / ready | なし |

## 表示状態

| 状態 | 表示 |
| --- | --- |
| ready | 取得した内容を表示する。 |
| loading | ページ移動中は直前の表示を保つ。初回の取得はルーターが扱う。 |
| error | 表示できなければ共通エラーを表示し、操作失敗は操作の近くに残す。 |
| forbidden | 権限不足を表示し、未反映の状態を保つ。 |
| expired | 認証が必要なページでは再認可し、復帰できなければログインへ移る。 |
| success | 成功した操作を一度通知し、表示内容を再取得する。 |

## 関連する設計

- [TypeSpec の定義](../../../../spec/modules/oauth2/pages.tsp)
- [共通の UI 設計](../../../design/application/user-interface.md)
- [共通の UI 規則](../../../design/application/user-interface.md)

[OAuth2のページ一覧へ戻る](README.md)
