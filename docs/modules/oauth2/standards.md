# OAuth2 の標準仕様

## The OAuth 2.0 Authorization Framework

RFC 6749 — https://www.rfc-editor.org/rfc/rfc6749.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC6749-REDIRECT-URI-FRAGMENT | required | MUST NOT | §3.1.2 が禁じるフラグメントを含む認可のリダイレクト URI は、フラグメントが空でも登録を拒否する。URI にクエリがあれば保持する。 |
| RFC6749-AUTHORIZATION-CODE | required | MUST | Authorization Code Grant を認可エンドポイントとトークンエンドポイントで提供し、単一値であるべきセキュリティパラメーターが認可リクエスト内で重複していれば `invalid_request` として拒否する。`redirect_uri` を確定した後の認可エンドポイントのエラーは、`state` とともに `redirect_uri` へ返す（§4.1.2.1）。 |
| RFC6749-REDIRECT-URI-OPTIONAL | required | MUST | 登録した `redirect_uri` が一件のクライアントが、`openid` を含まない認可要求で `redirect_uri` を省いたら、登録値を配送先として受け入れる。`openid` を含む要求と、登録が一件でないクライアントの要求で省いたら、リダイレクトせずに `invalid_request` で拒否する。値のない `redirect_uri=` は省いたものとして扱う。 |
| RFC6749-TOKEN-REDIRECT-URI | required | MUST | 認可要求で `redirect_uri` を示したコードの交換では、`redirect_uri` を省いた要求を `invalid_request`、異なる値を `invalid_grant` で拒否する。認可要求で省いたコードは、`redirect_uri` を省いた交換を受け入れ、送られた値は登録値と一致を検査する。拒否した交換はコードを消費しない。 |
| RFC6749-CLIENT-CREDENTIALS | optional | MAY | Client Credentials Grant は `confidential` クライアントに限って許可する。 |
| RFC6749-CLIENT-CREDENTIALS-SCOPE | optional | MUST | §4.4.2 の `client_credentials` の要求で `scope` を省けば拒否せず、クライアントに登録したスコープを要求したものとして扱い、そのスコープのアクセストークンを発行する。 |
| RFC6749-REFRESH-SCOPE | required | MUST | §6 のリフレッシュ要求で `scope` を省けば元の付与のスコープを使い、指定すればその部分集合だけをアクセストークンへ載せ、超えた要求を `invalid_scope` で拒否する。新しく発行するリフレッシュトークンのスコープは親と同じに保つ。 |
| RFC6749-TOKEN-NO-STORE | required | MUST | トークンエンドポイントは、グラントと成否を問わず、すべての応答に `Cache-Control: no-store` と `Pragma: no-cache` を付ける（§5.1）。 |
| RFC6749-IMPLICIT | excluded | MAY | Implicit Grant を提供する。 |
| RFC6749-PASSWORD-GRANT | excluded | MAY | Resource Owner Password Credentials Grant を提供する。 |

## HTTP Semantics

RFC 9110 — https://www.rfc-editor.org/rfc/rfc9110.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC9110-AUTH-SCHEME-CASE-INSENSITIVE | required | MUST | クライアント認証の `Authorization` ヘッダーで、`basic` や `BASIC` のように大文字と小文字だけが異なる方式名を `Basic` として受け入れ、`client_secret_basic` で認証する。複数の認証方式の混在の判定にも同じ照合を使う。 |

## The OAuth 2.0 Authorization Framework Bearer Token Usage

RFC 6750 — https://www.rfc-editor.org/rfc/rfc6750.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC6750-AUTHORIZATION-HEADER | required | MUST | ベアラーアクセストークンは `Authorization` ヘッダーで受け付ける。 |
| RFC6750-INVALID-TOKEN | required | MUST | ベアラー保護リソースが無効、期限切れ、改ざん済み、または失効済みのアクセストークンを `invalid_token` として拒否するときは、401 と `WWW-Authenticate: Bearer` challenge を返す。 |
| RFC6750-QUERY-TOKEN | excluded | MAY | URI のクエリパラメーターによるアクセストークンの提示を受け付ける。 |

## OAuth 2.0 Token Revocation

RFC 7009 — https://www.rfc-editor.org/rfc/rfc7009.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC7009-REVOCATION-ENDPOINT | required | MUST | 認証済みクライアントへトークン失効エンドポイントを提供する。 |
| RFC7009-UNKNOWN-TOKEN | required | MUST | 無効または他クライアント所有のトークンに対しても成功応答を返し情報を漏らさない。 |
| RFC7009-TOKEN-TYPE-HINT | required | MUST | `token_type_hint` で探すトークンの種類を絞らない。ヒントを省いた要求も、トークンと異なる種類のヒントや未知の値のヒントを付けた要求も拒否せず、アクセストークンとリフレッシュトークンの両方から探して失効する。 |
| RFC7009-NO-STORE | required | MUST | 失効エンドポイントは、成否を問わず、すべての応答に `Cache-Control: no-store` と `Pragma: no-cache` を付ける。 |

