# 中継する MCP サーバーの追加

この文書は、中継する MCP サーバーの追加の操作と状態を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[OAuth2](../README.md) / [ページ一覧](README.md) / 中継する MCP サーバーの追加

分類：[ゲートウェイ コンソール](../../../reference/ui-pages/gateway/README.md) / [Agent 管理](../../../reference/ui-pages/gateway/agents/README.md)

`gateway-server-create`　`/gateway/servers/new`

中継、ツールの規則と外部サービスを一度の保存で登録する

| 項目 | 内容 |
| --- | --- |
| 主担当 | [OAuth2](../README.md) |
| 利用者 | テナント管理者 |
| 入口 | 中継する MCP サーバーの一覧 |
| 利用条件 | IdMagic の Gateway を使うときだけ開く。管理コンソールと同じ管理権限で参照する。 |
| 表示内容 | 名前、公開パスと公開 URL、中継先の URL、中継先の認証と、テンプレート、カスタム、登録済みから選ぶ外部サービス、中継先の種類（MCP サーバー、REST API）、公開するツールと必要なスコープ。条件、承認と上限は閉じておく |

利用手順は[OAuth2 のページ一覧](README.md)にまとめる。

個々の入力項目は実装の画面が持ち、受理範囲は API 契約と[共通の UI 設計](../../../design/application/user-interface.md)の検証の分担が定める。

## 操作と結果の詳細

| 操作 | 起点 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- | --- |
| detect | ready | 中継先の URL を入力 | 常時 | IdMagic.UpstreamOAuth.Operations.DiscoverUpstreamOAuth | 検出した認証と認可サーバーか、検出できない理由を示す | [中継する MCP サーバーの追加](gateway-server-create.md) / ready | 対象の識別子と操作の入力値 |
| save | ready | 追加 | 保存が成功 | IdMagic.OAuth2.Operations.CreateAdminMcpResourceServer | 割当の画面へのリンクとリダイレクト URL を示す | [中継する MCP サーバーの設定](gateway-server-detail.md) / ready | なし |
| cancel | ready | キャンセル | 常時 | UI 内の操作 | 移動先を表示する | [中継する MCP サーバー](gateway-servers.md) / ready | なし |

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
