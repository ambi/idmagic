---
status: completed
---

# サインインのリスクを算出してセッションに記録し、サインインポリシーで MFA の要求とブロックに使う

一次認証（パスワード、フェデレーション、Kerberos）の成功ごとにサインインのリスクを算出してログインセッションに記録する REQ-AUTHENTICATION-046 を追加した。
信号は見慣れない端末（Cookie の識別子）、見慣れないネットワーク（/24、/48）、アカウントの失敗の集中（5 回、medium）、IP の失敗の集中（10 回、high）で、水準は none、low、medium、high である。
履歴のない User は学習の対象とし、見慣れた性質はサインインの完了だけで記録して 90 日で消す。
REQ-APPLICATION-009 と REQ-APPLICATION-016 を変更し、規則に `min_sign_in_risk` の条件と `block_access` の処置を加えた。
リスクの規則の MFA は実際の第二要素だけで満たし、第二要素のない User は登録を始めずに拒否する。評価していない認証は条件を満たすものとして扱う。
TypeSpec では `SignInRiskDetected` を加え、`UserAuthenticated` の `riskScore` を `riskLevel` と `riskSignals` に置き換え、`AuthenticationFailed` から `riskScore` を除いた。
外部の IP の情報、利用者のリスク、レビュー画面は、それぞれ wi-30776、wi-76937、wi-40812 に分けた。
