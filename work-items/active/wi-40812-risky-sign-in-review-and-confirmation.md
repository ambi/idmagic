---
depends_on: [wi-150-risk-based-authentication-and-adaptive-sign-in, wi-76937-user-risk-from-leaked-credentials-and-caep]
status: pending
authors: ["tn"]
risk: medium
created_at: 2026-12-06
priority: p3
group: authentication
change_kind: feature
affected_spec:
  - { path: docs/modules/authentication/features/sign-in-risk.md, requirement: REQ-AUTHENTICATION-046 }
  - { path: spec/modules/authentication/models.tsp, symbol: SignInRiskDetected }
---

# リスクのあるサインインを管理者が一覧し、安全の確認と侵害の確認で処置できるようにする

## 動機

wi-150 は `SignInRiskDetected` を発行し、管理者は監査の検索で種別により一覧できる。
しかし、誤検知を安全と確認して見慣れた性質に加える操作と、侵害を確認してセッションを終わらせる操作がない。
Entra ID Protection は、リスクのあるサインインの一覧と、安全の確認、侵害の確認、リスクの却下を持つ（wi-150 の「既存製品との比較」、調査日 2026-12-06）。

## 対象範囲

- 管理コンソールに、リスクのあるサインインの一覧（水準、信号、日時、IP、User-Agent）を加える。
- 安全の確認で、そのサインインの端末とネットワークを利用者の見慣れた性質に加える。
- 侵害の確認で、利用者のセッションを終わらせ、利用者のリスクを高にする。
- 確認の操作をイベントにする。

## 対象外

- 利用者のリスクそのものの導入。[wi-76937](wi-76937-user-risk-from-leaked-credentials-and-caep.md) が扱い、この項目はそれに依存する。
- 外部の IP の情報。[wi-30776](wi-30776-sign-in-risk-signals-from-external-ip-intelligence.md) が扱う。

## 設計

安全の確認は、`SignInRiskDetected` の記録から端末とネットワークのハッシュを再計算できる必要がある。
wi-150 は端末の識別子を記録しないので、確認の対象を引けるよう、セッションの ID から見慣れた性質のハッシュを引く方法を着手時に決める。

未解決の問い（着手時に決める）：

- 一覧の保持期間。監査の記録と揃えるか。
- 本人による確認（「これは自分です」の通知への応答）を含めるか。

## 計画

1. 主要な製品のレビュー画面と操作を調べ、要件の差分を書く。
2. 一覧の API と画面を作る。
3. 安全の確認と侵害の確認を作る。

## タスク

- [ ] T001 [Spec] 一覧と確認の操作を要件と TypeSpec にする。
- [ ] T002 [Adapters] 確認の対象の性質を引けるように記録を加える。
- [ ] T003 [UI] 一覧と確認の画面を作る。
- [ ] T004 [Acceptance] 安全の確認の後に同じ端末からのサインインがリスクなしになることを観測する。

## 検証

- 受け入れのテストで、安全の確認と侵害の確認の結果を観測する。

## リスク

- 安全の確認は攻撃者の端末を見慣れたものにし得るので、確認する管理者の権限と監査を厳しくする。
