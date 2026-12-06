---
status: completed
---

# 上流の OIDC 接続ごとにトークンエンドポイントのクライアント認証の方式を選べるようにする

`mise run spec-diff` の結果は、標準要件 OIDC-CORE-CLIENT-SECRET-POST の追加、OIDC-CORE-CLIENT-SECRET-BASIC と REQ-AUTHENTICATION-025、REQ-AUTHENTICATION-041 の変更、TypeSpec の `IdentityProviderTokenEndpointAuthMethod` の追加と、`IdentityProviderConnection`、`IdentityProviderConnectionRequest`、`IdentityProviderMetadataPreview` の変更である。
上流の OIDC の接続は `token_endpoint_auth_method`（`client_secret_basic` か `client_secret_post`）を持ち、トークン要求は接続の方式でシークレットを送る。省略と、方式を保存する前の既存の接続は `client_secret_basic` であり、データ移行は要らない。
方式の変更は信頼の根拠の更新にあたらず、`Active` の接続の状態を変えない。シークレットの差し替えと同じく、誰を信頼するかではなく送り方の設定だからである。
Discovery の候補は `token_endpoint_auth_methods_supported` が省略されているか Basic を含めば Basic、Post だけなら Post を示し、どちらもなければ方式を示さない。管理画面は方式のない候補を適用しても選んだ方式を保つ。
`private_key_jwt`、`client_secret_jwt`、`invalid_client` での別方式の再試行は採らなかった。
PostgreSQL へは `identity_provider_connections.token_endpoint_auth_method`（NULL 可、CHECK で二値）を加えた。既存環境はスキーマの適用だけでよい。
