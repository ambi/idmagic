# 自分で運用するゲートウェイの設定

この文書は、自分で運用するゲートウェイの設定の操作と状態を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[OAuth2](../README.md) / [ページ一覧](README.md) / 自分で運用するゲートウェイの設定

分類：[ゲートウェイ コンソール](../../../reference/ui-pages/gateway/README.md) / [Agent 管理](../../../reference/ui-pages/gateway/agents/README.md)

`gateway-self-hosted-detail`　`/gateway/self-hosted/$gatewayId`

守る MCP サーバーを決め、配置に使う設定の例を得る

| 項目 | 内容 |
| --- | --- |
| 主担当 | [OAuth2](../README.md) |
| 利用者 | テナント管理者 |
| 入口 | 自分で運用するゲートウェイの一覧 |
| 利用条件 | IdMagic の Gateway を使うときだけ開く。管理コンソールと同じ管理権限で参照する。 |
| 表示内容 | ゲートウェイのクライアント ID、守る MCP サーバーの追加（新しく登録するか、登録済みから選ぶ）、編集と除く操作の確認、上流へのトークン交換の宛先、MCP サーバーからのツールの取得と、設定ファイルの規則の雛形、設定ファイルの例 |

利用手順は[OAuth2 のページ一覧](README.md)にまとめる。

個々の入力項目は実装の画面が持ち、受理範囲は API 契約と[共通の UI 設計](../../../design/application/user-interface.md)の検証の分担が定める。

## 操作と結果の詳細

| 操作 | 起点 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- | --- |
| save | ready | 守る MCP サーバーを保存または除く | 常時 | IdMagic.OAuth2.Operations.CreateAdminMcpResourceServer、IdMagic.OAuth2.Operations.UpdateAdminMcpGateway | ゲートウェイの登録を更新する | [自分で運用するゲートウェイの設定](gateway-self-hosted-detail.md) / ready | 対象の識別子と操作の入力値 |
| discover | ready | ツールを取得 | 常時 | IdMagic.OAuth2.Operations.DiscoverAdminMcpGatewayUpstreamTools | 取得したツールを設定ファイルの規則の雛形として示す | [自分で運用するゲートウェイの設定](gateway-self-hosted-detail.md) / ready | 対象の識別子と操作の入力値 |
| assign | ready | MCP サーバーを開く | 常時 | UI 内の操作 | 移動先を表示する | [MCP サーバーの利用者と AI アプリ](admin-mcp-resource-server-detail.md) / ready | なし |
| back | ready | 戻る | 常時 | UI 内の操作 | 移動先を表示する | [自分で運用するゲートウェイ](gateway-self-hosted.md) / ready | なし |

## 表示状態

| 状態 | 表示 |
| --- | --- |
| ready | 取得した内容を表示する。 |
| loading | ページ移動中は直前の表示を保つ。初回の取得はルーターが扱う。 |
| error | 表示できなければ共通エラーを表示し、操作失敗は操作の近くに残す。 |
| forbidden | 権限不足を表示し、未反映の状態を保つ。 |
| expired | 認証が必要なページでは再認可し、復帰できなければログインへ移る。 |
| success | 成功した操作を一度通知し、表示内容を再取得する。 |
| invalid | 入力不備の表示は共通フォーム規則に従う。項目ごとの規則は別に定義する。 |
| submitting | 実行中の操作を示し、二重送信を防ぐ。 |

## 関連する設計

- [TypeSpec の定義](../../../../spec/modules/oauth2/pages.tsp)
- [共通の UI 設計](../../../design/application/user-interface.md)
- [共通の UI 規則](../../../design/application/user-interface.md)

[OAuth2のページ一覧へ戻る](README.md)
