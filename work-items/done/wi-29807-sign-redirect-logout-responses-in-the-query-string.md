---
status: completed
---

# HTTP-Redirect で返す LogoutResponse の署名をクエリに置く

標準要件 SAML2BINDINGS-REDIRECT-SIGNING を `docs/modules/saml/standards.md` に追加した。
HTTP-Redirect で返す LogoutResponse は XML に署名を置かず、送る綴りのままの `SAMLResponse`、`RelayState`、`SigAlg` の連結へ rsa-sha256 で署名し、クエリの `Signature` に付ける。
署名の計算は `tokens_saml.Signer.SignRedirectQuery` に閉じ、RSA 以外の鍵はエラーにする。
REQ-SAML-009 の文面は変えていない。
node-saml の判定では、LogoutResponse の Issuer と InResponseTo の照合を拒否の項目として加えた。node-saml は LogoutResponse に profile を返さないためである。
