---
status: completed
---

# request object の拒否を、request object が求めた応答方式で返す

`mise run spec-diff` の差分は REQ-OAUTH2-103、OIDC-CORE-REQUEST-OBJECT-UNSUPPORTED、`Authorize` の説明である。
request object（`request` と PAR が発行していない `request_uri`）を拒否するとき、request object の中を読まず、返す先、`state`、応答方式を外側のパラメーターだけで決めることを要件にした。
本番コードは変えず、`TestAuthorizeAnswersRequestObjectRejectionsInTheOuterResponseMode` で、中にだけ書いた `form_post` では query、外側の `form_post` ではフォームで届くことを固定した。
node-oidc-provider も request object を無効にした設定では payload を読まずに外側の値で返し、Keycloak はエラー画面を出す。
値渡しの payload だけを読む案は、`request_uri` との規則の分岐と検証していない値の利用を招くので採らなかった。
form_post の計画で中断する二つの試験は、`infra/conformance/expected-failures.json` に条文が許す選択として残し、JAR の対応（wi-293）で解消する。
