---
depends_on: [wi-150-risk-based-authentication-and-adaptive-sign-in]
status: pending
authors: ["tn"]
risk: high
created_at: 2026-12-06
priority: p3
group: authentication
change_kind: feature
affected_spec:
  - { path: docs/modules/authentication/features/sign-in-risk.md, requirement: REQ-AUTHENTICATION-046 }
  - { path: docs/modules/authentication/features/password.md, requirement: REQ-AUTHENTICATION-010 }
  - { path: docs/modules/sharedsignals/features/receiver.md, requirement: REQ-SHAREDSIGNALS-019 }
  - { path: docs/modules/application/features/sign-in-policy.md, requirement: REQ-APPLICATION-009 }
---

# 漏洩した資格情報と外部の評価から利用者のリスクを持ち、サインインポリシーとパスワードの変更で扱う

## 動機

wi-150 のサインインのリスクは一回のサインインの評価であり、利用者そのものが侵害されている可能性（利用者のリスク）を持たない。
Entra ID Protection は利用者のリスクを別に持ち、漏洩した資格情報で上げ、安全なパスワードの変更で修復する（wi-150 の「既存製品との比較」、調査日 2026-12-06）。
IdMagic は資格情報の変更の時点で HIBP の Range API による照合を持つが（[パスワード](../../docs/modules/authentication/features/password.md)）、ログインの時点では照合しない。
SSF の受信は CAEP 1.0 の `risk-level-change` を `CaepEventType` に持たず、受理して無視する（REQ-SHAREDSIGNALS-019、EX-SHAREDSIGNALS-019-04）。

## 対象範囲

- 利用者のリスクの水準を User ごとに記録し、変更をイベントにする。
- ログインの成功時に、入力されたパスワードを既存の `BreachedPasswordChecker` で照合し、漏洩していれば利用者のリスクを上げる。照合は既存どおりフェイルオープンにする。
- SSF で受け取る CAEP の `risk-level-change` と RISC の `credential-compromise` を購読でき、利用者のリスクへ反映する。
- サインインポリシーの規則に利用者のリスクの条件を加え、処置にパスワードの変更の要求を加える。安全なパスワードの変更で利用者のリスクを修復する。

## 対象外

- 外部の IP の情報。[wi-30776](wi-30776-sign-in-risk-signals-from-external-ip-intelligence.md) が扱う。
- 管理者による侵害の確認と却下の画面。[wi-40812](wi-40812-risky-sign-in-review-and-confirmation.md) が扱い、この項目の利用者のリスクを使う。

## 設計

wi-150 の「改善案の扱い」は、パスワードの変更の要求をサインインのリスクの処置にしなかった。
パスワードを持つ攻撃者に変更させることになるためで、Entra でも利用者のリスクへの処置である。
この項目では、変更の要求の前に第二要素を求める（Entra の安全なパスワードの変更）。

未解決の問い（着手時に決める）：

- 利用者のリスクの水準と、時間による減衰の有無。
- 第二要素を持たない利用者に変更を求めるときの扱い。wi-150 はリスクのあるサインインでの登録を許さない。
- `risk-level-change` の送信元の信頼と、受信した水準を IdMagic の水準へ写す方法。

## 計画

1. 主要な製品の利用者のリスクの扱いを調べ、要件の差分を書く。
2. 利用者のリスクの記録とイベントを作る。
3. ログインの照合と SSF の受信を入力にする。
4. 規則の条件と、パスワードの変更の要求の処置を加える。

## タスク

- [ ] T001 [Spec] 利用者のリスク、条件、処置、修復を要件にする。
- [ ] T002 [Domain] 利用者のリスクの記録と修復を作る。
- [ ] T003 [Adapters] ログインの照合と SSF の受信を反映する。
- [ ] T004 [Acceptance] 漏洩したパスワードのログインで、第二要素の後にパスワードの変更へ進むことを観測する。

## 検証

- 受け入れのテストで、漏洩の照合、変更の要求、修復を観測する。
- SSF の受信の結合テストで、`risk-level-change` の反映を観測する。

## リスク

- ログインの時点の照合は外部の API の遅延をログインに加える。タイムアウトを短く取る。
