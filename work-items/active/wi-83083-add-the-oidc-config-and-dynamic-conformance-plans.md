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
spec_impact: { kind: none, reason: "mise run test-conformance に OpenID Foundation の OIDC の config と dynamic の認定計画を足す。規範と製品のコードは変えない。スイートが見つけた違反は別の項目に起票する。" }
---

# OIDC の config と dynamic の認定計画を、適合試験に足す

## 動機

2026-12-01 の棚卸しで p2 に上げた。
既存のスイートと駆動を使い、実装済みの Discovery と動的登録を独立した実装で検査する。
リリースの有無に関係なく欠陥を発見できる検証の強化であり、新しい機能領域の追加とは分けて扱う。

[[wi-56538-run-the-openid-conformance-suite-on-demand]] は OIDC の basic の計画だけを実行する。
IdMagic は OpenID Connect Discovery と Dynamic Client Registration を提供するので（`docs/modules/oauth2/standards.md` の OIDC Discovery と RFC 7591）、スイートの `oidcc-config-certification-test-plan` と `oidcc-dynamic-certification-test-plan` も当たる。
どちらも basic と同じスタックと駆動で動く見込みで、足す費用が小さい。

## 対象範囲

- 二つの計画を `infra/conformance/plans.txt` に足し、basic と同じ実行で回す。
- 期待どおりの失敗と省略を一覧に書き、違反は起票する。

## 対象外

- `oidcc-formpost-basic-certification-test-plan`。`form_post` が未実装なので、[[wi-46371-implement-or-stop-advertising-form-post-response-mode]] が実装を選んだときにその項目で足す。
- `oidcc-implicit`、`oidcc-hybrid` とその form_post の計画。IdMagic は Implicit と Hybrid を提供しない（RFC6749-IMPLICIT と OIDC-CORE-HYBRID-IMPLICIT は excluded）。
- `oidcc-3rdparty-init-login-certification-test-plan`。IdMagic は `initiate_login_uri` に対応しない。

## タスク

- [ ] T001 [Run] 二つの計画を足して実行し、失敗を分類して一覧と起票に反映する。
- [ ] T002 [Docs] 計画の一覧を `docs/development/conformance-suite.md` に書く。

## 検証

- `mise run test-conformance` が三つの計画を最後まで実行し、一覧の外に失敗がない。

## リスク

計画を足すほど実行が長くなる。計画ごとに選んで実行できるよう、計画の選択を手順に書く。
