---
status: pending
authors: ["tn"]
risk: low
reversibility: reversible
created_at: 2026-12-08
priority: p2
group: admin-governance
depends_on: []
change_kind: feature
affected_spec:
  - { path: docs/modules/identity-governance/features/access-review.md, requirement: REQ-IDGOVERNANCE-020 }
  - { path: docs/modules/identity-governance/features/access-review.md, requirement: REQ-IDGOVERNANCE-026 }
  - { path: spec/modules/identity-governance/pages.tsp, symbol: IdMagicUi.AccessReviewPages }
---

# アクセスの見直しの画面を、同種の製品に倣って目的と手順が分かる形に作り直す

## 動機

アクセスの見直しは、計画の作成、各回の開始、確認担当者の判断、期限後の適用までを実装している（REQ-IDGOVERNANCE-020〜027）。
画面は `frontend/src/features/access-reviews/AccessReviewPages.tsx` の一つのファイルにまとまっている。
2026-12-08 に利用者が、この画面はこなれておらず、何をする画面かも分からないと指摘し、既存の IdP の同じ機能の画面を参考に洗練すべきだとした。

優先度は admin-governance の基準の p3 から上げて p2 とした。
機能はサーバー側で揃っているのに、管理者が画面から目的と手順を読み取れず使えない（既存の投資の接続、利用者の指摘で確かめた事実）。
同じグループの新しい機能の項目（[wi-214](wi-214-self-service-access-request-and-approval.md) など）は需要の確認を待つが、この項目は実装済みの機能を使える状態にする。
調査で画面だけでなく見直しのモデル（対象の種類、判断の選択肢、適用の方法）にも不足が見つかったら、その不足は別の項目に分け、この項目は画面に限る。

## 対象範囲

- 見直しの一覧、計画の作成、各回の進み具合、確認担当者の判断、結果と適用の画面を作り直す。
- 計画の作成を、何を（対象）、誰が（確認担当者と代替担当者）、いつ（一回または周期と期限）、未回答と否認のときにどうするか（処置）の順に設定させる。
- 画面の冒頭で、見直しの目的と次に取る操作を示す。
- REQ-IDGOVERNANCE-026 と画面の宣言を、新しい構成に合わせて更新する。
- 対象のグループ、確認担当者、代替担当者の選択を、サーバーで検索する選択部品（`RemoteSearchSelect`、REQ-FRONTEND-007）へ置き換え、ユーザーとグループの全ページの読み込み（`frontend/src/routes/-access-reviews.ts`）をやめる。[wi-67671](../done/wi-67671-search-users-and-groups-beyond-the-first-page-in-pickers.md) は、作り直す画面の書き換えを避けて全ページの読み込みで先頭の 200 件の打ち切りだけを除いた。

## 対象外

- 見直しの対象の種類、判断の選択肢、適用の方法の追加。調査で必要と分かれば別の項目にする。

## 設計

### 既存製品との比較

起票時点では一次資料を読んでいない。
T001 で次の製品の見直しの作成、確認担当者の画面、結果の画面を調べ、この節に書く。

- Microsoft Entra ID Governance のアクセスレビュー
- Okta Identity Governance の Access Certifications
- SailPoint Identity Security Cloud の Certifications
- Google Workspace またはほかの IdP に同じ機能があれば、その画面

比べる観点は、作成の段階の分け方、確認担当者に示す判断の材料（最終サインイン、推奨）、一括の判断、進み具合の示し方、期限後の適用の示し方である。

## 計画

1. T001 の調査を設計に書き、画面の構成の案を利用者に諮る。
2. 要件と画面の宣言を更新する。
3. 計画の作成、確認担当者の判断、一覧と結果の順に作り直す。

## タスク

- [ ] T001 [Research] 同種の製品のアクセスの見直しの画面を調べ、構成の案を設計に書いて利用者に諮る。
- [ ] T002 [Spec] REQ-IDGOVERNANCE-026 と画面の宣言を更新する。
- [ ] T003 [UI] 計画の作成の画面を作り直す。
- [ ] T004 [UI] 確認担当者の判断の画面を作り直す。
- [ ] T005 [UI] 一覧、各回、結果の画面を作り直す。
- [ ] T006 [Verify] 変更を検証する。

## 検証

- `mise run test-ui-unit-file -- src/features/access-reviews/AccessReviewPages.test.tsx`：各画面の表示と操作を検査する。
- `mise run test-ui-e2e-file -- tests/e2e/access-reviews.spec.ts`：計画の作成から判断と適用までを実ブラウザーで確かめる。
- `mise run verify-ui`

## リスク

- 画面の作り直しで、期限後の適用の結果や開始済みの回の表示を落とす。既存の画面テストが検査する項目を、作り直しの前に一覧にして引き継ぐ。
