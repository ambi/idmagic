---
status: in_progress
authors: [tn]
risk: low
reversibility: reversible
created_at: 2026-11-29
priority: p2
group: development-process
depends_on:
  - wi-88700-register-post-logout-redirect-uris
  - wi-79907-allow-front-channel-logout-under-csp
  - wi-34884-run-back-channel-logout-in-conformance-stack
change_kind: tooling
spec_impact: { kind: none, reason: "mise run test-conformance に OpenID Foundation のログアウトの認定計画を足す。規範と製品のコードは変えない。スイートが見つけた違反は別の項目に起票する。" }
---

# OIDC のログアウトの認定計画を、適合試験に足す

## 動機

2026-12-01 の棚卸しで p2 に上げた。
実装済みで required と宣言したログアウトを独立した実装で検査し、セッションの終了と配送の不備を発見する。
外部の実テナントを要する確認ではなく、手元の適合試験の拡張なので、検証の強化として扱う。

IdMagic は OpenID Connect RP-Initiated Logout、Front-Channel Logout、Back-Channel Logout を required として宣言している（`docs/modules/oauth2/standards.md` の OIDC-LOGOUT-*、OIDC-FRONTCHANNEL-*、OIDC-BACKCHANNEL-*）。
スイートには対応する `oidcc-rp-initiated-logout-certification-test-plan`、`oidcc-frontchannel-rp-initiated-logout-certification-test-plan`、`oidcc-backchannel-rp-initiated-logout-certification-test-plan` がある。
2026-12-02 の `infra/conformance/plans.txt` は Basic と Form Post Basic を実行する。

## 対象範囲

- 三つの計画を `infra/conformance/plans.txt` に足す。
- Back-Channel Logout では、IdMagic の配送用 worker からスイートの `backchannel_logout_uri` へ届くことを確かめる。
- Front-Channel Logout では、ログアウトの画面の iframe を Chrome が読み込むまで駆動が待つ。必要なら駆動に画面の種類を足す。
- 期待どおりの失敗と省略を一覧に書き、違反は起票する。

## 対象外

- `oidcc-session-management-certification-test-plan`。IdMagic の check_session_iframe は `session_state` の照合のアルゴリズムを実装していない（`CheckSessionIframe` の説明）ので、照合を実装するかを決めるまで足さない。

## 設計

スイート `release-v5.3.5` の計画定義に合わせ、discovery、認可コードフロー、動的クライアント登録を使う。
スイートは `post_logout_redirect_uris` と必要な通知先を動的登録し、正常系ではログアウト後の `prompt=none` の応答を確認する。
フロントチャネルの試験では、通知先の iframe とログアウト後のリダイレクトの両方にスイートが到達を記録するため、同じ Chrome を最後まで使い、到達を試験結果で確かめる。
バックチャネルの試験では、Compose の別名で名前解決できても、現行構成には配送のジョブを実行する worker がなく、配送用 HTTP クライアントはプライベート IP を拒否する。
登録と discovery の結果、および通知先での受信を分けて確認する。

### 完走の前提

- [wi-88700](../done/wi-88700-register-post-logout-redirect-uris.md) で、動的に登録された `post_logout_redirect_uris` をログアウト時の照合に使う。現行の正常系では `end_session` が `400 invalid_request` を返し、スイートは戻り先を待つ。
- [wi-79907](../done/wi-79907-allow-front-channel-logout-under-csp.md) で、Chrome が CSP を強制した状態で iframe の読み込みと戻り先への遷移を確かめる。
- [wi-34884](../done/wi-34884-run-back-channel-logout-in-conformance-stack.md) で、キューの共有、worker の実行、配送先の名前解決と TLS の信頼を構成する。

三つの前提が完了した後、計画全体を既定の `plans.txt` に足す。
正常系の未完了は実行器が計画の失敗として扱うため、期待どおりの失敗と省略には追加しない。

## タスク

- [ ] T001 [Driver] ログアウトの画面と iframe の読み込みを駆動が扱えるかを確かめ、必要なら足す。
- [ ] T002 [Run] 三つの計画を実行し、失敗を分類して一覧と起票に反映する。
- [x] T003 [Docs] 計画の一覧、再現に使う変種、完走の前提を `docs/development/conformance-suite.md` に書いた。

## 検証

- `mise run test-conformance` がログアウトの三つの計画を最後まで実行し、一覧の外に失敗がない。
- `mise run check-work-items` と `mise run check-links` で作業記録と手順書を確認する。

## リスク

Back-Channel Logout の配送は非同期なので、スイートの待ち時間の中に届かないと不安定な失敗になる。配送の再試行の間隔を確かめる。
