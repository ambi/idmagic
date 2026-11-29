---
status: completed
---

# トークンエンドポイントの応答に Cache-Control: no-store を付ける

RFC6749-TOKEN-NO-STORE を `standards.md` に加え、トークンエンドポイントがグラントと成否を問わず、すべての応答に `Cache-Control: no-store` と `Pragma: no-cache` を付けると定めた。
TypeSpec の `Token` は、200、400、401、422、429 の応答に二つのヘッダーを宣言する。
`handleToken` が分岐の前に一度だけヘッダーを付けるので、グラントを足しても指示を書き忘れる経路はできない。
起票時の `affected_spec` が挙げた REQ-OAUTH2-021 は無関係だったので、この宣言へ置き換えた。

RFC 6749 はエラーの応答（§5.2）と `Pragma` を必須としないが、Ory fosite と同じく両方を付ける。
資格情報を返すほかの入口（`/device_authorization`、`/bc-authorize`、`/par`、`/introspect`）は対象外であり、必要なら別に起票する。
