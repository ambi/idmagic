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
  - { path: docs/modules/oauth2/standards.md, requirement: OIDC-CORE-CODE-FLOW }
  - { path: docs/modules/oauth2/standards.md, requirement: OIDC-DISCOVERY-CONFIGURATION }
  - { path: spec/modules/oauth2/main.tsp, symbol: IdMagic.Contract.Authorize }
---

# 対応しない request object を、OIDC が定めるエラーで拒否する

## 動機

OIDC Core 1.0 は、OP が対応しない request object の受け取り方に、決まったエラーを返すことを求める（2026-11-29 に本文を読んだ）。

- §6.1: 「Should an OP not support this parameter and an RP uses it, the OP MUST return the request_not_supported error.」（`request`）
- §6.2: 「Should an OP not support this parameter and an RP uses it, the OP MUST return the request_uri_not_supported error.」（`request_uri`）
- Discovery 1.0 §3: `request_parameter_supported` を省いた既定は false、`request_uri_parameter_supported` を省いた既定は true である。

IdMagic は `request` を解析せずに黙って無視する（`backend/oauth2/internal/handlers_http/validation.go`）。
`request_uri` は PAR が発行したものだけを受け取り、それ以外を `invalid_request_uri` で拒否する（`backend/oauth2/internal/handlers_http/authorize_handler.go`）。
Discovery の文書はどちらの値も載せないので、`request_uri` の request object に対応すると宣言していることになる。
[[wi-33-protocol-conformance-ci]] の対応表で、OpenID の適合試験の `oidcc-unsigned-request-object-supported-correctly-or-rejected-as-unsupported` ほか二つに当たると分かった。

## 対象範囲

- `request` を含む認可要求を `request_not_supported` で拒否する。
- PAR が発行したものでない `request_uri` を `request_uri_not_supported` で拒否するかを、RFC 9126 の `invalid_request_uri` との関係を読んで決める。
- Discovery の文書に `request_parameter_supported: false` と `request_uri_parameter_supported` の値を載せる。

## 対象外

- request object（JAR）への対応。[[wi-293-request-object-jar-and-jarm-signed-authorization-messages]] が扱い、対応したらこの項目の拒否を置き換える。

## 設計

エラーは、`redirect_uri` を安全に確定できるときだけリダイレクトで返す既存の規則に従う。

## タスク

- [ ] T001 [Spec] 宣言と TypeSpec の説明を書き直す。
- [ ] T002 [Acceptance] `request` を含む認可要求がコードを返すことで RED を確かめる。
- [ ] T003 [App] 拒否と Discovery の宣言を実装する。
- [ ] T004 [Verify] 差分から選んだ検査を実行する。

## 検証

- `testing_stack` のブラウザーの流れで、`request` と PAR 以外の `request_uri` のそれぞれが条文のエラーを返すテスト。
- `mise run verify-changed`。

## リスク

`request` を黙って無視する今の振る舞いに頼るクライアントがあれば、拒否すると動かなくなる。
初回公開の前なので互換性の告知は要らない。
