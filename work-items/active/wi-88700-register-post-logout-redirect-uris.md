---
status: pending
authors: [tn]
risk: medium
reversibility: reversible
created_at: 2026-12-02
priority: p1
group: spec-conformance
depends_on: []
change_kind: bugfix
affected_spec:
  - { path: docs/modules/oauth2/features/logout.md, requirement: REQ-OAUTH2-023 }
  - { path: docs/modules/oauth2/standards.md, requirement: OIDC-LOGOUT-REDIRECT }
  - { path: spec/modules/oauth2/main.tsp, symbol: IdMagic.OAuth2.RegisterClient }
---

# 動的登録でログアウト後の戻り先を登録できるようにする

## 動機

2026-12-02 に OpenID Foundation スイート `release-v5.3.5` のログアウト三計画の正常系を実行すると、認可コードフローの完了後に `/end_session` が 400 の `invalid_request` を返した。
スイートは別々の `redirect_uris` と `post_logout_redirect_uris` を動的登録で送るが、IdMagic は後者を保持せず、ログアウト時は前者と照合している。
フロントチャネルとバックチャネルの正常系では、通知処理に入る前に試験が止まる。

## 対象範囲

- クライアントの登録、保存、読み出しで `post_logout_redirect_uris` を扱う。
- 有効なヒントでセッションと RP を特定し、ログアウト用に登録した URI と完全一致する場合に限って戻り先として使う。
- 既存の登録からの移行時に、現在の戻り先の扱いを明示する。

## 対象外

- 認定計画の組み込みは [wi-48901](wi-48901-add-the-oidc-logout-conformance-plans.md) で扱う。
- フロントチャネルのブラウザー制約と、バックチャネル試験の worker 構成はそれぞれの項目で扱う。

## 設計

2026-12-02 に [OpenID Connect RP-Initiated Logout 1.0 の本文 3 節と 3.1 節](https://openid.net/specs/openid-connect-rpinitiated-1_0.html#RedirectionAfterLogout) を確認した。
標準はログアウト用に登録した URL との完全一致を要求する。
認可の `redirect_uris` にログアウトの URI を足す方式では認可コードの送信先も広がるため、登録する値を分ける。
既存クライアントの移行は、登録済みの認可用 URI を自動でログアウト用にも許可するか、明示登録を求めるかを仕様変更前に決める。

## 計画

登録と照合、既存データの移行の契約を先に決め、TypeSpec と所有文書を更新する。
公開の登録とログアウトをつないだテストで、ログアウト用 URI の受理と認可専用 URI の拒否を確かめる。

## タスク

- [ ] T001 [Spec] 登録、照合と移行の契約を書く。
- [ ] T002 [App] クライアントの登録、保存とログアウトの照合に契約を適用する。
- [ ] T003 [Acceptance] 動的に登録した RP のログアウトと、登録していない戻り先の拒否を確かめる。

## 検証

- `mise run check-spec` で登録メタデータとログアウトの契約を検査する。
- `mise run test-go-package -- ./backend/shared/http/server_http` で登録からログアウトまでと、照合の拒否を検査する。
- `mise run test-conformance` の RP-Initiated Logout 正常系で、スイートへの復帰と `prompt=none` の結果を確かめる。

## リスク

移行の扱いで既存 RP の復帰を壊したり、戻り先を広げたりする可能性がある。
旧データと新規登録の両方で、許可された宛先と拒否された宛先を検査する。
