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
  - { path: docs/modules/oauth2/standards.md, requirement: RFC6749-AUTHORIZATION-CODE }
  - { path: spec/modules/oauth2/main.tsp, symbol: IdMagic.Contract.Authorize }
---

# 認可エンドポイントで POST の認可要求を受け付ける

## 動機

OIDC Core 1.0 §3.1.2.1 は「Authorization Servers MUST support the use of the HTTP GET and POST methods defined in RFC 2616 at the Authorization Endpoint.」と定め、POST では本文をフォームの形式で送る（2026-11-29 に本文を読んだ）。
IdMagic の `/authorize` は GET だけを登録している（`backend/oauth2/internal/handlers_http/routes.go`）。
POST の認可要求は経路に届かない。
[[wi-33-protocol-conformance-ci]] の対応表で、OpenID の適合試験の `oidcc-ensure-post-request-succeeds` に当たると分かった。

## 対象範囲

- `IdMagic.Contract.Authorize` に POST を足し、`application/x-www-form-urlencoded` の本文を GET の問い合わせと同じ規則で解析する。
- PAR の `request_uri`、`prompt=none` のエラーの応答、ログインと同意への遷移が、GET と同じ結果になることを確かめる。
- 前段の Caddy（`frontend/Caddyfile`）とゲートウェイの経路の宣言が POST を通すかを確かめる。

## 対象外

- `/authorize/resume` などの派生の経路。条文が求めるのは認可エンドポイントである。

## 設計

GET と POST で解析と判定を分けない。
本文と問い合わせの両方に値がある POST をどう扱うかは、主要な OP の扱いを調べてから決める。

## タスク

- [ ] T001 [Spec] TypeSpec に POST を足す。
- [ ] T002 [Acceptance] POST の認可要求がコードを返さないことで RED を確かめる。
- [ ] T003 [App] 経路と解析を足す。
- [ ] T004 [Verify] 差分から選んだ検査を実行する。

## 検証

- `testing_stack` のブラウザーの流れで、POST の認可要求から認可コードの交換までを通すテスト。
- `mise run verify-changed`、`mise run check-contract-drift`。

## リスク

POST の本文には CSRF の対策の議論が伴う。
認可要求そのものは利用者の資格情報を伴わないので GET と同じ扱いで足りるはずだが、同意の画面の扱いを確かめる。
