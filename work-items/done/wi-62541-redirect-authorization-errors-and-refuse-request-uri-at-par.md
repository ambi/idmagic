---
status: completed
---

# 確定した redirect_uri へ認可エラーを返し、PAR の request_uri を拒否する

`/authorize` は、`client_id` が既知のクライアントを指し、`redirect_uri` が登録値に決まり、`state` が一つ以下になった後の拒否を、種類を問わず `state` と発行者の識別子を含むエラーとして `redirect_uri` へリダイレクトで返す（REQ-OAUTH2-005、RFC 6749 §4.1.2.1）。
対象は `invalid_scope`、`unsupported_response_type`、`response_type` の欠落、PKCE と `prompt` の誤り、ほかの単一値のパラメーターの重複、`max_age` の解析、`authorization_details`、`resource`、認証の後の `prompt=none` の `login_required` である。
`client_id`、`redirect_uri`、`state`、`request_uri` の重複と、それより前の拒否は、リダイレクトしない 400 のままにした。重複した `state` は、どちらの値を返してもクライアントの照合を誤らせ得るためである。
PAR は `request_uri` を含む要求を 400 の `invalid_request` で拒否し、保存しない（REQ-OAUTH2-009、RFC 9126 §2.1、Keycloak と同じ）。
REQ-OAUTH2-053 と 054 の拒否は、PAR とトークンでは 400、認可の要求ではリダイレクトに分けた。EX-OAUTH2-005-03 を確定した要求の例にし、確定しない重複を EX-OAUTH2-005-10 に分けた。`AuthorizeError400Body` から `InvalidTargetError` を外した。
`response_mode=form_post` は成功の応答も含めて未実装だったので、エラーもクエリで返し、wi-46371 に起票した。
