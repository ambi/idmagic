---
status: completed
---

# ID トークンの種類の目印（token_use）と、スコープに応じた ID トークンのクレームを決めて要件に書く

`mise run spec-diff` は REQ-OAUTH2-106 と REQ-OAUTH2-107 を追加し、REQ-OAUTH2-013 と REQ-OAUTH2-067 を変えた。
REQ-OAUTH2-106 で、ID トークンが UserInfo と同じ規則でスコープのクレームを載せることを定めた。ID トークンには `profile` の `given_name`、`family_name`、`updated_at` が加わり、UserInfo は未確認のメールアドレスの `email_verified` を省かずに `false` で返す。二つの経路は `ReleasedUserClaims`（`backend/oauth2/internal/token/domain`）を共有する。
REQ-OAUTH2-107 で、ID トークンの目印を今の本文の `token_use: "id_token"` のまま保つと決めた。ID-JAG 草案 -06 §4.3.3 がこの手段を認め、Keycloak と Cognito も本文で示す。Auth0、Okta、Entra ID、Google は目印を持たない。REQ-OAUTH2-067 の `**判断**` に、`typ` の不在だけに頼らない理由を書いた。
適合試験の二つの警告は、期待どおりの失敗の一覧の理由に REQ-OAUTH2-106 と 107 を引いた。
