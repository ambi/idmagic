---
status: pending
authors: [tn]
risk: low
risk_notes: |
  キャッシュの指示だけの変更で、応答の本文と状態は変えない。Discovery と JWKS はキャッシュさせるべき応答なので、指示を付けない。
created_at: 2026-11-29
priority: p2
group: spec-conformance
depends_on: []
change_kind: bugfix
affected_spec:
  - { path: docs/modules/oauth2/standards.md, requirement: RFC7591-REGISTER }
  - { path: docs/modules/oauth2/standards.md, requirement: OIDC-CORE-USERINFO }
  - { path: docs/modules/oauth2/standards.md, requirement: RFC8628-DEVICE-AUTHORIZATION }
  - { path: docs/modules/oauth2/standards.md, requirement: CIBA-CORE-BACKCHANNEL-REQUEST }
  - { path: docs/modules/oauth2/standards.md, requirement: RFC9126-PAR }
  - { path: docs/modules/oauth2/standards.md, requirement: RFC7662-INTROSPECT }
  - { path: docs/modules/oauth2/standards.md, requirement: RFC7009-REVOCATION-ENDPOINT }
  - { path: spec/modules/oauth2/main.tsp, symbol: IdMagic.Contract.RegisterClient }
  - { path: spec/modules/oauth2/main.tsp, symbol: IdMagic.Contract.UserInfo }
  - { path: spec/modules/oauth2/main.tsp, symbol: IdMagic.Contract.PostUserInfo }
  - { path: spec/modules/oauth2/main.tsp, symbol: IdMagic.Contract.DeviceAuthorization }
  - { path: spec/modules/oauth2/main.tsp, symbol: IdMagic.Contract.BackchannelAuthenticate }
  - { path: spec/modules/oauth2/main.tsp, symbol: IdMagic.Contract.PushAuthorizationRequest }
  - { path: spec/modules/oauth2/main.tsp, symbol: IdMagic.Contract.Introspect }
  - { path: spec/modules/oauth2/main.tsp, symbol: IdMagic.Contract.Revoke }
---

# 資格情報を返す OAuth2 の入口の応答をキャッシュさせない

## 動機

[[wi-62776-send-no-store-on-every-token-response]] は `/token` の全応答に `Cache-Control: no-store` と `Pragma: no-cache` を付けた。
資格情報や利用者の情報を返すほかのプロトコルの入口は、2026-11-29 の時点でどちらも付けていない（`backend/oauth2/internal/handlers_http` の `rg -i 'cache-control'` が、これらのハンドラーに当たらない）。

- `/register` は `client_secret` を返す。
- `/userinfo` は GET でも呼べ、利用者の属性を返す。共有キャッシュは `Authorization` 付きの要求の応答を保存しないが、ブラウザーのキャッシュは保存し得る。
- `/device_authorization` の `device_code` と `/bc-authorize` の `auth_req_id` は、ポーリングでトークンを得る資格情報である。
- `/par` の `request_uri`、`/introspect` のトークンのメタデータ、`/revoke` の空の応答は機微さが低いが、付ける費用はない。

## 対象範囲

- `/register`、`/userinfo`（GET と POST）、`/device_authorization`、`/bc-authorize`、`/par`、`/introspect`、`/revoke` の成功とエラーのすべての応答に、`Cache-Control: no-store` と `Pragma: no-cache` を付ける。
- 標準の宣言と TypeSpec の応答にヘッダーを宣言する。
- 入口ごとにヘッダーを確かめるテストを置く。

## 対象外

- `/.well-known/openid-configuration`、`/.well-known/oauth-authorization-server`、JWKS。公開の情報で、キャッシュさせるべきである。
- `/authorize` と `/end_session` のリダイレクトと画面。ブラウザーの遷移であり、扱いが別である。
- 既に `no-store` を付けている `/resource-access/*` とホスト型 MCP。

## 設計

### 規範の調査

2026-11-29 に各標準の原文（RFC は rfc-editor.org のテキスト、OpenID は openid.net の HTML）を読んだ。

| 入口 | 規範の文 | 例の応答 |
|---|---|---|
| `/register` | なし | RFC 7591 §3.2.1（non-normative と明記）：`no-store` と `Pragma: no-cache` |
| `/userinfo` | なし | なし |
| `/device_authorization` | なし | RFC 8628 §3.2：`no-store` |
| `/bc-authorize` | なし | CIBA Core §7.3（non-normative）：`no-store` |
| `/par` | なし | RFC 9126 §2.2 と §2.3：成功と 400 で `no-cache, no-store` |
| `/introspect` | HTTP のキャッシュ指示はない。保護リソースが応答を保存してよく（MAY）、`exp` を超えて使わない（MUST NOT） | なし |
| `/revoke` | なし | なし |

