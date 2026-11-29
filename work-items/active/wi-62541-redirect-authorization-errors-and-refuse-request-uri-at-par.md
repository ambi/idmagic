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
  - { path: docs/modules/oauth2/features/authorization.md, requirement: REQ-OAUTH2-005 }
  - { path: docs/modules/oauth2/features/authorization.feature.md, requirement: EX-OAUTH2-005-03 }
  - { path: docs/modules/oauth2/standards.md, requirement: RFC6749-AUTHORIZATION-CODE }
  - { path: docs/modules/oauth2/standards.md, requirement: RFC9126-PAR }
  - { path: spec/modules/oauth2/main.tsp, symbol: IdMagic.Contract.Authorize }
  - { path: spec/modules/oauth2/main.tsp, symbol: IdMagic.Contract.PushAuthorizationRequest }
---

# 確定した redirect_uri へ認可エラーを返し、PAR の request_uri を拒否する

## 動機

wi-29789 で残した二つの不適合をまとめて扱う（2026-11-29 にコードを読んで確かめた）。

一つ目は認可エラーの返し方である。
RFC 6749 §4.1.2.1 と OIDC Core §3.1.2.6 は、`redirect_uri` が有効なら、エラーを `redirect_uri` へのリダイレクトで返すよう求める。
REQ-OAUTH2-005 と EX-OAUTH2-005-03 も、`redirect_uri` を安全に確定できればリダイレクトで返すと定める。
しかし `Authorize`（`backend/oauth2/internal/authorization/usecases/authorize.go`）が `redirect_uri` の確定後に返すエラーは、ハンドラーが 400 の JSON で書く。
該当するのは `unauthorized_client`、`invalid_scope`、PAR の必須、`prompt` の誤り、`authorization_details`、`invalid_target` などである。
リダイレクトで返すのは、wi-29789 の `request_not_supported` と `request_uri_not_supported`（`RedirectedAuthorizationError`）と、保存後の `login_required` などだけである。
`TestAuthorizationRefusesDuplicatedParametersAndBrokenPrompt` の `assertNoAuthorizationCode` は両方の形を受け入れるので、この差を検出しない。

二つ目は PAR の入力である。
RFC 9126 §2.1 は、PAR の要求に `request_uri` を含めてはならないと定める。
`handlePAR`（`backend/oauth2/internal/handlers_http/par_handler.go`）は `request_uri` をほかのパラメーターと同じく保存する。
`/authorize` が PAR の値から要求を組み直すときも、その値を使わない。

## 対象範囲

- `redirect_uri` を確定した後の `Authorize` の拒否を、`state` と発行者の識別子とともに `redirect_uri` へ返す。wi-29789 の `RedirectedAuthorizationError` を一般化する。
- ハンドラーが use case より前に返す拒否（単一値のパラメーターの重複、`max_age` などの解析）のうち、`client_id` と `redirect_uri` が一つずつで登録と一致するものを、同じくリダイレクトで返すかを決めて実装する。EX-OAUTH2-005-03 の「安全に確定できる場合」の範囲を、要件の表で明示する。
- `/par` の `request_uri` を 400 の `invalid_request` で拒否する。
- EX-OAUTH2-005-03 のテストを、確定できる場合とできない場合に分けて、それぞれの形を固定する。

## 対象外

- `request` と PAR 以外の `request_uri` の拒否は wi-29789 で済んでいる。
- request object（JAR）への対応は wi-293 が扱う。
- `invalid_client`、未登録の `redirect_uri`、`redirect_uri` の省略の拒否は、今後もリダイレクトしない。

## 設計

### 既存製品との比較

2026-11-29 に wi-29789 の調査で、各実装のコード（main）を読んだ。

| 製品 | 確定後のエラーの返し方 | PAR の `request_uri` |
| --- | --- | --- |
| node-oidc-provider（`lib/shared/authorization_error_handler.js`） | クライアントと登録済みの `redirect_uri` を確かめられれば、`InvalidRedirectUri` 以外のすべてのエラーをリダイレクトで返す | 未読 |
| Spring Authorization Server（`OAuth2AuthorizationEndpointFilter.sendErrorResponse`） | `redirect_uri` があればリダイレクトする。クライアントで確かめないまま返す経路がある | 未読 |
| Keycloak | `ErrorPageException` で画面を出す経路と、リダイレクトの経路がある | 未読 |

node-oidc-provider に合わせ、エラーの種類で分けず「確定したか」だけで返し方を決める方針を第一案とする。
Spring の確かめないままのリダイレクトは、RFC 6749 §4.1.2.1 に反するので採らない。
PAR の `request_uri` の扱いは、着手時に各製品の実装を読んで比べる。

### 未解決の問い

- 解析の前の重複したパラメーターのうち、`state` が重複したときにどの `state` を返すか。返さずに直接の 400 にするかを決める。
- `prompt=none` の `login_required` と同じく、`response_mode=form_post` の要求ではフォームの POST で返すか。現在の `authorizationErrorURL` はクエリだけを扱う。

## タスク

- [ ] T001 [Spec] REQ-OAUTH2-005 の拒否の箇条と EX-OAUTH2-005-03、RFC9126-PAR、TypeSpec の説明を更新する。
- [ ] T002 [Acceptance] 確定後の `invalid_scope` と PAR の `request_uri` で RED を確かめる。
- [ ] T003 [App] リダイレクトの経路と PAR の拒否を実装する。
- [ ] T004 [Verify] 差分から選んだ検査を実行する。

## 検証

- `testing_stack` のブラウザーの流れで、確定後の各エラーが `redirect_uri` へ `state` と `iss` とともに返り、確定できない要求がリダイレクトしないこと。
- `/par` が `request_uri` を含む要求を 400 で拒否すること。

## リスク

400 の JSON を読んでいるクライアントは、リダイレクトの応答を受けるようになる。
初回公開の前なので互換性の告知は要らない。