## JSON Web Key

RFC 7517 — https://www.rfc-editor.org/rfc/rfc7517.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC7517-JWKS | required | MUST | 公開可能な検証鍵を JWK Set として配布する。 |

## JSON Web Algorithms

RFC 7518 — https://www.rfc-editor.org/rfc/rfc7518.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC7518-SIGNATURE-ALGORITHMS | required | MUST | アクセストークンの署名は PS256 とし、ID トークンの署名は登録した RS256 または PS256 とする。FAPI 2.0 の ID トークンは PS256 とし、対称鍵署名と署名なしの発行を認めない。client assertion の検証は PS256、ES256、PS384 を受け入れる。DPoP の方式は変えない。 |

## JSON Web Token

RFC 7519 — https://www.rfc-editor.org/rfc/rfc7519.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC7519-REGISTERED-CLAIMS | required | MUST | JWT の発行者、subject、audience、有効期限、発行時刻、一意識別子を用途に応じて検証または発行する。 |

## Assertion Framework for OAuth 2.0 Client Authentication and Authorization Grants

RFC 7521 — https://www.rfc-editor.org/rfc/rfc7521.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC7521-CLIENT-ID-OPTIONAL | optional | MUST | クライアントアサーションによる認証では、トークン、PAR、イントロスペクション、失効、デバイス認可、CIBA のバックチャネル認証のどの入口でも、`client_id` を省いた要求を受け入れ、アサーションの `sub` でクライアントを識別する。`client_id` を送った要求では、その値がアサーションのクライアントと異なれば `invalid_client` で拒否する。 |

## JSON Web Token Profile for OAuth 2.0 Client Authentication and Authorization Grants

RFC 7523 — https://www.rfc-editor.org/rfc/rfc7523.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC7523-CLIENT-ASSERTION | optional | MAY | クライアントアサーションの署名、発行者、subject、audience、有効期限、`jti` を検証する。 |
| RFC7523-OPTIONAL-CLAIMS | optional | MUST | §3 が任意とする `iat` と `nbf` を省いたクライアントアサーションを受け入れる。`nbf` があれば、許容する時計のずれを超えて未来の値を拒否する。`aud` が配列なら、受け入れる audience を一つでも含めば受け入れる。 |

## OAuth 2.0 Dynamic Client Registration Protocol

RFC 7591 — https://www.rfc-editor.org/rfc/rfc7591.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC7591-REGISTER | optional | MAY | クライアントメタデータを受け取り、`client_id` と登録結果を返す。 |
| RFC7591-REDIRECT-URI | required | MUST | Authorization Code Grant を利用するクライアントには `redirect_uri` の登録を要求する。 |
| RFC7591-NO-STORE | optional | MUST | 登録エンドポイントは、成否を問わず、すべての応答に `Cache-Control: no-store` と `Pragma: no-cache` を付ける。 |

## OAuth Client ID Metadata Document

draft-ietf-oauth-client-id-metadata-document-02 — https://www.ietf.org/archive/id/draft-ietf-oauth-client-id-metadata-document-02.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| CIMD02-URL-SHAPE | required | MUST | `client_id` は `https` スキームとパスを持ち、userinfo、fragment、単独の `.` か `..` のパス要素を持たない URL でなければならない。IdMagic は、パーセント復号すると `.` か `..` になる要素も同じ形の外れとして扱い、形の外れた URL を取得しない。query は推奨に反するが受理する。 |
| CIMD02-FETCH | required | SHOULD | URL 形式の `client_id` を検出したら、その URL から Client ID Metadata Document を取得する。 |
| CIMD02-NO-REDIRECT | required | MUST | 文書は 200 の応答だけを受け付け、ほかの状態コードを誤りとして扱い、HTTP リダイレクトを自動で追従しない。 |
| CIMD02-CLIENT-ID-MATCH | required | MUST | 取得した文書内の `client_id` フィールドが取得元 URL と単純な文字列比較で一致することを検証する。 |
| CIMD02-REDIRECT-VALIDATE | required | MUST | 認可リクエストの `redirect_uri` が文書の `redirect_uris` 一覧に含まれることを検証する。照合は登録した `redirect_uri` と同じ規則に従い、ループバックの IP の値はポートだけの違いを受け入れる（`RFC8252-LOOPBACK-PORT`）。 |
| CIMD02-STRUCTURE | required | MUST | 文書が正しい JSON であり、`client_id`、`client_name`、空でない `redirect_uris` を含むことを検証する。不正な場合は fail-closed で拒否する。 |
| CIMD02-CREDENTIAL-MATERIAL | required | MUST | 文書は共有シークレットに基づく認証方式、`client_secret`、`client_secret_expires_at`、秘密鍵を含めてはならない。IdMagic は、これらを含む文書（値が `null` のプロパティ、秘密鍵の成分を持つ `jwks` の鍵、鍵の配列として読めない `jwks` を含む）を解決せずに拒否し、公開鍵だけの `jwks` は拒否しない。 |
| CIMD02-CACHE | partial | SHOULD | HTTP キャッシュヘッダーに従って文書をキャッシュする。IdMagic はヘッダーを読まず、解決した文書を一律 5 分保持する。 |
| CIMD02-NO-ERROR-CACHE | required | MUST | 誤りの応答と、不正な文書をキャッシュしない。 |
| CIMD02-PRIVATE-KEY-JWT | optional | MAY | `private_key_jwt` クライアント認証を、公開鍵だけの空でないインライン `jwks` または HTTPS の `jwks_uri` のいずれか一方で提供する。対象グラントは `authorization_code` と `refresh_token` に限り、PKCE を必須にする。 |

