---
status: pending
authors: [tn]
risk: low
reversibility: reversible
created_at: 2026-11-29
priority: p2
group: development-process
depends_on: []
change_kind: tooling
spec_impact: { kind: none, reason: "mise run test-conformance に、IdMagic が RP として外部の OIDC IdP を使う側の試験計画を足す。規範と製品のコードは変えない。スイートが見つけた違反は別の項目に起票する。" }
---

# 外部の OIDC IdP を使う RP としての IdMagic を、適合試験で確かめる

## 動機

2026-12-01 の棚卸しで p2 に上げた。
既存の外部 IdP によるサインインについて、実装者と独立したスイートで不正な ID トークンの拒否を検査する。
署名や主体の検証の漏れを発見する効果があり、未リリースの間から実施する価値がある。

IdMagic は外部の OIDC IdP によるサインインを提供し、RP として ID トークンを検証する（`docs/modules/authentication/standards.md` の OIDC-CORE-CODE-FLOW、OIDC-CORE-ID-TOKEN-RS256 など）。
スイートの `oidcc-client-basic-certification-test-plan` は、スイートが OP を演じて RP の検証の漏れ（署名、`iss`、`aud`、`nonce`、有効期限、`kid` の扱い）を確かめる。
[[wi-56538-run-the-openid-conformance-suite-on-demand]] は IdMagic を OP として試すだけで、RP の側は独立の実装による判定を受けていない。

## 対象範囲

- スイートの OP を発行者とする外部 IdP の接続を IdMagic に作り、`oidcc-client-basic-certification-test-plan` を実行する。
- RP の試験は、RP がサインインを始めるのを待つ。駆動が IdMagic のログインの画面から外部 IdP のサインインを始める操作を足す。
- 期待どおりの失敗と省略を一覧に書き、違反は起票する。

## 対象外

- RP の implicit、hybrid、form_post の計画。IdMagic の RP は authorization code flow だけを使う。
- RP のログアウトの計画（`oidcc-client-*-logout-*`）。外部 IdP からのログアウトの連携を実装しているかを確かめてから扱う。

## タスク

- [ ] T001 [Matrix] スイートの RP の試験と、IdMagic の外部 IdP の接続の設定を対応づける。
- [ ] T002 [Harness] 接続の作成と、駆動のサインインの開始を足す。
- [ ] T003 [Run] 計画を実行し、失敗を分類して一覧と起票に反映する。
- [ ] T004 [Docs] RP の計画の前提を `docs/development/conformance-suite.md` に書く。

## 検証

- `mise run test-conformance` が RP の basic の計画を最後まで実行し、一覧の外に失敗がない。

## リスク

RP の試験は、スイートが不正な ID トークンを返したときに IdMagic がサインインを拒否することを確かめる。駆動が拒否の画面を成功と取り違えないよう、画面の種類を分ける。
