# UpstreamOAuth のデータ

この文書は、UpstreamOAuth の Aggregate を扱う。
保存先は Gateway 専用の PostgreSQL であり、IdMagic の DB ではない。

## 集約

| Aggregate | 境界の内側にあるもの | 他の Aggregate との関係 |
| --- | --- | --- |
| `Connector` | エンドポイント、クライアントの資格情報と登録方法、検出した発行者と保護リソース、許可するスコープ、状態 | テナントに属する |
| `Connection` | 暗号化したアクセストークンと更新トークン、有効期限、付与スコープ、状態、`token_version`、更新のリース | `Connector` と、発行者と `sub` で表す本人を一つずつ参照する。Connector の削除か、本人の永久削除の通知で消える |
| `ConnectionAttempt` | state のハッシュ、暗号化した PKCE の検証子、要求スコープ、期限 | `Connector` と本人を参照する。コールバックで一度だけ消費する |

## テーブルの説明

### `upstream_oauth_connectors`

- `issuer`、`resource`：検出で登録した行だけが値を持つ。空文字列は、照合する発行者と保護リソースがないことを表す。
- `response_iss_required`：認可応答に `iss` を含めると認可サーバーが宣言したことを表す。宣言は登録の時点の値である。
- `secret_ciphertext`：公開クライアントの行では、空文字列を暗号化した値である。

### `upstream_oauth_connections`

- `token_key_version`：保存では同じ DEK で二つのトークンを暗号化するので、DEK のバージョンは一つのカラムで足りる。トークンを消した行では `NULL` である。
- `upstream_oauth_connections_tokens_check`：再認可を待つ行にトークンを残さない。