## Proof Key for Code Exchange by OAuth Public Clients

RFC 7636 — https://www.rfc-editor.org/rfc/rfc7636.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC7636-VERIFY | required | MUST | トークンリクエストの `code_verifier` を認可時の `code_challenge` と照合し、認可リクエスト内で PKCE パラメーターが重複していれば拒否する。 |
| RFC7636-S256 | required | SHOULD | `code_challenge_method` は `S256` だけを許可する。 |
| RFC7636-PLAIN | excluded | MAY | `plain` 方式のコードチャレンジを許可する。 |

## OAuth 2.0 Token Introspection

RFC 7662 — https://www.rfc-editor.org/rfc/rfc7662.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC7662-INTROSPECT | required | MUST | 認証済みのリソースサーバーへ `active` ステータスと許可されたメタデータを返す。 |
| RFC7662-INACTIVE | required | MUST | 無効なトークンには `active=false` だけを返す。 |
| RFC7662-HINT-MISS | required | MUST | `token_type_hint` が示す種類にトークンが見つからなければ、ほかの種類も探し、見つかったトークンの `active` とメタデータを返す。`access_token` のヒントを付けたリフレッシュトークンも、`refresh_token` のヒントを付けたアクセストークンも、ヒントが正しい要求と同じ応答になる。 |
| RFC7662-HINT-UNKNOWN | required | MUST | 未知の値の `token_type_hint` を付けた要求を拒否せず、ヒントを省いた要求と同じくすべての種類を探す。 |
| RFC7662-NO-STORE | required | MUST | イントロスペクションエンドポイントは、成否を問わず、すべての応答に `Cache-Control: no-store` と `Pragma: no-cache` を付ける。保護リソースが応答を手元に保存することは妨げない。 |

## Proof-of-Possession Key Semantics for JSON Web Tokens

RFC 7800 — https://www.rfc-editor.org/rfc/rfc7800.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC7800-CONFIRMATION | optional | MAY | 送信者制約付きトークンの確認鍵情報を `cnf` クレームに格納する。 |

## Authentication Method Reference Values

RFC 8176 — https://www.rfc-editor.org/rfc/rfc8176.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC8176-AMR | required | MAY | 実際に成立した認証方法を `amr` 値として記録する。 |

## OAuth 2.0 for Native Apps

RFC 8252 — https://www.rfc-editor.org/rfc/rfc8252.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC8252-LOOPBACK-PORT | required | MUST | 登録した `redirect_uri` が `http` スキームで、ホストがループバックの IP の字句 `127.0.0.1` か `[::1]` なら、ポートだけ、またはポートの有無だけが異なる認可要求の `redirect_uri` を受け入れ、示された値へ応答を届ける。示すポートは 1 から 65535 の十進数に限る。スキーム、ホスト、パス、クエリは字句のまま完全一致を求め、ほかの `redirect_uri` には例外を適用しない。 |
| RFC8252-LOCALHOST-PORT | excluded | MAY | ホストが `localhost` の `redirect_uri` で、登録値とポートだけが異なる値を受け入れる。IdMagic は `localhost` の値を完全一致だけで照合する。 |

## OAuth 2.0 Authorization Server Metadata

RFC 8414 — https://www.rfc-editor.org/rfc/rfc8414.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC8414-METADATA | required | MUST | 発行者と利用可能なエンドポイントおよび機能を Authorization Server Metadata として公開する。 |

## OAuth 2.0 Device Authorization Grant

RFC 8628 — https://www.rfc-editor.org/rfc/rfc8628.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC8628-DEVICE-AUTHORIZATION | optional | MUST | `device_code`、`user_code`、`verification_uri` を発行し、ResourceOwner の判断を受け付ける。 |
| RFC8628-SCOPE-DEFAULT | optional | MUST | §3.1 のデバイス認可要求で `scope` を省けば、`openid` を要求したものとして扱う。クライアントの登録が `openid` を含まなければ `invalid_scope` で拒否し、デバイスコードを発行しない。 |
| RFC8628-POLLING | required | MUST | `authorization_pending`、`slow_down`、`expired_token` のポーリングセマンティクスを守る。 |
| RFC8628-NO-STORE | optional | MUST | デバイス認可エンドポイントは、成否を問わず、すべての応答に `Cache-Control: no-store` と `Pragma: no-cache` を付ける。 |

