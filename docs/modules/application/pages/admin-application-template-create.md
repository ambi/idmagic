# テンプレートからのアプリケーションの追加

この文書は、テンプレートからのアプリケーションの追加の操作と状態を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[Application](../README.md) / [ページ一覧](README.md) / テンプレートからのアプリケーションの追加

分類：[管理コンソール](../../../design/application/pages/admin/README.md) / [アプリケーション](../../../design/application/pages/admin/applications/README.md)

`admin-application-template-create`　`/admin/applications/templates/$templateId/new`

連携先の値を入れて、統合テンプレートから SAML のアプリケーションを作成する

| 項目 | 内容 |
| --- | --- |
| 主担当 | [Application](../README.md) |
| 利用者 | テナント管理者 |
| 入口 | アプリケーションの追加の統合テンプレートのカタログ |
| 利用条件 | 対象テナントの管理権限で参照し、操作の認可は API が判断する。 |
| 表示内容 | テンプレートの名前、発行者と説明、名前と連携先の値の入力と案内、入力から作る entityID と ACS URL、開示するクレーム、確認日、確認の方法と出典、実機で確かめていないときの案内 |

利用手順は[Application のページ一覧](README.md)にまとめる。

個々の入力項目は実装の画面が持ち、受理範囲は API 契約と[共通の UI 設計](../../../design/application/user-interface.md)の検証の分担が定める。

## 操作と結果の詳細

| 操作 | 起点 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- | --- |
| load | ready | 表示 | 常時 | IdMagic.Application.Operations.ListApplicationTemplates | テンプレートを表示する | [テンプレートからのアプリケーションの追加](admin-application-template-create.md) / ready | 対象の識別子と操作の入力値 |
| create | ready | 追加 | 作成が成功 | IdMagic.Application.Operations.CreateApplicationFromTemplate | 作成したアプリケーションの詳細へ進む | [アプリケーション詳細](admin-application-detail.md) / ready | なし |
| failure | ready | 追加 | 作成が拒否された | UI 内の操作 | 入力を保持して理由を表示する | [テンプレートからのアプリケーションの追加](admin-application-template-create.md) / error | 対象の識別子と操作の入力値 |
| cancel | ready | キャンセルまたは作成へ戻る | 常時 | UI 内の操作 | 移動先を表示する | [アプリケーションの追加](admin-application-create.md) / ready | なし |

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

- [TypeSpec の定義](../../../../spec/modules/application/pages.tsp)
- [共通の UI 設計](../../../design/application/user-interface.md)
- [共通の UI 規則](../../../design/application/user-interface.md)

[Applicationのページ一覧へ戻る](README.md)
