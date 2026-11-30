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
spec_impact: { kind: none, reason: "mise run test-conformance に OpenID Foundation のログアウトの認定計画を足す。規範と製品のコードは変えない。スイートが見つけた違反は別の項目に起票する。" }
---

# OIDC のログアウトの認定計画を、適合試験に足す

## 動機

2026-12-01 の棚卸しで p2 に上げた。
実装済みで required と宣言したログアウトを独立した実装で検査し、セッションの終了と配送の不備を発見する。
外部の実テナントを要する確認ではなく、手元の適合試験の拡張なので、検証の強化として扱う。

IdMagic は OpenID Connect RP-Initiated Logout、Front-Channel Logout、Back-Channel Logout を required として宣言している（`docs/modules/oauth2/standards.md` の OIDC-LOGOUT-*、OIDC-FRONTCHANNEL-*、OIDC-BACKCHANNEL-*）。
スイートには対応する `oidcc-rp-initiated-logout-certification-test-plan`、`oidcc-frontchannel-rp-initiated-logout-certification-test-plan`、`oidcc-backchannel-rp-initiated-logout-certification-test-plan` があるが、[[wi-56538-run-the-openid-conformance-suite-on-demand]] は basic の計画だけを実行する。

## 対象範囲

- 三つの計画を `infra/conformance/plans.txt` に足す。
- Back-Channel Logout では、IdMagic のコンテナからスイートの `backchannel_logout_uri` へ届くことを確かめる（Compose のネットワークの別名で届く見込み）。
- Front-Channel Logout では、ログアウトの画面の iframe を Chrome が読み込むまで駆動が待つ。必要なら駆動に画面の種類を足す。
- 期待どおりの失敗と省略を一覧に書き、違反は起票する。

## 対象外

- `oidcc-session-management-certification-test-plan`。IdMagic の check_session_iframe は `session_state` の照合のアルゴリズムを実装していない（`CheckSessionIframe` の説明）ので、照合を実装するかを決めるまで足さない。

## タスク

- [ ] T001 [Driver] ログアウトの画面と iframe の読み込みを駆動が扱えるかを確かめ、必要なら足す。
- [ ] T002 [Run] 三つの計画を実行し、失敗を分類して一覧と起票に反映する。
- [ ] T003 [Docs] 計画の一覧と前提を `docs/development/conformance-suite.md` に書く。

## 検証

- `mise run test-conformance` がログアウトの三つの計画を最後まで実行し、一覧の外に失敗がない。

## リスク

Back-Channel Logout の配送は非同期なので、スイートの待ち時間の中に届かないと不安定な失敗になる。配送の再試行の間隔を確かめる。