## OAuth 2.0 Mutual-TLS Client Authentication and Certificate-Bound Access Tokens

RFC 8705 — https://www.rfc-editor.org/rfc/rfc8705.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC8705-CLIENT-AUTH | optional | MAY | 登録済みの Subject DN と検証済みクライアント証明書を照合してクライアントを認証する。 |
| RFC8705-CERT-BOUND | optional | MAY | アクセストークンをクライアント証明書のサムプリントへバインドし、リソースへのアクセス時に照合する。 |

## Resource Indicators for OAuth 2.0

RFC 8707 — https://www.rfc-editor.org/rfc/rfc8707.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC8707-AUDIENCE | required | SHOULD | 発行するアクセストークンに空でない `audience` を設定し、意図しないリソースサーバーでの利用を防ぐ。 |
| RFC8707-MCP-RESOURCE-BINDING | required | MUST | `resource` パラメーターで指定された `McpResourceServer` にアクセストークンの `audience` を厳格に限定し、未登録、無効、複数指定の `resource` は fail-closed で拒否する。認可、Pushed Authorization Requests、トークン発行（認可コードの交換、リフレッシュトークンのローテーション、`client_credentials`、`device_code`、トークン交換）の全経路へ一様に適用する。リフレッシュの明示指定は元の付与に束縛された対象と一致しなければ `invalid_target` で拒否し、省略時と新しいリフレッシュトークンには元の束縛を保持する。トークン交換とリフレッシュを除き、`resource` が未指定のときの `audience` は `RFC9068-DEFAULT-AUDIENCE` が定める。トークン交換の未指定の `resource` は `RFC8693-TARGET` が定める。 |

## OAuth 2.0 Token Exchange

RFC 8693 — https://www.rfc-editor.org/rfc/rfc8693.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC8693-DELEGATION-DEFAULT | required | MUST | 交換のデフォルトは委譲とする。発行するトークンは元のユーザーを `sub` に保ち、現在の行為者を `act` に記録し、以前の行為者を §4.1 に従って内側へ入れ子にする。 |
| RFC8693-IMPERSONATION | optional | MAY | なりすまし (`act` を落として `sub` を置き換える形) は、クライアントまたは Agent へ明示的に許可した場合だけ受け付ける。 |
| RFC8693-SUBJECT-TOKEN | required | MUST | 受け付ける `subject_token` は、自身が発行しイントロスペクションを通過したトークンか、`subject_token_type` が JWT-SVID の登録済み外部アテステーションに限る。外部アテステーションは、要求したクライアントが、その対応先の Agent に束縛されている場合に限る（REQ-WORKLOADIDENTITY-001）。 ID-JAG の発行では、自身が発行した ID Token に限る。 |
| RFC8693-TARGET | partial | MUST | §2.1 が任意とする `resource` と `audience` のうち、アクセストークンへの交換では `resource` だけを受け付ける。`resource` のない要求は 400 と `invalid_request` で拒否する。`audience` を含む要求は、`resource` があっても解決せずに 400 と `invalid_target` で拒否する。ID-JAG の発行の `audience` は `IDJAG-ISSUANCE` が定める。 |
| RFC8693-DELEGATION-DEPTH | required | MUST | `act` チェーンの長さをテナントの実効委譲深さで制限する。テナントはシステムデフォルトを下げられるが上げられず、ポリシーを解決できない場合は交換を拒否する。 |

## Identity Assertion JWT Authorization Grant

draft-ietf-oauth-identity-assertion-authz-grant-05 — https://datatracker.ietf.org/doc/html/draft-ietf-oauth-identity-assertion-authz-grant-05

Internet-Draft である。`-05` に固定し、相互運用を主張しない。
SAML の Assertion とリフレッシュトークンを `subject_token` にする経路は提供しない。

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| IDJAG-ISSUANCE | optional | MAY | IdP の認可サーバーとして、自身が発行した ID Token を `subject_token` とする Token Exchange で ID-JAG を発行する。§4.3 の `audience`、`resource`、エラーの割り当てに従う。 |
| IDJAG-REDEMPTION | optional | MAY | リソースの認可サーバーとして、§4.4 の検証を通る ID-JAG を JWT Bearer グラントで償還し、自身が発行した ID-JAG を拒否する。 |
| IDJAG-SIGNING-ALG | required | MUST | ID-JAG の発行と受け入れの双方で RS256 を実装する。受け入れは ES256 も扱う。 |
| IDJAG-SENDER-CONSTRAINT | optional | MAY | §9.11 の DPoP と mTLS の束縛を発行と償還で扱い、DPoP の束縛は `urn:ietf:params:oauth:grant-type:jwt-dpop` でだけ償還する。 |
| IDJAG-METADATA | optional | SHOULD | Authorization Server Metadata に `identity_chaining_requested_token_types_supported`、`id_jag_signing_alg_values_supported`、`authorization_grant_profiles_supported` と JWT Bearer の `grant_types_supported` を載せ、信頼する発行者の一覧を載せない。 |

