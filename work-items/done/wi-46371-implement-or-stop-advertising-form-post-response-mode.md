---
status: completed
---

# discovery が広告する form_post の応答を実装するか、広告から外す

discovery の広告どおり `response_mode=form_post` を実装した（広告は取り下げない）。
`spec-diff` の差分は、REQ-OAUTH2-103 の追加、REQ-OAUTH2-014 への `response_modes_supported` の箇条の追加、標準の OAUTH-MULTIPLE-RESPONSE-MODE、OAUTH-MULTIPLE-RESPONSE-FRAGMENT（excluded）、OAUTH-FORM-POST-RESPONSE の追加、TypeSpec の `AuthorizeParameters.response_mode`、`AuthorizationFormPostResponse`、`DeliverAuthorizationResponse`（`GET /authorize/response`）の追加と、`Authorize`、`AuthorizeWithForm`、`ResumeFederatedAuthorization` への 200 の HTML の応答の追加である。

- 成功と `redirect_uri` を確定した後のエラーの両方を、自動送信の HTML（200、`no-store`、`form-action` は `redirect_uri` のオリジン、`script-src` は固定の送信スクリプトのハッシュ）で返す。
- SPA の画面は `form-action 'self'` なので、ログイン、第二要素、同意の JSON の API の続きでは応答を認可リクエストの payload に保存し、`redirect_to` を `/authorize/response` にする。配送の URL は応答を一度だけ取り出す。
- 未知の値、大文字と小文字だけ異なる値、重複した `response_mode` と `fragment` は、`invalid_request` を query で返す（Keycloak と同じ。未登録の `unsupported_response_mode` は採らなかった）。
- `signinports.Authorization.DeniedRedirect` は保存の失敗を返せるよう `(string, error)` になった。
- 適合試験は basic の計画が期待どおりで、form_post の計画は request object の中にだけ `response_mode` を書く 2 件が中断する。これは wi-85599 に起票した。`expected-failures.json` の古い CheckTokenEndpointCacheHeaders の項目は、利用者の判断で外した。
- 当初の要件 ID の REQ-OAUTH2-102 は、並行して取り込まれた wi-85214 と衝突したので REQ-OAUTH2-103 に付け替えた。
