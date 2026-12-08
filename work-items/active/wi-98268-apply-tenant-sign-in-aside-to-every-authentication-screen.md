---
status: pending
authors: ["tn"]
risk: low
reversibility: reversible
created_at: 2026-12-08
priority: p2
group: frontend-ui
depends_on: []
change_kind: bugfix
affected_spec:
  - { path: docs/modules/tenancy/features/branding.md, requirement: REQ-TENANCY-052 }
---

# テナントの側面の文言を、サインイン画面以外の認証画面にも適用する

## 動機

テナントは、サインイン画面の側面の見出しと本文を変更、または非表示にできる（REQ-TENANCY-052）。
ただし、要件はサインイン画面だけを対象にしており、実装も `AuthShell` の `useSignInAside` を `LoginPage` だけが指定する。
同じ枠を使う残りの 11 画面（同意、MFA の登録と入力、パスワードの再設定、デバイスの認可、メールの確認など）は、製品の既定の見出し「組織のすべてのサービスへ、安全なひとつの入口から。」を常に表示する。
2026-12-08 に、利用者がブランディングの文言を変更できないと指摘し、この差を確かめた。

同じ日に、ブランド設定の画面のロゴの説明が「login / consent / account portal のヘッダーに表示されます。」と英語の語を混ぜていることも指摘された（`frontend/src/features/admin-settings/BrandingTab.i18n.ts`）。

優先度は frontend-ui の基準の p2 とした。
テナントがブランドを揃えたつもりでも、認証の途中の画面で製品の文言が残る（利用者への影響、確かめた事実）。
認証を妨げる欠陥ではないので、同じグループの p1 の [wi-67671](../done/wi-67671-search-users-and-groups-beyond-the-first-page-in-pickers.md) の後にする。

## 対象範囲

- テナントの側面の設定を、`AuthShell` の側面を表示する認証画面すべてに適用する。画面ごとに固有の見出しを渡す画面は、設定が `default` のときだけその見出しを使う。
- REQ-TENANCY-052 の対象を、サインイン画面から認証画面へ広げる。
- ブランド設定の画面で、側面の設定が適用される画面を説明する。
- ロゴの説明を、表示言語の語だけで書き直す（日本語では「サインイン、同意、アカウントの画面のヘッダーに表示されます。」）。

## 対象外

- 画面ごとに異なる文言を設定する機能。同種の製品（Microsoft Entra ID の会社のブランド、Okta のサインインページのカスタマイズ）はサインインの流れの画面に共通の設定を適用すると考えているが、起票時は一次資料を読んでいない。着手時に確かめ、画面ごとの設定が一般的なら範囲を見直す。

## 設計

`AuthShell` は既定でテナントの設定を使い、側面を出さない画面（認証済みのセルフサービス）は従来どおり `aside={false}` を渡す。
`useSignInAside` の指定は廃止する。

## 計画

1. `AuthShell` の単体テストで、サインイン以外の画面がテナントの文言を表示しない RED を確かめる。
2. `AuthShell` と各画面を直し、要件と画面の説明を更新する。

## タスク

- [ ] T001 [Spec] REQ-TENANCY-052 の対象を認証画面に広げる。
- [ ] T002 [UI] `AuthShell` がテナントの側面の設定を既定で使うようにし、単体テストで同意と MFA の画面を検査する。
- [ ] T003 [UI] ロゴの説明の文言を直し、ブランド設定の画面に適用範囲を書く。
- [ ] T004 [Verify] 変更を検証する。

## 検証

- `mise run test-ui-unit-file`：`AuthShell` と同意の画面で、`custom` の文言と `hidden` の省略を検査する。
- `mise run verify-ui`

## リスク

- 画面固有の見出しを持つ画面で、テナントの文言が画面の説明を置き換える。`custom` を選んだテナントの意図に従い、画面の説明は本文の領域に残す。
