---
status: completed
---

# 資格情報を返す OAuth2 の入口の応答をキャッシュさせない

`standards.md` に、RFC7591、OIDC-CORE-USERINFO、RFC8628、CIBA-CORE、RFC9126、RFC7662、RFC7009 の各 `*-NO-STORE` を加えた。
これらは、登録、UserInfo（GET と POST）、デバイス認可、バックチャネル認証、PAR、イントロスペクション、失効の各エンドポイントが、成否を問わずすべての応答に `Cache-Control: no-store` と `Pragma: no-cache` を付けると定める。
TypeSpec の八つの操作は、すべての応答に二つのヘッダーを宣言する。

規範の MUST はトークン応答にしかないが、各標準の例の応答と Ory fosite の実装に揃えて、資格情報か利用者の情報を返す入口へ広げた。
指示はルートのミドルウェア `forbidCaching` が付け、`/token` も `handleToken` の中からこのミドルウェアへ移した。
Discovery、JWKS、`/authorize`、`/end_session` は対象外のままである。
