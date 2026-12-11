# Authentication の標準仕様

## OpenID Connect Core 1.0

1.0 incorporating errata set 2 — https://openid.net/specs/openid-connect-core-1_0.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| OIDC-CORE-CODE-FLOW | required | MUST | 外部 OIDC 認証は authorization code flow を使い、ID Token の署名、issuer、audience、有効時間、nonce を検証する。 |
| OIDC-CORE-ID-TOKEN-KID-OPTIONAL | required | MUST | 上流の RS256 の ID Token が `kid` を省略した場合、署名に使える RSA 鍵（`alg` が省略または `RS256`、`use` が省略または `sig`）が JWK Set にちょうど一つあれば、その鍵で検証する。 |
| OIDC-CORE-ID-TOKEN-KID-AMBIGUOUS | required | MUST | 上流の RS256 の ID Token が `kid` を省略し、署名に使える RSA 鍵が JWK Set にないか複数あれば、ID Token を拒否する。 |
| OIDC-CORE-ID-TOKEN-KID-MATCH | required | MUST | 上流の RS256 の ID Token が `kid` を持つ場合は、JWK Set の署名に使える RSA 鍵のうち `kid` が一致するものだけで検証し、一致する鍵がなければ拒否する。 |
| OIDC-CORE-ID-TOKEN-RS256 | partial | SHOULD | 上流の ID Token は RS256 の署名だけを検証し、ES256 などほかのアルゴリズムで署名された ID Token は拒否する。 |
| OIDC-CORE-CLIENT-SECRET-BASIC | required | MUST | 上流のトークンエンドポイントへの要求は、接続にクライアントシークレットがあり、接続の方式が `client_secret_basic`（デフォルト）であれば、`client_secret_basic` でクライアントを認証する（Core §9、Discovery §3 のデフォルト）。 |
| OIDC-CORE-CLIENT-SECRET-BASIC-ENCODING | required | MUST | `client_secret_basic` で上流のトークンエンドポイントへ送る要求は、`client_id` とシークレットをそれぞれ `application/x-www-form-urlencoded` で符号化してから Basic の資格情報にし（RFC 6749 §2.3.1、付録 B）、シークレットを本文に入れない。 |
| OIDC-CORE-CLIENT-SECRET-ABSENT | required | MUST | 接続にクライアントシークレットがなければ、上流のトークンエンドポイントへの要求は、接続の方式によらず Basic を使わず `client_id` を本文に入れる。 |
| OIDC-CORE-CLIENT-SECRET-POST | required | MUST | 上流のトークンエンドポイントへの要求は、接続にクライアントシークレットがあり、接続の方式が `client_secret_post` であれば、`client_id` と `client_secret` を要求の本文に入れ（Core §9、RFC 6749 §2.3.1）、`Authorization` ヘッダーを送らない。 |
| OIDC-CORE-TOKEN-RESPONSE-OPTIONAL | required | MUST | 上流のトークン応答からは `id_token` だけを読み、`token_type`、`expires_in`、`refresh_token` を省いた応答も受け入れてサインインを完了する。 |
| OIDC-CORE-CSRF | required | SHOULD | callback は login attempt に束縛された単発 state を照合し、不一致または再利用を拒否する。 |

## OpenID Connect Discovery 1.0

1.0 incorporating errata set 2 — https://openid.net/specs/openid-connect-discovery-1_0.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| OIDC-DISCOVERY-ISSUER | required | MUST | Discovery Metadata の `issuer` は設定した発行者と完全一致し、エンドポイントと JWKS URI は事前に許可された HTTPS オーソリティに限定する。 |

## TOTP Time-Based One-Time Password Algorithm

RFC 6238 — https://www.rfc-editor.org/rfc/rfc6238.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC6238-TOTP | optional | MUST | TOTP の認証要素を使うときは、共有シークレットと時間ステップから OTP を生成し検証する。 |

## Digital Identity Guidelines — Authentication and Authenticator Management

NIST SP 800-63B-4 — https://pages.nist.gov/800-63-4/sp800-63b.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| NIST63B4-PASSWORD-MINIMUM | excluded | MAY | 単一要素の認証に使うパスワードへ 15 文字以上の最小長は課さず、下限は REQ-AUTHENTICATION-010 のパスワードポリシー（デフォルトは 12 文字）に従う。 |
| NIST63B4-NO-COMPOSITION | required | MUST NOT | 文字種の混在のような、パスワードの構成規則を課さない。 |
| NIST63B4-PASSWORD-STORAGE | required | MUST | パスワードは salt とコストパラメーターを備え、オフライン攻撃に耐えるハッシュとして保存する。 |

## Web Authentication — An API for accessing Public Key Credentials Level 3

Candidate Recommendation Snapshot — https://www.w3.org/TR/webauthn-3/

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| WEBAUTHN3-AUTHENTICATION | required | MAY | WebAuthn の認証要素を使うときは、オリジンと Relying Party の範囲に限定された公開鍵クレデンシャルを検証する。 |
| WEBAUTHN3-REGISTRATION | required | MUST | WebAuthn の credential を登録するときは、attestation の challenge / RP ID / origin を検証し、COSE の公開鍵と sign count を保存する。 |

## Authentication Method Reference Values

RFC 8176 — https://www.rfc-editor.org/rfc/rfc8176.html

| ID | Adoption | Strength | Statement |
|---|---|---|---|
| RFC8176-AMR-VOCABULARY | required | MUST | LoginSession.amr は RFC 8176 登録値 (`pwd`, `otp`, `webauthn`, `hwk`, `swk`, `wia`) のサブセットに、本アプリ固有の非 IANA 拡張値 `rc` (復旧コード)、`tdev` (記憶済みの信頼済みデバイス)、`federated` (上流の IdP へ委ねた認証) を加えた語彙だけを許可し、語彙の外の値を持つ LoginSession は保存しない。 |
| RFC8176-AMR-WIA-NOT-MFA | required | MUST | Kerberos の検証で成立したセッションの `amr` は `wia` とし、`wia` を MFA の充足とは扱わない。 |
