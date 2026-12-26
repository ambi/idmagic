# ディレクトリの委任認証

この文書は、ディレクトリの委任認証の操作と状態を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[Sourcing](../README.md) / [ページ一覧](README.md) / ディレクトリの委任認証

分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [ディレクトリ連携](../../../reference/ui-pages/admin/directories/README.md)

`admin-directory-delegated-authentication`　`/admin/directory-connectors/$connectorId/delegated-authentication`

認証委任の設定と疎通を確認する

| 項目 | 内容 |
| --- | --- |
| 主担当 | [Sourcing](../README.md) |
| 利用者 | テナント管理者 |
| 入口 | Directory Connector の詳細 |
| 利用条件 | 対象テナントの管理権限で参照し、操作の認可は API が判断する。 |
| 表示内容 | 有効状態、ドメインと失敗時の扱い、認証専用 Connector での SCIM User の関連付けと解除、ユーザーとパスワードによる認証テスト、テスト後にパスワードを消し結果を表示する |

利用手順は[Sourcing のページ一覧](README.md)にまとめる。

個々の入力項目は実装の画面が持ち、受理範囲は API 契約と[共通の UI 設計](../../../design/application/user-interface.md)の検証の分担が定める。

## 操作と結果の詳細

| 操作 | 起点 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- | --- |
| save | ready | 保存 | 常時 | IdMagic.Sourcing.Operations.ConfigureDirectoryDelegation | 委任認証の設定を更新する | [ディレクトリの委任認証](admin-directory-delegated-authentication.md) / ready | 対象の識別子と操作の入力値 |
| test | ready | 認証をテスト | 常時 | IdMagic.Sourcing.Operations.TestDirectoryDelegation | 認証結果を表示し送信したパスワードを消す | [ディレクトリの委任認証](admin-directory-delegated-authentication.md) / ready | 対象の識別子と操作の入力値 |
| link | ready | 検証して関連付ける | 常時 | IdMagic.Sourcing.Operations.LinkScimDirectoryUser | AD 認証の関連付けの成否を表示する | [ディレクトリの委任認証](admin-directory-delegated-authentication.md) / ready | 対象の識別子と操作の入力値 |
| unlink | ready | 関連付けの解除を確認 | 常時 | IdMagic.Sourcing.Operations.UnlinkScimDirectoryUser | 解除の成否を表示する | [ディレクトリの委任認証](admin-directory-delegated-authentication.md) / ready | 対象の識別子と操作の入力値 |
| back | ready | 戻る | 常時 | UI 内の操作 | 移動先を表示する | [Directory Connector の詳細](admin-directory-connector-detail.md) / ready | なし |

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

- [TypeSpec の定義](../../../../spec/idmagic/modules/sourcing/pages.tsp)
- [共通の UI 設計](../../../design/application/user-interface.md)
- [共通の UI 規則](../../../design/application/user-interface.md)

[Sourcingのページ一覧へ戻る](README.md)
