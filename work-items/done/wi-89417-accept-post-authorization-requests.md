---
status: completed
---

# 認可エンドポイントで POST の認可要求を受け付ける

`POST /authorize`（`IdMagic.Contract.AuthorizeWithForm`、operationId `PostAuthorize`）を足し、OIDC-CORE-CODE-FLOW に「認可エンドポイントで GET の問い合わせと POST のフォームの本文のどちらの認可要求も受け付ける」を足した。
POST は本文のフォームだけを読み、問い合わせ文字列の値は使わない。Keycloak、node-oidc-provider、Spring Authorization Server と同じ扱いで、利用者が選んだ。
フォームでない本文は `invalid_request` の 400 で拒否する。検証、PAR の `request_uri`、`prompt`、ログインと同意への遷移は GET と同じ処理を通る。
前段の Caddy はパスだけで照合するので変更していない。
セッションの Cookie は `SameSite=Lax` のままなので、別のサイトのフォームから POST した要求には既存のセッションが届かず、ログインへ進むか `prompt=none` なら `login_required` になる。
