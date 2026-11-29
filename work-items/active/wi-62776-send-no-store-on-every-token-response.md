---
status: pending
authors: [tn]
risk: low
risk_notes: |
  キャッシュの指示だけの変更で、応答の本文と状態は変えない。中間のプロキシが付けた別の Cache-Control と重ならないことを確かめる。
created_at: 2026-11-29
priority: p2
group: spec-conformance
depends_on: []
change_kind: bugfix
affected_spec:
  - { path: spec/modules/oauth2/main.tsp, symbol: IdMagic.Contract.Token }
  - { path: docs/modules/oauth2/features/token.md, requirement: REQ-OAUTH2-021 }
---

# トークンエンドポイントの応答に Cache-Control: no-store を付ける

## 動機

2026-11-29 に [[wi-56538-run-the-openid-conformance-suite-on-demand]] で、OpenID Foundation の適合試験スイートの `oidcc-refresh-token` が `CheckTokenEndpointCacheHeaders` で失敗した（`token endpoint response does not contain 'cache-control' header`）。
RFC 6749 §5.1 は、トークンや資格情報を含む応答に `Cache-Control: no-store` を MUST で求める。

`dispatchToken`（`backend/oauth2/internal/handlers_http/token_handler.go`）は各グラントの成功を `c.JSON` で書き、`Cache-Control` を付けない。
TypeSpec の `TokenSuccess_200` にもこのヘッダーがない（ほかの資格情報の応答は `cacheControl: "no-store"` を宣言している）。

## 対象範囲

- トークンエンドポイントのすべてのグラントの成功の応答と、エラーの応答に `Cache-Control: no-store` を付ける。
- TypeSpec の `TokenSuccess_200` とエラーの応答にヘッダーを宣言する。
- グラントごとにヘッダーを確かめるテストを置く。

## 対象外

- トークンエンドポイント以外の応答。必要なら別に起票する。

## タスク

- [ ] T001 [Spec] TypeSpec と、該当する要件か標準の宣言を更新する。
- [ ] T002 [App] RED と GREEN。
- [ ] T003 [Verify] 差分から選んだ検査を実行する。

## 検証

- 認可コード、リフレッシュトークン、クライアントクレデンシャル、トークン交換の各グラントの応答が `Cache-Control: no-store` を持つこと。
