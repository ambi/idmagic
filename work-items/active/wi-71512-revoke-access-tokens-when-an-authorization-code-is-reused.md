---
status: pending
authors: [tn]
risk: medium
risk_notes: |
  失効の範囲を広げるので、再利用を誤検出すると正当な利用者のアクセストークンが使えなくなる。失効の一覧の保持期間がアクセストークンの寿命より短いと、失効が途中で外れる。
created_at: 2026-11-29
priority: p0
group: spec-conformance
depends_on: []
change_kind: bugfix
affected_spec:
  - { path: docs/modules/oauth2/features/authorization.md, requirement: REQ-OAUTH2-005 }
  - { path: docs/modules/oauth2/features/token.md, requirement: REQ-OAUTH2-020 }
---

# 認可コードの再利用で、そのコードから発行したアクセストークンも失効させる

## 動機

2026-12-01 の棚卸しで p0 に上げた。
適合試験で、認可コードの再利用を検出した後にも発行済みアクセストークンが使えることを確認しており、失効の安全性の欠陥である。
未リリースでも、認証や委譲を広げる前に修正する。

2026-11-29 に [[wi-56538-run-the-openid-conformance-suite-on-demand]] で、OpenID Foundation の適合試験スイートの `oidcc-codereuse-30seconds` が警告を出した。
コードを交換してアクセストークンを受け取り、30 秒後に同じコードを再び交換すると、IdMagic は `invalid_grant` で拒否したが、最初のアクセストークンで UserInfo をまだ呼べた（`EnsureHttpStatusCodeIs4xx`）。

REQ-OAUTH2-005 は「引き換え済みの認可コードの交換を受けた場合、…そのコードから発行したファミリーのトークンをすべて失効させ」と定め、RFC 6749 §4.1.2 も、可能なら発行したトークンを失効させるべき（SHOULD）とする。
UserInfo は失効の一覧（`AccessTokenDenylist`）に載ったアクセストークンを拒否する（`backend/oauth2/internal/handlers_http/userinfo_handler.go`）ので、再利用の検出がアクセストークンを一覧に載せていないとみられる。

## 対象範囲

- 再利用の検出が失効させるトークンの範囲（リフレッシュトークン、アクセストークン）をコードで確かめる。
- アクセストークンを含めていなければ、`jti` を失効の一覧に載せ、UserInfo とイントロスペクションで拒否されるようにする。
- 要件の「ファミリーのトークン」がアクセストークンを含むことを明記し、テストで固定する。

## 対象外

- リフレッシュトークンのローテーションでの再利用の検出。既存の要件のまま扱う。

## タスク

- [ ] T001 [Research] 再利用の検出が失効させる範囲をコードで確かめる。
- [ ] T002 [Spec] 要件の文言を必要に応じて明確にする。
- [ ] T003 [App] RED と GREEN。
- [ ] T004 [Verify] 差分から選んだ検査を実行する。

## 検証

- コードを再利用した後、最初の交換で発行したアクセストークンで UserInfo を呼ぶと `invalid_token` になること。