## OAuth 2.0 Rich Authorization Requests

RFC 9396 — https://www.rfc-editor.org/rfc/rfc9396.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC9396-REGISTERED-TYPES | required | MUST | `authorization_details` は、テナントが事前登録した `type` とそのスキーマに対して検証する。未登録の型やスキーマの不一致は部分的に受理せず拒否する。 |
| RFC9396-MONOTONIC-NARROWING | required | MUST | 発行または交換するトークンが持てるのは、同意した権限の部分集合に限る。後続の交換は権限を狭めることだけを許し、広げる要求は拒否する。 |
| RFC9396-SCOPE-PRECEDENCE | required | MUST | 同じ領域で `type` と粗い `scope` が重なる場合は構造化された詳細の上限を優先し、`authorization_details` で制限した領域を `scope` が再び広げる要求は拒否する。 |

## JSON Web Token Profile for OAuth 2.0 Access Tokens

RFC 9068 — https://www.rfc-editor.org/rfc/rfc9068.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC9068-CLAIMS | required | MUST | JWT アクセストークンに `iss`、`sub`、`aud`、`exp`、`iat`、`jti`、`client_id` を含める。 |
| RFC9068-ASYMMETRIC-SIGNATURE | required | MUST | アクセストークンを非対称アルゴリズムで署名し、公開鍵で検証可能にする。 |
| RFC9068-DEFAULT-AUDIENCE | required | MUST | `resource` を含まないトークン要求では、`scope` からデフォルトの資源を推定して `aud` に入れる。`account:` で始まるスコープを含めばレルムの IdMagic API（レルムの発行者識別子）を、含まなければ `client_id` を `audience` とする。account リソースサーバーは、この `audience` を含まない account スコープのトークンを拒否する。 |

## The OAuth 2.0 Authorization Framework: JWT-Secured Authorization Request (JAR)

RFC 9101 — https://www.rfc-editor.org/rfc/rfc9101.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC9101-QUERY-PARAMETERS-IGNORED | optional | MUST | PAR の `request_uri` を使う認可要求では、クエリに重ねた `request_uri` と `client_id` 以外の認可のパラメーターを使わず、拒否もせず、PAR で保存した値で認可を進める。 |

## OAuth 2.0 Pushed Authorization Requests

RFC 9126 — https://www.rfc-editor.org/rfc/rfc9126.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC9126-PAR | optional | MAY | クライアント認証済みの PAR を保存し、短命な `request_uri` を返す。`request_uri` を含む PAR の要求は `invalid_request` で拒否する（§2.1）。 |
| RFC9126-SINGLE-USE | required | SHOULD | `request_uri` は短命かつ一度だけ使用可能とする。 |
| RFC9126-NO-STORE | optional | MUST | PAR エンドポイントは、成否を問わず、すべての応答に `Cache-Control: no-store` と `Pragma: no-cache` を付ける。 |

## OAuth 2.0 Authorization Server Issuer Identification

RFC 9207 — https://www.rfc-editor.org/rfc/rfc9207.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC9207-ISS | required | MUST | 認可レスポンス、および安全に確定した `redirect_uri` へ返す認可エラーに発行者の識別子を含める。 |

## OAuth 2.0 Demonstrating Proof of Possession

RFC 9449 — https://www.rfc-editor.org/rfc/rfc9449.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC9449-PROOF | optional | MAY | DPoP proof の署名、`htm`、`htu`、`iat`、`jti` を検証する。 |
| RFC9449-HTU-NORMALIZATION | partial | SHOULD | DPoP proof の `htu` を、クエリとフラグメントを除いた要求の URI と、RFC 3986 §6.2.2 と §6.2.3 の正規化をせずに文字列として比べる。スキームやホストの大文字と小文字、デフォルトのポートの明示、パーセント符号化だけが異なる `htu` の proof も拒否する。 |
| RFC9449-SERVER-NONCE | excluded | MAY | §8 と §9 のサーバーが与える nonce を使わない。`DPoP-Nonce` を発行せず、`nonce` を持たない proof を受け入れる。 |
| RFC9449-TOKEN-BINDING | optional | MUST | DPoP 利用時はアクセストークンに `jkt` を含め、提示された proof の鍵と照合する。 |
| RFC9449-ATH | optional | MUST | 保護リソースへ提示する DPoP proof は `ath` を含み、`base64url(SHA-256(access_token))` と一致しなければ拒否する。 |

## Best Current Practice for OAuth 2.0 Security

