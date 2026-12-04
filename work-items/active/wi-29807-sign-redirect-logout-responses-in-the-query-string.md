---
status: pending
authors: [tn]
risk: medium
reversibility: reversible
created_at: 2026-12-04
priority: p1
group: spec-conformance
depends_on: []
change_kind: bugfix
affected_spec:
  - { path: docs/modules/saml/features/sso.md, requirement: REQ-SAML-009 }
---

# HTTP-Redirect で返す LogoutResponse の署名をクエリに置く

## 動機

SP の LogoutRequest に応えて HTTP-Redirect binding で返す LogoutResponse は、署名を XML の中の `ds:Signature` に置き、クエリに `SigAlg` と `Signature` を付けていない。
`backend/saml/internal/handlers_http/slo_handler.go` の `handleSamlLogoutRequest` が、`buildLogoutResponse` の署名済みの XML をそのまま `EncodeRedirect` で符号化している。

saml-bindings-2.0-os 3.4.4.1 は、HTTP-Redirect で送るメッセージの署名をクエリの `SigAlg` と `Signature` に置き、XML の中の署名を取り除くことを求める。
DEFLATE と URL の符号化を経たメッセージの XML 署名を、受け手は検証の対象にしない。
REQ-SAML-009 の「署名した LogoutResponse」は、Redirect では受け手の SP が検証できる署名を意味する。

2026-12-04 に [[wi-13863-verify-idmagic-outputs-with-independent-real-consumers]] の `mise run test-saml-consumers` で、node-saml 5.2.0 の `validateRedirectAsync` がこの LogoutResponse を `The query string has no Signature parameter` で拒否した。
同じ日の試作では SimpleSAMLphp 2.5.5 が XML の中の署名で受理し、node-saml の旧い呼び出しの形（解析済みのクエリを渡す形）は署名を検証しないまま受理したので、SP とその設定によって SLO の成否と検証の有無が変わる。

## 対象範囲

- HTTP-Redirect で返す LogoutResponse から XML の中の署名を除き、`SAMLResponse`、`RelayState`（あるとき）、`SigAlg` をこの順に連結した文字列へ、プロファイルの署名鍵で署名して `Signature` をクエリに付ける。
- 標準要件の宣言（`docs/modules/saml/standards.md`）に、送る側の Redirect の署名の行を足す。
- `tools/saml-consumers/src/main.ts` の LogoutResponse の項目から既知の違反（wi-29807）を外し、`mise run test-saml-consumers` で node-saml が受理することを確かめる。

## 対象外

- HTTP-POST の LogoutResponse。XML の中の署名が binding の求める形である。
- IdP 起点の LogoutRequest の送信。IdMagic は送らない。

## 設計

署名の入力は、受ける側の `SAML2BINDINGS-REDIRECT-SIGNATURE` と同じ連結の規則で作り、送る値は URL エンコードした綴りのまま連結する。
署名のアルゴリズムは、プロファイルの鍵が RSA なら `http://www.w3.org/2001/04/xmldsig-more#rsa-sha256` とする。
既存の受ける側の検証（`samldomain.ValidateRequestSignature` の Redirect の分岐）を、Go のテストで送る側の出力に当てる検査に使えるが、発行と検証が同じ実装を共有するので、独立した判定は `test-saml-consumers` に任せる。

## 計画

1. 送る側の Redirect の署名の要件を `spec-change` で standards.md に足す。
2. `handleSamlLogoutRequest` の符号化を直し、`TestSamlSLOBindingHTTPContracts` の署名の検証をクエリの署名へ改める。
3. 既知の違反を外し、`mise run test-saml-consumers` を実行する。

## タスク

- [ ] T001 [Spec] 送る側の Redirect の署名の要件を足す。
- [ ] T002 [Fix] LogoutResponse をクエリで署名する。
- [ ] T003 [Verify] 既知の違反を外し、独立した SP の判定と `mise run test-go` を通す。

## 検証

- `TestSamlSLOBindingHTTPContracts` が、GET の LogoutResponse の XML に `Signature` 要素がなく、クエリの署名がプロファイルの証明書で検証できることを確かめる。
- `mise run test-saml-consumers` が既知の違反なしに通る。

## リスク

SLO を XML の中の署名で受けていた SP は、クエリの署名も検証できる限り影響を受けない。
Redirect の署名を検証しない設定の SP は、署名の置き場所に依らず受理する。
