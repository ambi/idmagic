---
status: pending
authors: [tn]
risk: medium
created_at: 2026-11-29
priority: p2
group: spec-conformance
depends_on: []
change_kind: bugfix
affected_spec:
  - { path: docs/modules/oauth2/features/token.md, requirement: REQ-OAUTH2-066 }
  - { path: docs/modules/oauth2/features/token.md, requirement: REQ-OAUTH2-067 }
---

# ID トークンの種類の目印（token_use）と、スコープに応じた ID トークンのクレームを決めて要件に書く

## 動機

2026-12-01 の棚卸しで p2 に上げた。
新しいプロトコルの採否ではなく、発行済みの ID トークンと既存のトークン交換が依存する判断を要件へ反映する作業である。
適合試験の警告を許容する根拠を明確にし、後続の署名方式や相互運用の変更が誤った前提を引き継ぐのを防ぐ。

2026-11-29 に [[wi-56538-run-the-openid-conformance-suite-on-demand]] で、OpenID Foundation の適合試験スイートが ID トークンについて二つの警告を出した。
どちらも、`infra/conformance/expected-failures.json` に「IdMagic の選択」として書いてある。
しかし、その判断は要件にも設計にも記録されていない。

- `oidcc-server` の `EnsureIdTokenDoesNotContainNonRequestedClaims`：ID トークンが標準でないクレーム `token_use: "id_token"` を持つ。
  `token_use` は、2026-10-31 の ID-JAG の対応（`ae8da5309`）で足された。トークン交換の `subject_token` として受けた JWT を ID トークンだと積極的に見分けるためである（REQ-OAUTH2-067 の「`typ` ヘッダーがあるか、`token_use` が `id_token` でない」）。IdMagic のほかの JWT は JOSE ヘッダーの `typ`（`at+jwt`、`logout+jwt` など）を持つが、ID トークンには OIDC が定める `typ` がない。製品との比較は記録されていない。
- `oidcc-scope-email` と `oidcc-alternate-happy-flow` の `EnsureIdTokenDoesNotContainEmailForScopeEmail`：`scope=email` の要求で、ID トークンが `email` を持つ。
  OIDC Core §5.4 は、アクセストークンを発行する応答では、スコープに対応するクレームを UserInfo から返すと定めるが、ID トークンに載せることを禁じていない。`IDTokenClaims`（`backend/oauth2/internal/token/domain/token.go`）が `name`、`preferred_username`、`email`、`email_verified` を載せる。利用者（プロダクトの所有者）は、ID トークンだけで済ませられる今の振る舞いを保つ方向を支持している。

## 対象範囲

- ID トークンの種類の目印について、主要な OP の扱いを比べて、`token_use` を残すか、名前を変えるか、別の見分け方に置き換えるかを決め、要件に書く。
- スコープに応じて ID トークンに載せるクレームを要件に書く。今の振る舞い（`profile` の `name` と `preferred_username`、`email` の `email` と `email_verified`）を保つ方向で、`address` と `phone` を含めるかも決める。
- 決めた結果に合わせて、期待どおりの失敗の一覧の理由を要件の ID で書き直す。

## 対象外

- アクセストークンと、そのほかの JWT の `typ` ヘッダー。今の扱いを変えない。
- `claims` パラメーターによる個別のクレームの要求。

## 設計

### 既存製品との比較

2026-11-29 に読んだ範囲。

| 製品 | ID トークンの種類の目印 |
| --- | --- |
| Keycloak（`services/.../TokenManager.java` の `idToken.type(TokenUtil.TOKEN_TYPE_ID)`、main のコードを読んだ） | 本文に `typ: "ID"`。アクセストークンは `typ: "Bearer"` |
| Amazon Cognito（ID トークンとアクセストークンの公式の文書を読んだ） | 本文に `token_use: "id"`、アクセストークンは `token_use: "access"`。RP に `token_use` の検証を求める |
| Auth0、Okta、Entra ID、Google | 未確認。着手時に読む |

スコープに応じた ID トークンのクレームも、着手時に同じ製品で比べる。

### 未解決の問い

- 目印を本文のクレームで持つか、ほかの手段（交換の要求の `subject_token_type`、`aud` と `azp`、`typ` ヘッダーの不在の組み合わせ）で十分か。本文のクレームを持つなら、名前と値を何にするか（Keycloak の `typ`、Cognito の `token_use` と値 `id`、今の `token_use` と値 `id_token`）。
- 目印を変える場合、すでに発行した ID トークンをトークン交換で受け続けるか。初回公開の前なので、移行の期間を置かない案を第一にする。

## タスク

- [ ] T001 [Research] 主要な OP の目印とスコープのクレームの扱いを読み、比較の表を埋める。
- [ ] T002 [Spec] ID トークンのクレームの要件と、REQ-OAUTH2-067 の見分け方を更新する。
- [ ] T003 [App] 目印を変える場合は、発行と検証を変え、RED と GREEN を確かめる。
- [ ] T004 [Conformance] 期待どおりの失敗の一覧の理由を要件の ID で書き直し、`mise run test-conformance` を通す。

## 検証

- ID トークンに載るクレームが要件どおりであることを、スコープごとに確かめるテスト。
- トークン交換が ID トークンだけを `subject_token` として受け、ほかの JWT を拒否するテスト。

## リスク

目印を変えると、ID-JAG の交換で ID トークンを見分ける検査が変わる。検査が緩むと、アクセストークンなどを ID トークンとして受けてしまう。
