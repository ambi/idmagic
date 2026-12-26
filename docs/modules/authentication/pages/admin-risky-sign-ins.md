# リスクのあるサインイン

この文書は、リスクのあるサインインの操作と状態を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[Authentication](../README.md) / [ページ一覧](README.md) / リスクのあるサインイン

分類：[管理コンソール](../../../reference/ui-pages/admin/README.md) / [セキュリティ](../../../reference/ui-pages/admin/security/README.md)

`admin-risky-sign-ins`　`/admin/risky-sign-ins`

リスクのあるサインインを調べ、安全または侵害を確認して処置する

| 項目 | 内容 |
| --- | --- |
| 主担当 | [Authentication](../README.md) |
| 利用者 | テナント管理者 |
| 入口 | 管理メニュー |
| 利用条件 | 対象テナントの管理権限で参照し、操作の認可は API が判断する。 |
| 表示内容 | 確認の状態による絞り込みとページ送り、ユーザー、水準、信号、日時、IP、国と User-Agent、確認の状態と、確認した日時、操作の結果を示す確認ダイアログ、IP のデータの提供元 |

利用手順は[Authentication のページ一覧](README.md)にまとめる。

個々の入力項目は実装の画面が持ち、受理範囲は API 契約と[共通の UI 設計](../../../design/application/user-interface.md)の検証の分担が定める。

## 操作と結果の詳細

| 操作 | 起点 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- | --- |
| search | ready | 絞り込み・再取得・ページ送り | 常時 | IdMagic.Authentication.Operations.ListRiskySignIns、IdMagic.Authentication.Operations.ListIPDataSources | 条件に合う記録を表示する | [リスクのあるサインイン](admin-risky-sign-ins.md) / ready | 対象の識別子と操作の入力値 |
| confirmSafe | ready | 安全を確認 | 安全と確認していない記録 | IdMagic.Authentication.Operations.ConfirmRiskySignInSafe | 端末、ネットワーク、国、ASN を見慣れたものにし、状態を更新する | [リスクのあるサインイン](admin-risky-sign-ins.md) / ready | 対象の識別子と操作の入力値 |
| confirmCompromised | ready | 侵害を確認 | 侵害と確認していない記録 | IdMagic.Authentication.Operations.ConfirmRiskySignInCompromised | ユーザーのセッションを終わらせ、状態を更新する | [リスクのあるサインイン](admin-risky-sign-ins.md) / ready | 対象の識別子と操作の入力値 |
| user | ready | ユーザーを選択 | 常時 | UI 内の操作 | 移動先を表示する | [ユーザー詳細](../../identity-management/pages/admin-user-detail.md) / ready | なし |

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

- [TypeSpec の定義](../../../../spec/idmagic/modules/authentication/pages.tsp)
- [共通の UI 設計](../../../design/application/user-interface.md)
- [共通の UI 規則](../../../design/application/user-interface.md)

[Authenticationのページ一覧へ戻る](README.md)
