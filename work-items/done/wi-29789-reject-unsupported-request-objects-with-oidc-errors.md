---
status: completed
---

# 対応しない request object を、OIDC が定めるエラーで拒否する

OIDC Core §6.1、§6.2 に合わせ、request object を受け取らないことを認可要求の拒否と Discovery で示した。

- 追加した OIDC-CORE-REQUEST-OBJECT-UNSUPPORTED：`/authorize` は `request` を `request_not_supported`、`urn:ietf:params:oauth:request_uri:` で始まらない `request_uri` を `request_uri_not_supported` で拒否する。登録済みのクライアントと `redirect_uri` を確定できれば、`state` と `iss` を添えてリダイレクトで返し、できなければリダイレクトしない。`/par` は `request` を 400 の `request_not_supported` で拒否する。無効な PAR の URN は、従来どおり `invalid_request_uri` である。
- 変更した OIDC-DISCOVERY-CONFIGURATION：`request_parameter_supported` と `request_uri_parameter_supported` を false で載せる。後者は省くと true の意味になるためである。
- TypeSpec では、`OAuthErrorCode` に二つのコードを加え、`RequestNotSupportedError` を PAR の 400 に加えた。`AuthorizeParameters` には `request` と `request_uri` の説明を加え、`Authorize` と `PushAuthorizationRequest` の説明も更新した。
- 判断：OpenID の適合試験はリダイレクトで受けたエラーだけを合格にする。そのため、request object に対応しない node-oidc-provider と同じく、`redirect_uri` を確定した後にリダイレクトで返す。Spring Authorization Server は `request` を黙って無視し、Keycloak は request object に対応するので、どちらにも合わせない。use case はこの拒否を `RedirectedAuthorizationError` として返す。`redirect_uri` を確定した後のほかのエラー（`invalid_scope` など）は、今も 400 の JSON で返す。
- 対象外：PAR が `request_uri` を受けたときの拒否（RFC 9126 §2.1）と、確定後のほかのエラーをリダイレクトへ移すことは扱っていない。両方を wi-62541 が扱う。request object への対応は wi-293 が扱う。
