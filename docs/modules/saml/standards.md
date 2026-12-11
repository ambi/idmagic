# Saml の標準仕様

## Assertions and Protocols for the OASIS Security Assertion Markup Language (SAML) V2.0

2.0 — https://docs.oasis-open.org/security/saml/v2.0/saml-core-2.0-os.pdf

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| SAML2Core-AuthnRequestValidity | required | MUST | Version が 2.0 でないか、IssueInstant が許容範囲の外にある AuthnRequest を拒否する |
| SAML2Core-BearerAssertion | required | MUST | 発行する Assertion の Audience / Recipient / InResponseTo は、検証済みのリクエストと一致させる |
| SAML2Core-BearerAssertionOneTime | required | MUST | 同じテナント、SP、リクエスト ID の組み合わせに対して Assertion を発行できるのは一度だけとする |
| SAML2CORE-AUTHNREQUEST-OMITTED-ATTRIBUTES | required | MUST | §3.4.1 が任意とする AuthnRequest の `Destination`、`AssertionConsumerServiceURL`、`ProtocolBinding`、`NameIDPolicy` を省いた要求を受け入れ、SP のデフォルトの ACS URL へ HTTP-POST で、SP に構成した NameID 形式の Assertion を返す |
| SAML2CORE-NAMEIDPOLICY-UNSPECIFIED | required | MUST | AuthnRequest の `NameIDPolicy` の `Format` が `unspecified` なら、`NameIDPolicy` を省いた要求と同じに扱う |
| SAML2Core-EncryptedAssertion | excluded | MAY | 暗号化された Assertion |

## Bindings for the OASIS Security Assertion Markup Language (SAML) V2.0

2.0 — https://docs.oasis-open.org/security/saml/v2.0/saml-bindings-2.0-os.pdf

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| SAML2Bindings-RedirectPost | required | MUST | AuthnRequest は HTTP-Redirect または HTTP-POST バインディングで受理する |
| SAML2Bindings-ProtocolBindingPost | required | MUST | AuthnRequest で指定された ProtocolBinding が HTTP-POST 以外なら拒否する |
| SAML2Bindings-ResponsePost | required | MUST | SAMLResponse と返信可能なプロトコルエラーは HTTP-POST で返す |
| SAML2BINDINGS-REDIRECT-SIGNATURE | required | MUST | 署名を要求する SP から HTTP-Redirect で受けた AuthnRequest と LogoutRequest は、受け取ったクエリの `SAMLRequest`、`RelayState`（クエリに現れたときだけ）、`SigAlg` の値を URL エンコードのまま、この順に `SAMLRequest=値&RelayState=値&SigAlg=値` と連結した文字列で検証する |
| SAML2BINDINGS-REDIRECT-SIGNATURE-ENCODING | required | MUST | HTTP-Redirect の署名の検証では、16 進の大文字と小文字、空白の `+` と `%20`、予約されていない文字を符号化するかどうかが SP ごとに違っても、正しい署名を受け入れる |
| SAML2BINDINGS-REDIRECT-SIGNATURE-DUPLICATE | required | MUST | HTTP-Redirect で受けた要求で、名前をデコードして `SAMLRequest`、`RelayState`、`SigAlg`、`Signature` のいずれかが二度以上現れるものは拒否する |
| SAML2BINDINGS-REDIRECT-SIGNING | required | MUST | HTTP-Redirect で送る LogoutResponse は、XML の中に署名を置かず、送る `SAMLResponse`、`RelayState`（送るときだけ）、`SigAlg` の値を URL エンコードした綴りのまま、この順に `SAMLResponse=値&RelayState=値&SigAlg=値` と連結した文字列へ IdP プロファイルの署名鍵で署名し、`Signature` としてクエリに付ける |
| SAML2BINDINGS-REDIRECT-SIGNING-ALGORITHM | required | MUST | HTTP-Redirect で送る LogoutResponse の `SigAlg` は `http://www.w3.org/2001/04/xmldsig-more#rsa-sha256` とする |

## Profiles for the OASIS Security Assertion Markup Language (SAML) V2.0

2.0 — https://docs.oasis-open.org/security/saml/v2.0/saml-profiles-2.0-os.pdf

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| SAML2Profile-WebBrowserSSO | required | MUST | SP 起点と IdP 起点の Web Browser SSO を提供する |
| SAML2Profile-WebBrowserSSO-FailClosed | required | MUST | 未対応の ACS インデックス、NameID 形式、レスポンスバインディングを指定した AuthnRequest は、フェイルクローズで拒否する |
| SAML2Profile-WebBrowserSSO-NoPassive | required | MUST | `IsPassive=true` でログインが必要な場合は、NoPassive プロトコルレスポンスを返す |
| SAML2Profile-ECP | excluded | MAY | Enhanced Client or Proxy Profile |

## Metadata for the OASIS Security Assertion Markup Language (SAML) V2.0

2.0 — https://docs.oasis-open.org/security/saml/v2.0/saml-metadata-2.0-os.pdf

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| SAML2Metadata-IDPSSODescriptor | required | MUST | IdP メタデータでは、SSO エンドポイント、SLO エンドポイント、署名証明書、NameID 形式を公開する |
| SAML2Metadata-WantAuthnRequestsSigned | optional | MAY | SP ごとの信頼ポリシーとして、AuthnRequest / LogoutRequest の署名検証を要求できる |
