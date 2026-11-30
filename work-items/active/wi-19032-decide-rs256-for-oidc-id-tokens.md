---
status: pending
authors: [tn]
risk: medium
created_at: 2026-11-29
priority: p1
group: spec-conformance
depends_on: []
change_kind: bugfix
affected_spec:
  - { path: docs/modules/oauth2/standards.md, requirement: RFC7518-SIGNATURE-ALGORITHMS }
  - { path: docs/modules/oauth2/standards.md, requirement: OIDC-CORE-ID-TOKEN }
  - { path: docs/modules/oauth2/standards.md, requirement: OIDC-DISCOVERY-CONFIGURATION }
  - { path: docs/modules/oauth2/standards.md, requirement: RFC7591-REGISTER }
  - { path: spec/modules/oauth2/models.tsp, symbol: IdMagic.Contract.ClientRegistrationRequest }
---

# OIDC が必須とする RS256 の ID トークンの扱いを決める

## 動機

2026-12-01 の棚卸しで p1 に上げた。
OIDC の必須の署名方式と Discovery および登録のデフォルトに実装が反し、適合試験も失敗している。
対応方法の判断は必要だが、判断が残ることだけを理由に規範への違反の是正を後回しにしない。

`docs/modules/oauth2/standards.md` の `RFC7518-SIGNATURE-ALGORITHMS` は、ID トークンの署名を PS256 または ES256 に限る。
Discovery の文書は `id_token_signing_alg_values_supported` に `["PS256", "ES256"]` を返す（`backend/shared/spec/discovery.go`）。
動的登録は `id_token_signed_response_alg` を読まず、要求された値によらず PS256 で発行する（`spec/modules/oauth2/models.tsp` の `ClientRegistrationRequest` の説明）。

これは次の条文と食い違う（2026-11-29 に本文を読んだ）。

- OIDC Core 1.0 §15.1: 「OPs MUST support signing ID Tokens with the RSA SHA-256 algorithm (an alg value of RS256)」。例外は、ID トークンをトークンエンドポイントだけから返し、かつクライアントに `none` の登録だけを許す OP である。
- Discovery 1.0 §3 の `id_token_signing_alg_values_supported`: 「The algorithm RS256 MUST be included.」
- Registration 1.0 §2 の `id_token_signed_response_alg`: 「The default, if omitted, is RS256.」

PS256 に限ったのは FAPI 2.0 Security Profile に合わせるためである。
FAPI 2.0 のクライアント（`fapi_profile` が `fapi_2_security_profile`）と、そうでない OIDC のクライアントを同じ規則で扱っている。
[[wi-33-protocol-conformance-ci]] の対応表で、OpenID の適合試験の `oidcc-idtoken-signature` と `oidcc-idtoken-unsigned` に当たると分かった。

## 対象範囲

- FAPI 2.0 でない OIDC のクライアントに RS256 の ID トークンを発行するかを決め、`RFC7518-SIGNATURE-ALGORITHMS` と OIDC の宣言を書き直す。
- 発行するなら、Discovery の宣言、登録の `id_token_signed_response_alg` の受け入れと拒否（`invalid_client_metadata`）、署名の鍵の用途を決めて実装する。
- 発行しないなら、OIDC Core §15.1 からの逸脱を宣言と決定の記録に書き、理由を残す。

## 対象外

- FAPI 2.0 のクライアントの署名方式。FAPI 2.0 は RS256 を許さないので変えない。
- ID-JAG の署名。専用の RS256 の鍵を持つ（`docs/modules/signing-keys/decisions.md` の「ID-JAG の署名に専用の RS256 の鍵を使う」）。

## 設計

ID-JAG は、受け入れ側に PS256 を期待できないので RS256 の鍵を別の用途で持つと決めた。
同じ判断が OIDC の RP にも当てはまるかを、主要な OP（Keycloak、Entra ID、Okta、Auth0）の既定の ID トークンの署名方式と、RP のライブラリの対応状況から調べてから決める。

## 計画

1. 主要な OP と RP のライブラリの扱いを調べ、既存製品との比較を書く。
2. 方針を利用者に諮り、`spec-change` で宣言を書き直す。
3. 決めた方針を実装する。

## タスク

- [ ] T001 [Research] 主要な OP と RP のライブラリの扱いを調べる。
- [ ] T002 [Spec] 方針を決め、宣言を書き直す。
- [ ] T003 [App] 方針を実装する。
- [ ] T004 [Verify] 差分から選んだ検査を実行する。

## 検証

- 方針に応じて、Discovery の文書、登録の応答、発行した ID トークンの `alg` を HTTP の境界で確かめるテスト。
- `mise run verify-changed`。

## リスク

RS256 を足すと、FAPI 2.0 のクライアントに RS256 を誤って使う経路ができうる。
クライアントの種類ごとに許す方式を一か所で決める。
