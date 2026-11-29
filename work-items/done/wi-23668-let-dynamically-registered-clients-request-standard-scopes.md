---
status: completed
---

# 動的登録したクライアントが、scope を省いても OIDC の標準のスコープを要求できるようにする

`scope` を省いた動的クライアント登録と管理 API の作成は、`openid profile email address phone` と、`refresh_token` のグラントを登録したクライアントには `offline_access` を保存するようにした（REQ-OAUTH2-016、REQ-OAUTH2-035）。
それまでの既定の `openid profile email` は要件になく、discovery が広告する `address`、`phone`、`offline_access` を `invalid_scope` で拒否していたので、OpenID Foundation の適合試験スイートの scope と refresh token の試験が止まっていた。
node-oidc-provider は `scope` のないクライアントに提供するすべてのスコープを許すが、IdMagic の `scopes_supported` は管理と本人の操作の `idmagic.*` と `account:*` を含むので、Keycloak と同じく標準の利用者情報のスコープだけを既定にした。
既存のクライアントの保存値は移行しない。
