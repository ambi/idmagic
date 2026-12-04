# Microsoft Entra ID 連携

この文書は、Microsoft Entra ID 連携の操作と状態を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[WsFederation](../README.md) / [ページ一覧](README.md) / Microsoft Entra ID 連携

分類：[管理コンソール](../../../design/application/pages/admin/README.md) / [フェデレーション](../../../design/application/pages/admin/federation/README.md)

`admin-entra-federation`　`/admin/federation/entra`

Microsoft 365 のサインインに使うドメインを管理する

| 項目 | 内容 |
| --- | --- |
| 主担当 | [WsFederation](../README.md) |
| 利用者 | テナント管理者 |
| 入口 | 管理メニューまたはアプリケーションの作成 |
| 利用条件 | 対象テナントの管理権限で参照し、操作の認可は API が判断する。 |
| 表示内容 | ドメインごとの連携状態、署名鍵の更新への案内、ドメインの追加と再取得 |

利用手順は[WsFederation のページ一覧](README.md)にまとめる。

個々の入力項目は実装の画面が持ち、受理範囲は API 契約と[共通の UI 設計](../../../design/application/user-interface.md)の検証の分担が定める。

## 操作と結果の詳細

| 操作 | 起点 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- | --- |
| refresh | ready | 再取得 | 常時 | IdMagic.WsFederation.Operations.ListEntraFederationDomains | ドメインと信頼先の情報を更新する | [Microsoft Entra ID 連携](admin-entra-federation.md) / ready | 対象の識別子と操作の入力値 |
| create | ready | 追加 | 常時 | UI 内の操作 | 移動先を表示する | [Entra ドメインを追加](admin-entra-federation-add.md) / ready | なし |
| detail | ready | ドメインを開く | 常時 | UI 内の操作 | 移動先を表示する | [ドメインの詳細](admin-entra-federation-domain.md) / ready | なし |
| keys | ready | 署名鍵を管理 | 常時 | UI 内の操作 | 移動先を表示する | [XML フェデレーションの署名鍵](../../signing-keys/pages/admin-xml-federation-key.md) / ready | なし |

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
| empty | 対象がないことと、作成または検索条件を変える入口を示す。 |

## 関連する設計

- [TypeSpec の定義](../../../../spec/modules/ws-federation/pages.tsp)
- [共通の UI 設計](../../../design/application/user-interface.md)
- [共通の UI 規則](../../../design/application/user-interface.md)

[WsFederationのページ一覧へ戻る](README.md)