RFC 9700 / BCP 240 — https://www.rfc-editor.org/rfc/rfc9700.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC9700-REDIRECT-MATCH | required | MUST | `redirect_uri` は登録値と完全に一致させ、未検証の URI へリダイレクトしない。完全一致の例外は、ループバックの IP の値のポートだけである（`RFC8252-LOOPBACK-PORT`）。 |
| RFC9700-AUTHORIZATION-CODE | required | MUST | リダイレクトを使うフローは Authorization Code Grant を使い、public クライアントでは PKCE を必須とする。confidential クライアントでも PKCE を推奨し、省く OIDC クライアントは 4.5.3.2 節の nonce 検証などのコード注入対策を行う。 |
| RFC9700-SENDER-CONSTRAINT | optional | SHOULD | 高いセキュリティを必要とするクライアントでは、アクセストークンに DPoP または mTLS による送信者制約を付ける。 |
| RFC9700-REFRESH-REPLAY | required | MUST | リフレッシュトークンをローテーションし、再利用を検知したら関連トークンを失効させる。 |

## OAuth 2.0 Protected Resource Metadata

RFC 9728 — https://www.rfc-editor.org/rfc/rfc9728.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC9728-METADATA | required | MUST | 登録済みの `McpResourceServer` ごとに、対象リソースに対応する `authorization_servers` と対応スコープを含む Protected Resource Metadata を配信する。 |
| RFC9728-WELL-KNOWN | required | MUST | `/.well-known/oauth-protected-resource` で `resource` を指定して Protected Resource Metadata を取得できるようにする。 |
| RFC9728-IDMAGIC-API | required | MUST | `resource` が未指定であれば、realm の IdMagic API に対する Protected Resource Metadata と `account`、`management`、SCIM の各スコープ、対応する `bearer_methods_supported` を公開する。 |
| RFC9728-CHALLENGE | required | MUST | ベアラー保護リソースの `401 invalid_token` と `403 insufficient_scope` レスポンスでは、当該 realm の Protected Resource Metadata URL を `resource_metadata` 認証パラメーターで提示する。 |

## OpenID Connect Core 1.0 incorporating errata set 1

Final — https://openid.net/specs/openid-connect-core-1_0-18.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| OIDC-CORE-CODE-FLOW | required | MUST | `code` レスポンスタイプによる OpenID Connect Authentication を提供し、認可エンドポイントで GET の問い合わせと POST のフォームの本文のどちらの認可要求も受け付ける。`prompt` を空白区切りの重複しないトークン集合として検証する。`login` と `consent` をそれぞれ適用し、`none` はほかのトークンと併用せず UI を表示しない。 |
| OIDC-CORE-REQUEST-OBJECT-UNSUPPORTED | required | MUST | request object に対応しないので、§6.1 の `request` を含む認可要求を `request_not_supported`、§6.2 の `request_uri` のうち PAR が発行した `urn:ietf:params:oauth:request_uri:` で始まらない値を含む要求を `request_uri_not_supported` で拒否し、認可コードを発行しない。拒否は、登録済みのクライアントと `redirect_uri` を確定できれば `state` と発行者の識別子とともに `redirect_uri` へ返し、確定できなければリダイレクトしない。返す先、`state`、応答方式は外側のパラメーターだけで決め、request object の中を読まない。PAR も `request` を含む要求を 400 の `request_not_supported` で拒否する。 |
| OIDC-CORE-TOKEN-REDIRECT-URI | required | MUST | §3.1.3.2 に従い、トークン要求の `redirect_uri` が認証要求の値と同一であることを検査する。`redirect_uri` を省いた交換を `invalid_request`、異なる値を `invalid_grant` で拒否する。 |
| OIDC-CORE-ID-TOKEN | required | MUST | ID トークンに `iss`、`sub`、`aud`、`exp`、`iat` と認証コンテキストを含める。§15.1 に従って RS256 の署名に対応し、登録した方式で発行する。 |
| OIDC-CORE-USERINFO | required | SHOULD | `openid` スコープのアクセストークンに対して、`sub` を含む UserInfo を返す。 |
| OIDC-CORE-USERINFO-NO-STORE | required | MUST | UserInfo エンドポイントは、GET と POST の成否を問わず、すべての応答に `Cache-Control: no-store` と `Pragma: no-cache` を付ける。 |
| OIDC-CORE-HYBRID-IMPLICIT | excluded | MAY | Implicit Flow および Hybrid Flow を提供する。 |

## OpenID Connect Core Error Code unmet_authentication_requirements

Draft 01 — https://openid.net/specs/openid-connect-unmet-authentication-requirements-1_0.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| OIDC-UNMET-AUTHENTICATION-REQUIREMENTS | required | MAY | 認可の要求が `acr_values` で求めた認証の水準を満たせない場合、認可コードを発行せずに、認可エンドポイントのエラー応答として `unmet_authentication_requirements` を返す。仕様は必須のクレームの `acr` に SHALL を、それ以外の要求に「適切なら MAY」を定めており、`acr_values` で求めた水準にはこの MAY を適用する。 |

## OAuth 2.0 Multiple Response Type Encoding Practices

