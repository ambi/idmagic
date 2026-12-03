---
status: pending
authors: [tn]
risk: medium
risk_notes: 上流 ID トークンの受理条件を変えるため、正常なトークンを受理する対照も確認する。
reversibility: reversible
created_at: 2026-12-04
priority: p1
group: spec-conformance
depends_on: []
change_kind: bugfix
affected_spec:
  - { path: docs/modules/authentication/features/federation.md, requirement: REQ-AUTHENTICATION-001 }
  - { path: docs/modules/authentication/standards.md, requirement: OIDC-CORE-CODE-FLOW }
---

# 上流の OIDC ID トークンに発行時刻がなければサインインを拒否する

## 動機

固定版 release-v5.3.5 の Basic RP 計画にある `oidcc-client-test-missing-iat` で、IdMagic が `iat` のない ID トークンを受理し、利用者としてアカウントポータルを開けた。
スイートは UserInfo 要求が来ないことで拒否を推定するため、ブラウザーでセッションの成立を確認して欠陥を見つけた。
OIDC Core は ID トークンに数値の `iat` を要求する。 [OpenID Connect Core §2](https://openid.net/specs/openid-connect-core-1_0.html#IDToken)

## 対象範囲

- 上流の OIDC ID トークンの `iat` が欠けているか数値でない場合にコールバックを拒否する。
- Basic RP のブラウザー判定の例外を外し、コールバックの拒否と未認証を確認する。

## 対象外

- 発行時刻と現在時刻との差の上限を決めること。 [OpenID Connect Core §3.1.3.7](https://openid.net/specs/openid-connect-core-1_0.html#IDTokenValidation)
- 上流の UserInfo の取り込みと、OIDC 以外のフェデレーションの変更。

## 設計

2026-12-04 に OpenID Connect Core の本文 §2 と §3.1.3.7、および固定版スイートの `OIDCCClientTestMissingIatInIdToken` を確認した。
上流の ID トークンの検証時に必須クレームの存在と型を確かめる。
ほかの JWT 用途では `iat` の要件が異なるため、適用範囲を ID トークンに限定する。

## タスク

- [ ] T001 [Test] 有効な署名を持つ対照と、`iat` が欠けるか数値でない ID トークンでコールバックの結果を確かめる。
- [ ] T002 [Fix] 上流の ID トークンを検証する処理で、不正な `iat` を拒否する。
- [ ] T003 [Conformance] ブラウザー判定の例外を外し、Basic RP の計画を実行する。

## 検証

- 拒否したコールバックが 401 と `federation_failed` を返し、ログインセッションと外部の関連付けを作らないことを確かめる。
- `mise run test-conformance -- --rerun 8` で、`oidcc-client-test-missing-iat` がブラウザーで拒否されたと判定されることを確かめる。
