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
  - { path: docs/modules/signing-keys/features/separation.md, requirement: REQ-SIGNINGKEYS-004 }
  - { path: docs/modules/signing-keys/features/lifecycle.md, requirement: REQ-SIGNINGKEYS-001 }
---

# 最初の署名より前に取得した JWKS にも、署名に使う鍵を載せる

## 動機

2026-12-01 の棚卸しで p1 に上げた。
適合試験で、初回に取得した JWKS に鍵がなく、その後に発行した ID トークンを検証できないことを確認している。
予防的な改善ではなく、RP が認証結果を受け取れない既存経路の欠陥として扱う。

2026-11-29 に [[wi-56538-run-the-openid-conformance-suite-on-demand]] で、起動したばかりの IdMagic（メモリーの永続化）に OpenID Foundation の適合試験スイートを当てた。
最初の試験（`oidcc-server`）が discovery の後に取得した JWKS は `{"keys":[]}` で、その後に発行された ID トークンを `ValidateIdTokenSignature` が検証できなかった（`server JWKS does not contain a key with the correct kid`）。
後の試験は JWKS を取り直して通った。

`handleJWKS`（`backend/signingkeys/internal/handlers_http/routes.go`）は保存済みの公開鍵だけを返し、テナントの署名鍵は最初の署名のときに作られるとみられる。
JWKS をキャッシュする RP は、最初の署名の前に取得した空の集合を持ち続け、ID トークンを検証できない。

## 対象範囲

- 署名鍵がまだないテナントの JWKS の取得で、何を返すかを決めて要件にする（取得の時点で鍵を作る、テナントの作成か起動の時点で作る、など）。
- 主要な製品（Keycloak のレルム作成時の鍵、node-oidc-provider の設定時の鍵）の扱いを比べて決める。
- 鍵がまだない状態からの JWKS の取得と、その後の ID トークンの検証のテストを置く。

## 対象外

- ID トークンの署名のアルゴリズム。[[wi-19032-decide-rs256-for-oidc-id-tokens]] が扱う。

## 計画

1. 鍵を作る時点のコードを読み、鍵がない状態に入る経路（新しいテナント、メモリーの永続化の起動）を確かめる。
2. 製品を比べ、要件を書いてから実装する。

## タスク

- [ ] T001 [Research] 鍵を作る時点と、製品の扱いを確かめる。
- [ ] T002 [Spec] 鍵のないテナントの JWKS の要件を書く。
- [ ] T003 [App] RED と GREEN。
- [ ] T004 [Verify] 差分から選んだ検査を実行する。

## 検証

- 新しいテナントで、最初の署名の前に取得した JWKS で、その後の ID トークンを検証できること。

## リスク

鍵を早く作ると、使われないテナントにも鍵が残る。