Final — https://openid.net/specs/oauth-v2-multiple-response-types-1_0.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| OAUTH-MULTIPLE-RESPONSE-MODE | required | MUST | §2.1 の `response_mode` を認可要求で受け付ける。省いた要求の `code` の応答は `query` で返す。対応しない値か重複した値を受けたら、認可コードを発行せずに `invalid_request` を `redirect_uri` のクエリで返す。 |
| OAUTH-MULTIPLE-RESPONSE-FRAGMENT | excluded | MAY | §2.1 の `fragment` で認可の応答を返す。 |

## OAuth 2.0 Form Post Response Mode

Final — https://openid.net/specs/oauth-v2-form-post-response-mode-1_0.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| OAUTH-FORM-POST-RESPONSE | optional | MUST | `response_mode=form_post` の要求には、認可コードと `redirect_uri` を確定した後のエラーを、`redirect_uri` を `action` とし応答のパラメーターを hidden の入力に持つ、自動送信の HTML フォームで返す（§2）。値は HTML の属性として escape し、応答に `Cache-Control: no-store` を付ける。 |

## OpenID Connect Client-Initiated Backchannel Authentication Flow Core 1.0

Final — https://openid.net/specs/openid-client-initiated-backchannel-authentication-core-1_0.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| CIBA-CORE-BACKCHANNEL-REQUEST | optional | MUST | クライアント認証済みのバックチャネル認証リクエストを受け付ける。`scope` は必須で `openid` を含み、`login_hint` または `id_token_hint` のちょうど一方から承認対象の User を解決し、`auth_req_id`、`expires_in`、`interval` を返す。解決できなければ `unknown_user_id` で拒否する。 |
| CIBA-CORE-POLL-MODE | optional | MUST | トークンエンドポイントの CIBA グラントで `authorization_pending`、`slow_down`、`access_denied`、`expired_token` のポーリングセマンティクスを守り、承認成立後の `auth_req_id` をちょうど一度だけトークン化する。 |
| CIBA-CORE-BINDING-MESSAGE | optional | SHOULD | `binding_message` を承認画面に表示し、クライアント、要求スコープ、`authorization_details` と併せて承認内容を示す。 |
| CIBA-CORE-NO-STORE | optional | MUST | バックチャネル認証エンドポイントは、成否を問わず、すべての応答に `Cache-Control: no-store` と `Pragma: no-cache` を付ける。 |
| CIBA-CORE-PING-PUSH | excluded | MAY | `ping` および `push` のトークン配信モードを提供する。 |
| CIBA-CORE-USER-CODE | excluded | MAY | `user_code` パラメーターによる認証デバイス側の本人確認補助を受け付ける。 |
| CIBA-CORE-SIGNED-REQUEST | excluded | MAY | 署名済み JWT によるバックチャネル認証リクエストを受け付ける。 |

## OpenID Connect Discovery 1.0 incorporating errata set 1

Final — https://openid.net/specs/openid-connect-discovery-1_0-21.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| OIDC-DISCOVERY-CONFIGURATION | required | MUST | well-known 設定から発行者、エンドポイント、対応機能を Discovery Metadata として公開する。`id_token_signing_alg_values_supported` には実際に発行できる RS256 と PS256 を載せる。request object に対応しないことを、`request_parameter_supported` と `request_uri_parameter_supported` の false で示す。 |

## OpenID Connect RP-Initiated Logout 1.0

Final — https://openid.net/specs/openid-connect-rpinitiated-1_0.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| OIDC-LOGOUT-ENDPOINT | required | MUST | `end_session_endpoint` を公開し、RP からのログアウトリクエストを受け付ける。 |
| OIDC-LOGOUT-REDIRECT | required | MUST | `post_logout_redirect_uri` は、クライアントの `post_logout_redirect_uris` に登録した値と完全一致するときだけ許可する。 |
| OIDC-LOGOUT-ID-TOKEN-HINT | required | SHOULD | `id_token_hint` が与えられた場合は、署名、発行者、audience、subject、`sid` を検証してログアウト対象のセッションとクライアントを解決し、`client_id` パラメーターと矛盾するヒントを拒否する。 |

## OpenID Connect Front-Channel Logout 1.0

Final — https://openid.net/specs/openid-connect-frontchannel-1_0.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| OIDC-FRONTCHANNEL-IFRAME | required | MUST | `end_session` レスポンスに、`frontchannel_logout_uri` を登録した各クライアントへの `iframe` を含める。`frontchannel_logout_session_required=true` のクライアントには `iss` と `sid` のクエリパラメーターを付与する。 |
| OIDC-FRONTCHANNEL-BEST-EFFORT | required | MUST | `iframe` の到達失敗を許容し、ローカルセッションの失効結果に影響させない。 |

## OpenID Connect Back-Channel Logout 1.0

