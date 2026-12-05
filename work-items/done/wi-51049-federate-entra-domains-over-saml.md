---
status: completed
---

# Entra ID のドメインフェデレーションを SAML 2.0 でも構成できるかを判断する

Entra のドメインフェデレーションを SAML 2.0 で構成する案は採らない。規範仕様の差分はない。
Microsoft の文書によれば、SAML 2.0 の構成で使えるのは Web のクライアントと、ECP の拡張を置いた基本認証のメールクライアントだけで、Assertion の署名に SHA-1 だけを求める。WS-Trust の能動的な要求も使われない。
同種の製品では、WS-Federation と SAML 2.0 の両方を実装する Okta が、Office 365 のアプリで WS-Federation だけを提供する。起票時の「Okta は SAML 2.0 も選べる」という記憶は誤りだった。
Microsoft 365 の連携の節に WS-Federation と WS-Trust で連携する理由を一文で示し、判断と再検討の条件（Microsoft が SHA-256 の署名とブラウザー以外のクライアントへの対応を示した場合）を WsFederation の設計判断に記した。
OpenID Connect は `preferredAuthenticationProtocol` の値になく、社員のドメインフェデレーションには使えない。
