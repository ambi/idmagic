# 見直し計画の詳細と結果

この文書は、見直し計画の詳細と結果の操作と状態を示す。

TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。

[IdGovernance](../README.md) / [ページ一覧](README.md) / 見直し計画の詳細と結果

分類：[管理コンソール](../../../design/application/pages/admin/README.md) / [ライフサイクル](../../../design/application/pages/admin/lifecycle/README.md)

`admin-access-review-detail`　`/admin/access-reviews/$planId`

計画の設定と、回ごとの進み具合と適用の結果を確認する

| 項目 | 内容 |
| --- | --- |
| 主担当 | [IdGovernance](../README.md) |
| 利用者 | テナント管理者 |
| 入口 | 計画の一覧または保存後 |
| 利用条件 | 対象テナントの管理権限で参照し、操作の認可は API が判断する。 |
| 表示内容 | 対象、確認担当者、時期と未回答時の処置の要約、次回の開始、開始の失敗と通知の失敗、回ごとの状態、期限と、全項目、未回答、維持、失効、適用の失敗の件数、回ごとに開く項目ごとの判断と適用の結果、計画の無効化と削除を確認するダイアログ |

利用手順は[IdGovernance のページ一覧](README.md)にまとめる。

個々の入力項目は実装の画面が持ち、受理範囲は API 契約と[共通の UI 設計](../../../design/application/user-interface.md)の検証の分担が定める。

## 操作と結果の詳細

| 操作 | 起点 | 契機 | 条件 | API | 結果 | 到達先 | データ |
| --- | --- | --- | --- | --- | --- | --- | --- |
| edit | ready | 編集 | 常時 | UI 内の操作 | 移動先を表示する | [見直し計画の編集](admin-access-review-edit.md) / ready | なし |
| toggle | ready | 有効化または無効化を確認 | 常時 | IdMagic.IdGovernance.Operations.UpdateAccessReviewPlan | 計画の有効状態を更新する | [見直し計画の詳細と結果](admin-access-review-detail.md) / ready | 対象の識別子と操作の入力値 |
| refresh | ready | 再取得 | 常時 | IdMagic.IdGovernance.Operations.ListAccessReviewPlans、IdMagic.IdGovernance.Operations.ListAccessReviews | 計画とレビュー結果を更新する | [見直し計画の詳細と結果](admin-access-review-detail.md) / ready | 対象の識別子と操作の入力値 |
| delete | ready | 削除を確認 | 開始した回がなく削除が成功 | IdMagic.IdGovernance.Operations.DeleteAccessReviewPlan | 削除を知らせて一覧へ戻る | [アクセスの見直し](admin-access-reviews.md) / ready | なし |
| back | ready | 戻る | 常時 | UI 内の操作 | 移動先を表示する | [アクセスの見直し](admin-access-reviews.md) / ready | なし |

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

- [TypeSpec の定義](../../../../spec/modules/identity-governance/pages.tsp)
- [共通の UI 設計](../../../design/application/user-interface.md)
- [共通の UI 規則](../../../design/application/user-interface.md)

[IdGovernanceのページ一覧へ戻る](README.md)
