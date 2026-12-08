---
status: pending
authors: ["tn"]
risk: medium
reversibility: reversible
created_at: 2026-12-08
priority: p1
group: frontend-ui
depends_on: []
change_kind: bugfix
affected_spec:
  - { path: docs/modules/identity-management/features/group.md, requirement: REQ-IDMANAGEMENT-015 }
  - { path: spec/modules/identity-management/main.tsp, symbol: IdMagic.IdManagement.Operations.ListAdminUsers }
---

# ユーザーとグループの選択で、先頭の 200 件より後の対象も検索して選べるようにする

## 動機

管理画面でユーザーやグループを選ぶ部品は、`listAdminUsers()` と `listAdminGroups()` で一覧 API の先頭の 200 件（`frontend/src/api/admin.ts` の `PICKER_LIST_LIMIT`）だけを読み、絞り込みをブラウザーの中で行う。
2026-12-08 に確かめた時点で、この二つの関数を引数なしで呼ぶ箇所は 18 か所ある。
たとえばグループの詳細のメンバーの追加（`frontend/src/features/admin-groups/AdminGroupDetailCard.tsx`）では、201 人目以降のユーザーは検索しても候補に現れず、画面からはメンバーに追加できない。
ユーザー一覧の API は `query` による検索をすでに受け付ける（`ListAdminUsers`）。

2026-12-08 に、利用者がユーザーやグループの一覧が並ぶ選択部品は大量の対象で動くのかを問い、確かめた結果である。

優先度は p1 にした。
200 件を超えるテナントでは、管理者がメンバーの追加などの主要な操作を画面で完了できない（利用者への影響、コードで確かめた事実）。
同じ読み方の 18 か所を一つの部品で直せる（共通原因の除去）。
同じグループの [wi-82355](wi-82355-distinguish-server-failures-from-authentication-errors-on-the-error-screen.md) も p1 であり、互いに独立している。

## 対象範囲

- 入力した語でサーバーの一覧 API を検索し、結果を候補に示す選択部品を用意する。入力の間隔を空けて問い合わせ、古い応答で新しい候補を上書きしない。
- ユーザーとグループを選ぶ 18 か所を、この部品へ置き換える。
- グループの一覧 API が名前の検索を受け付けなければ、TypeSpec と実装に足す。
- 候補が上限で切れたときは、語を足して絞り込むよう案内する。

## 対象外

- ロールの付与人数の集計（`listAdminRoleUsers`）のように全件を読む用途。集計は選択と別の問題であり、[wi-71375](wi-71375-define-tenant-role-catalog.md) のロールの定義とともに扱う。
- 選択した後の一覧の表示の変更。

## 設計

選択部品は、値（ID）と表示名を組で保持する。
初期値の表示名は、候補の一覧に頼らず、編集する対象の詳細から渡す。
先頭の 200 件に入らない値を初期値に持つと、現在の部品は名前を表示できないためである。

採らなかった案：

- 全ページを読んでブラウザーで絞り込む：件数に比例して画面を開く時間と通信量が増え、大規模なテナントで使えない。
- 上限を増やす：上限を超えた時点で同じ欠陥が戻る。

## 計画

1. 選択部品の検索とデバウンスの単体テストで RED を確かめ、部品を作る。
2. グループのメンバーの追加を置き換え、201 人目のユーザーを追加できることを確かめる。
3. 残りの箇所を置き換える。

## タスク

- [ ] T001 [UI] サーバーを検索する選択部品を作り、入力、候補、古い応答の破棄を単体テストで検査する。
- [ ] T002 [App] グループの一覧 API の名前の検索の有無を確かめ、なければ仕様と実装に足す。
- [ ] T003 [UI] ユーザーとグループを選ぶ 18 か所を置き換える。
- [ ] T004 [Verify] 変更を検証する。

## 検証

- `mise run test-ui-unit`：部品の検索と各画面の置き換えを検査する。
- `mise run test-ui-e2e-file`：201 人を超えるテナントで、先頭のページにないユーザーをグループへ追加する。
- `mise run verify`

## リスク

- 入力ごとに問い合わせると一覧 API の負荷が増える。デバウンスと最小の文字数で抑える。
