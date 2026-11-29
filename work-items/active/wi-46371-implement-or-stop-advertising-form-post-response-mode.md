---
status: pending
authors: [tn]
risk: medium
created_at: 2026-11-29
priority: p2
group: spec-conformance
depends_on: []
change_kind: bugfix
affected_spec:
  - { path: docs/modules/oauth2/features/protocol-endpoints.md, requirement: REQ-OAUTH2-014 }
  - { path: docs/modules/oauth2/standards.md, requirement: OIDC-DISCOVERY-CONFIGURATION }
  - { path: spec/modules/oauth2/models.tsp, symbol: IdMagic.Contract.DiscoveryDocument }
  - { path: spec/modules/oauth2/main.tsp, symbol: IdMagic.Contract.Authorize }
---

# discovery が広告する form_post の応答を実装するか、広告から外す

## 動機

2026-11-29 に wi-62541 の着手で、次を確かめた。

- discovery の `response_modes_supported` は `["query", "form_post"]` を返す（`backend/shared/spec/discovery.go:52`）。
- `/authorize` は `response_mode` を読まない。`spec.ResponseModeFormPost` は列挙の定義（`backend/shared/spec/enums.go`）にしかなく、`AuthorizeParameters` にも `response_mode` がない。
- そのため、`response_mode=form_post` を求めたクライアントにも、成功とエラーの応答をクエリで返す。

広告を信じて `form_post` を選ぶ RP は、コールバックで POST の本文を待つので、クエリで返る認可コードやエラーを読めない。
OAuth 2.0 Form Post Response Mode の実装を前提にした広告であり、どちらかに揃える必要がある。

## 対象範囲

- `form_post` を実装するか、`response_modes_supported` から外すかを、主要な製品の扱いと IdMagic の利用者（SPA ではない RP、FAPI の要件）から決める。
- 実装する場合は、成功の応答と、wi-62541 が定めた `redirect_uri` の確定後のエラーの両方を、自動送信の HTML フォームで返す。`state` と `iss` を含める。応答の CSP と `Cache-Control` を決める。
- 外す場合は、discovery と TypeSpec の `ResponseMode` の扱い、未対応の `response_mode` を受けたときの拒否を決める。
- 選んだ側の要件、TypeSpec、テストを更新する。

## 対象外

- JARM（`jwt`、`query.jwt`、`form_post.jwt`）。[[wi-293-request-object-jar-and-jarm-signed-authorization-messages]] が扱う。
- `fragment` の応答。IdMagic は Implicit と Hybrid を提供しないので、`code` の応答に要らない。

## 設計

### 既存製品との比較

起票時点では、一般に知られた扱い（Keycloak、Auth0、Okta、node-oidc-provider はいずれも `form_post` に対応する）だけを前提にしている。
着手時に各製品の公式文書と OSS の実装を読み、`form_post` のエラー応答、CSP、未知の `response_mode` の扱いを比べて、この節を書き直す。

### 未解決の問い

- 実装と広告の取り下げのどちらを採るか。OIDC の認定の basic の計画は `form_post` を求めないが、form_post の計画（`oidcc-formpost-basic-certification-test-plan`）がある。
- 未知の `response_mode` を受けたとき、拒否するか、`query` として扱うか。

## タスク

- [ ] T001 [Research] 主要な製品の `form_post` と未知の `response_mode` の扱いを読み、方針を決める。
- [ ] T002 [Spec] 選んだ側の要件、TypeSpec、標準の宣言を更新する。
- [ ] T003 [App] 実装または広告の取り下げと、その RED と GREEN。
- [ ] T004 [Verify] 差分から選んだ検査を実行する。

## 検証

- discovery が広告する `response_modes_supported` の各値で、成功とエラーの応答がその形で返ること。
- 広告しない `response_mode` の扱いが要件どおりであること。
- 実装を選んだ場合は、`oidcc-formpost-basic-certification-test-plan` を `infra/conformance/plans.txt` に足し、`mise run test-conformance` で最後まで実行する。

## リスク

`form_post` の応答は HTML を返すので、CSP と、応答の本文に入れる値のエスケープを誤ると XSS になる。