規範の MUST は RFC 6749 §5.1 と OIDC Core §3.1.3.3 のトークン応答だけにある。
IdMagic は、例が示す扱いを、資格情報か利用者の情報を返すすべての入口へ広げる。

### 既存製品との比較

2026-11-29 に GitHub の各リポジトリの main のコードの該当箇所を読んだ。

- Ory fosite：`WriteDeviceResponse`、`WritePushedAuthorizeResponse`、`WritePushedAuthorizeError`、`WriteIntrospectionResponse`、`WriteIntrospectionError`、`WriteRevocationResponse` のすべてが `Cache-Control: no-store` と `Pragma: no-cache` を `Set` する。
- Keycloak：UserInfo（`UserInfoEndpoint.setNoCacheHeaders`）はトークンと同じく `no-store` と `Pragma: no-cache`、デバイス認可は `no-store, must-revalidate, max-age=0` を付ける。CIBA とイントロスペクションは RESTEasy の `@NoCache` に任せ、PAR はエンドポイントのコードに指示が見当たらない。

IdMagic は fosite に揃え、すべての入口に同じ二つの値を付ける。
入口ごとに値を変える理由がなく、`/token` と同じ値にすれば検査も一つで済む。

### 標準の宣言

各標準の節に、その入口の行を一つずつ加える。
`Adoption` は、その入口を宣言する既存の行に揃える。

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC7591-NO-STORE | optional | MUST | 登録エンドポイントは、成否を問わず、すべての応答に `Cache-Control: no-store` と `Pragma: no-cache` を付ける。 |
| OIDC-CORE-USERINFO-NO-STORE | required | MUST | UserInfo エンドポイントは、GET と POST の成否を問わず、すべての応答に `Cache-Control: no-store` と `Pragma: no-cache` を付ける。 |
| RFC8628-NO-STORE | optional | MUST | デバイス認可エンドポイントは、成否を問わず、すべての応答に `Cache-Control: no-store` と `Pragma: no-cache` を付ける。 |
| CIBA-CORE-NO-STORE | optional | MUST | バックチャネル認証エンドポイントは、成否を問わず、すべての応答に `Cache-Control: no-store` と `Pragma: no-cache` を付ける。 |
| RFC9126-NO-STORE | optional | MUST | PAR エンドポイントは、成否を問わず、すべての応答に `Cache-Control: no-store` と `Pragma: no-cache` を付ける。 |
| RFC7662-NO-STORE | required | MUST | イントロスペクションエンドポイントは、成否を問わず、すべての応答に `Cache-Control: no-store` と `Pragma: no-cache` を付ける。保護リソースが応答を手元に保存することは妨げない。 |
| RFC7009-NO-STORE | required | MUST | 失効エンドポイントは、成否を問わず、すべての応答に `Cache-Control: no-store` と `Pragma: no-cache` を付ける。 |

一つの横断の要件にまとめる案は採らない。
入口はそれぞれ別の標準が定め、標準ごとの行にすれば、その標準の適合を読む人が一か所で確かめられる。

### 実装

`handlers_http` に、二つのヘッダーを `Set` してから次のハンドラーを呼ぶルートのミドルウェア `forbidCaching` を置き、対象の入口と `/token` のルートの登録に付ける。
ハンドラーより前に働くので、成功、`writeOAuthError`、レート制限の 429、Echo のエラー処理へ返す経路のすべてが同じヘッダーを持つ。
`/token` も同じミドルウェアへ移し、`handleToken` の中の付与を除く。
仕組みを一つにすれば、入口を足すときに付け方を選ぶ必要がない。

各ハンドラーの中で付ける案は採らない。
ハンドラーには早期の `return` が多く、`/token` の修正と同じ理由で、書き忘れた経路だけ指示が消える。

### 仕様の漏れの分類

- 同じ種類の操作：`/authorize`、`/end_session`、Discovery、JWKS は対象外とし、(b) 未規定のままにする。
- エラー：ミドルウェアがハンドラーの前に付けるので、Echo のエラー処理へ返す経路も (c) 実装で吸収する。

## タスク

- [ ] T001 [Spec] 標準の宣言と TypeSpec の応答のヘッダーを更新する。
- [ ] T002 [App] RED と GREEN。
- [ ] T003 [Verify] 差分から選んだ検査を実行する。

## 検証

- 七つの入口の成功と、エラーの応答が、`Cache-Control: no-store` と `Pragma: no-cache` を一つずつ持つこと。
- `/token` の既存のテストが、ミドルウェアへの移動の後も通ること。