Final — https://openid.net/specs/openid-connect-backchannel-1_0.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| OIDC-BACKCHANNEL-LOGOUT-TOKEN | required | MUST | ログアウトトークンに `iss`、`sub`、`aud`、`iat`、`jti`、イベント（`http://schemas.openid.net/event/backchannel-logout`）を含め、対象がブラウザーセッションに由来する場合は `sid` も含める。ID トークンに登録した方式と用途の鍵で署名する。 |
| OIDC-BACKCHANNEL-DELIVERY-RETRY | required | MUST | `backchannel_logout_uri` への配信失敗を再試行可能なジョブとして扱い、ローカルセッションやリフレッシュトークンの失効を配信結果に依存させない。 |
| OIDC-BACKCHANNEL-REPLAY | required | MUST | ログアウトトークンの `jti` により RP 側でリプレイを検出できる一意な値を発行する。 |

## OpenID Connect Session Management 1.0

Draft 28 — https://openid.net/specs/openid-connect-session-1_0.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| OIDC-SESSION-MGMT-CHECK-IFRAME | optional | MAY | `check_session_iframe` を公開し、RP からの `postMessage` に対して OP セッションの状態を返す。 |

## FAPI 2.0 Security Profile

Final — https://openid.net/specs/fapi-security-profile-2_0-final.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| FAPI2-PROFILE-SELECTION | optional | MUST | `Fapi2SecurityProfile` を選択したクライアントだけに本プロファイルの追加制約を適用する。 |
| FAPI2-PAR-PKCE | optional | MUST | FAPI クライアントは PAR と S256 PKCE を使用する。 |
| FAPI2-CLIENT-AUTH | optional | MUST | FAPI クライアントは `private_key_jwt` または mTLS で認証する。 |
| FAPI2-SENDER-CONSTRAINT | optional | MUST | FAPI アクセストークンに DPoP または mTLS による送信者制約を付ける。 |

## AI Identity Management System

draft-ietf-wimse-aims-00 — https://www.ietf.org/archive/id/draft-ietf-wimse-aims-00.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| AIMS00-AGENT-CLIENT-AUTH | required | MUST | Agent に束縛したクライアントのトークン要求は、`private_key_jwt`、`tls_client_auth`、`spiffe_jwt` のいずれかで認証したときだけ受け付け、共有シークレットの方式と `none` のクライアントはグラントの種類によらず拒否する。そのようなクライアントを Agent に束縛する操作も拒否する。 |

## OAuth SPIFFE Client Authentication

draft-ietf-oauth-spiffe-client-auth-03 — https://www.ietf.org/archive/id/draft-ietf-oauth-spiffe-client-auth-03.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| SPIFFECA03-JWT-SVID | partial | MUST | `client_assertion_type` が `urn:ietf:params:oauth:client-assertion-type:jwt-spiffe` の要求は、`sub` の SPIFFE ID のトラストドメインに登録した `spiffe` の信頼設定の `jwt-svid` 鍵で署名を検証し、`aud` がテナントの発行者識別子だけを値に持ち、`exp` を過ぎておらず、`exp` と `iat` の差が信頼設定の最大 TTL 以下で、JOSE ヘッダーが SPIFFE の規則を満たすときだけ受け付ける。`iss` では信頼設定を選ばない。満たさない要求は 401 と `invalid_client` で拒否する。最大 TTL を確かめられないため、`iat` のない JWT-SVID も拒否する。 |
| SPIFFECA03-CLIENT-ID | partial | MUST | `client_id` を送った要求は、そのクライアントの認証方式が `spiffe_jwt` で、SPIFFE ID が関連付けで対応する Agent にそのクライアントが束縛されているときだけ受け付ける。`client_id` を省いた要求は、SPIFFE ID と等しい `client_id` のクライアントを同じ条件で認証する。どちらも満たさなければ 401 と `invalid_client` で拒否する。対応付けは Agent への関連付けだけで登録し、クライアントメタデータの `spiffe_id` は持たない。 |
| SPIFFECA03-JTI | optional | MAY | `jti` を持つ JWT-SVID は、同じ `jti` の 2 回目以降の利用を 401 と `invalid_client` で拒否する。`jti` のない JWT-SVID は、再生を確かめずに受け付ける。 |
| SPIFFECA03-METADATA | required | MUST | Authorization Server Metadata の `token_endpoint_auth_methods_supported`、`introspection_endpoint_auth_methods_supported`、`revocation_endpoint_auth_methods_supported` に `spiffe_jwt` を載せる。 |
| SPIFFECA03-X509-SVID | excluded | MAY | X.509-SVID による認証（`spiffe_x509`）は提供せず、メタデータに載せない。 |
| SPIFFECA03-WIT-SVID | excluded | MAY | WIT-SVID による認証（`spiffe_wit`）は提供せず、メタデータに載せない。 |
| SPIFFECA03-CIMD | excluded | MAY | Client ID Metadata Document の `spiffe_id` と `spiffe_bundle_endpoint` を読まない。URL 形式の `client_id` を持つ `jwt-spiffe` の要求は、401 と `invalid_client` で拒否する。 |
