---
depends_on: [wi-150-risk-based-authentication-and-adaptive-sign-in]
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

# 運用者が用意した IP の情報から、国、ASN、匿名の IP、ありえない移動をサインインのリスクの信号に加える

## 動機

wi-150 はサインインのリスクを、外部のデータを使わない信号（見慣れない端末、見慣れないネットワーク、失敗の集中）だけで算出する。
Entra ID Protection、Okta、Auth0、authentik は、国、ASN、匿名の IP、ありえない移動を主要な信号に持つ（wi-150 の「既存製品との比較」、調査日 2026-12-06）。
`UserAuthenticated` と `AuthenticationFailed` は `countryCode` の欄を持つが、値を埋める仕組みがない（`spec/modules/authentication/models.tsp`）。

## 対象範囲

- MMDB 形式の国と ASN のデータベース（DB-IP Lite、IPinfo Lite、MaxMind GeoLite2）を、運用者が配置したファイルから読むポートと実装を加える。IdMagic はデータを同梱も再配布もしない。
- 見慣れない国の信号と、ありえない移動の信号を加える。ありえない移動は City の緯度経度を持つデータがあるときだけ算出する。
- Tor の出口の一覧を定期に取り込み、匿名の IP の信号を加える。商用の VPN、プロキシのデータベースは同じ MMDB のポートで読めるようにする。
- `UserAuthenticated` と `AuthenticationFailed` の `countryCode` を埋める。
- データの帰属の表示（CC BY 4.0、CC BY-SA 4.0）を管理コンソールに出す。

## 対象外

- IP の評判（CrowdSec、AbuseIPDB）。API の遅延と回数の上限、ブロックリストの利用条件が未確認なので保留する。着手時に調べ、採るなら別の項目にする。
- 利用者のリスク。[wi-76937](wi-76937-user-risk-from-leaked-credentials-and-caep.md) が扱う。
- レビュー画面。[wi-40812](wi-40812-risky-sign-in-review-and-confirmation.md) が扱う。

## 設計

wi-150 の「外部連携の候補」の表が候補と条件を記録している。
算出は信号の集合から水準を決める純粋な計算なので、この項目は信号の種類と、`SignInRiskInput` へ渡す入力を足す。

未解決の問い（着手時に決める）：

- 各信号の水準。Entra は匿名の IP とありえない移動を中、悪意のある IP を高とする。
- データの読み込みの失敗の扱い。wi-150 は自前の DB の読み取りの失敗でログインを拒否するが、外部のデータは古さと欠落があり得るので、信号を出さずに続けるか（フェイルオープン）を比べる。
- 学習の対象（履歴のない User）での国の信号の扱い。

## 計画

1. 信号と水準、読み込みの失敗の扱いを、主要な製品を調べて決め、要件の差分を書く。
2. MMDB の読み込みのポートを作り、国と ASN、ありえない移動の信号を加える。
3. Tor の出口の一覧の取り込みと、匿名の IP の信号を加える。
4. 管理コンソールに帰属の表示を加える。

## タスク

- [ ] T001 [Spec] 信号、水準、失敗の扱いを要件にする。
- [ ] T002 [Adapters] MMDB の読み込みと Tor の出口の一覧の取り込みを実装する。
- [ ] T003 [Domain] 国、ありえない移動、匿名の IP の信号を `AssessSignInRisk` に加える。
- [ ] T004 [UI] 帰属の表示を加える。

## 検証

- 信号の算出を単体テストで、境界の距離と時間を含めて固定する。
- MMDB のテスト用のファイルで、読み込みと失敗の扱いを固定する。

## リスク

- データの更新が止まると、国と匿名の IP の判定が古くなる。
- GeoLite2 は再配布の条件があるので、運用者が取得する手順を文書にする。
