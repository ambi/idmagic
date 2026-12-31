# クライアント

## 概要

この文書は、OAuth クライアントの登録、メタデータの解決、クライアントの認証、クライアントシークレットのライフサイクルの仕様である。

| 項目 | 内容 |
| --- | --- |
| 責務 | 動的クライアント登録、Client ID Metadata Documents によるクライアントの解決、トークンエンドポイントでのクライアントの認証、管理者によるクライアントの作成と更新と削除、クライアントシークレットの追加と失効とローテーション |
| 行為者 | 登録済みのクライアント、テナント管理者 |
| 扱わないもの | クライアントに到達してよいかという関門は `Application` が、トークンの発行は[トークン](token.md)が扱う |

## モデル

`token_endpoint_auth_method` は、`private_key_jwt`、`tls_client_auth`、`spiffe_jwt`、`federated_jwt`、`none`、`client_secret_post`、`client_secret_basic` の 7 種類に対応する。
`spiffe_jwt` と `federated_jwt` は Agent に束縛したクライアントだけが認証に使える（REQ-OAUTH2-089、REQ-OAUTH2-108）。
`client_secret_jwt` は意図的に除く。

クライアント認証が `none` のクライアントは、`client_type` の申告によらず、PKCE の必須判定で公開クライアントとして扱う（REQ-OAUTH2-005）。

- **判断**：`client_secret_jwt` を除く理由は、[クライアントの認証から client_secret_jwt を除く](../decisions.md#クライアントの認証から-client_secret_jwt-を除く)。
- **判断**：HTTPS の URL の形式の `client_id` を解決するため、Dynamic Client Registration に加えて、クライアントの登録情報を永続化せずに使える Client ID Metadata Documents に対応する。

## 状態遷移

### ClientSecretCredentialLifecycle

クライアントシークレット資格情報は発行時に `Active` となり、期限到達で `Expired`、管理者による個別の失効で `Revoked` となる。`Revoked` は期限切れより優先して表示する。`Expired` は保存した状態ではなく、`expires_at` を過ぎたことの判定である。

<!-- spec:state-machine idmagic/oauth2/testdata/ClientSecretCredentialLifecycle.statemachine.json -->

| State | Kind | Meaning |
| --- | --- | --- |
| Active | initial | クライアント認証に使える |
| Expired | terminal | `expires_at` に達した。認証には使えない |
| Revoked | terminal | 管理者が個別に失効させた。期限切れより優先して表示する |

| From | Event | Guard | To | Effects |
| --- | --- | --- | --- | --- |
| Active | Expire | now() >= expires_at | Expired |  |
| Active | ClientSecretRevoked | — | Revoked |  |

| State | 資格情報の個別の失効 | 有効期間の経過 |
| --- | --- | --- |
| Active | → Revoked | → Expired |
| Expired | 拒否：400 invalid_request | 何もしない |
| Revoked | 何もしない | 何もしない |

<!-- /spec:state-machine -->

## 操作

### クライアントによる動的クライアント登録

#### REQ-OAUTH2-016 動的クライアント登録は `client_id` を採番して返す

- クライアントが正しいメタデータで動的クライアント登録を要求したとき、OAuth2 は、`client_id` を採番し、201 と `client_id`、confidential のクライアントには `client_secret` を返し、`ClientRegistered` を発行する。
- `client_secret` を持つクライアントを登録したとき、OAuth2 は、クライアントとシークレットを一緒に確定し、途中で失敗するとどちらも残さない。
- 動的クライアント登録が成功したとき、OAuth2 は、`client_name` と `require_pkce` を含む保存したメタデータと、登録した時刻を UNIX 時刻の秒で表す `client_id_issued_at` を返す。
- 動的クライアント登録が `client_secret` を発行したとき、OAuth2 は、その資格情報に期限を付けず、`client_secret_expires_at` を 0 で返す。
- クライアントが登録時に `require_pkce` を指定したとき、OAuth2 は、その値を保存して返す。
- クライアントが登録時に `require_pkce` を省いたとき、OAuth2 は、false を保存して返す。
- クライアントが登録時に `post_logout_redirect_uris` を指定したとき、OAuth2 は、その一覧を順序を保って保存して返す。
- クライアントが登録時に `post_logout_redirect_uris` を省いたとき、OAuth2 は、空の一覧を保存して返し、認可用の `redirect_uris` をログアウトの戻り先に使わない（REQ-OAUTH2-023）。
- クライアントが `scope` を省いて動的クライアント登録を要求したとき、OAuth2 は、`openid profile email address phone` と、`refresh_token` のグラントを登録したクライアントには `offline_access` を、クライアントのスコープとして保存して返す。
- **判断**：discovery が広告する標準の利用者情報のスコープを、登録し直さずに使えるようにする。IdMagic 固有の `idmagic.*` と `account:*` は管理と本人の操作の権限なので、デフォルトに含めない。
- public または FAPI 2.0 のクライアントを登録したとき、OAuth2 は、保存した `require_pkce` の値によらず、認可に PKCE を必須とする（REQ-OAUTH2-005）。
- 読めない本文を受けた場合、OAuth2 は、400 と `invalid_request` で拒否する。
- `redirect_uris` のない登録か、検証を通らないメタデータか `jwks_uri` を受けた場合、OAuth2 は、400 と `invalid_client_metadata` で拒否し、クライアントを登録しない。
- `post_logout_redirect_uris` に、ホストのある HTTPS でない URL か、利用者情報かフラグメントを含む URL を受けた場合、OAuth2 は、400 と `invalid_client_metadata` で拒否し、クライアントを登録しない。
- **例**：EX-OAUTH2-016-01、EX-OAUTH2-016-02

#### REQ-OAUTH2-141 動的クライアント登録は `ssf.*` のスコープを拒否する

- `ssf.` で始まるスコープを含む動的クライアント登録を受けた場合、OAuth2 は、400 と `invalid_client_metadata` で拒否し、クライアントを登録しない。
- 管理者がクライアントのスコープに `ssf.read` か `ssf.manage` を指定したとき、OAuth2 は、そのスコープを保存する。
- **判断**：`ssf.manage` はテナントのすべての利用者と Agent の失効を外部へ渡す権限なので、認証のない登録者に与えない。

#### REQ-OAUTH2-105 リダイレクト URI の保存はフラグメントを拒否する

- 動的登録や管理操作でフラグメントのない認可のリダイレクト URI を保存するとき、OAuth2 は、クエリとパーセント符号化を含む指定値を保持する。
- 管理者が `redirect_uris` を省いてクライアントを更新するとき、OAuth2 は、保存済みの URI を維持する。
- 動的登録や管理操作でフラグメント付きの認可のリダイレクト URI を指定された場合、OAuth2 は、空のフラグメントも 400 と `invalid_client_metadata` で拒否し、クライアントと使用量を変えず、登録や更新のイベントを発行しない。

#### REQ-OAUTH2-104 ID トークンの署名方式は登録したプロファイルと整合する

- クライアントが動的登録または管理者による作成で `id_token_signed_response_alg` に RS256 または PS256 を指定したとき、OAuth2 は、その方式を保存し、登録結果として返す。
- クライアントが `id_token_signed_response_alg` を省いて登録したとき、OAuth2 は、OIDC Registration §2 に従って RS256 を選ぶ。
- FAPI 2.0 のクライアントが PS256 を明示して登録したとき、OAuth2 は、その方式を保存して返す。
- FAPI 2.0 のクライアントが方式を省くか RS256 を指定した場合、OAuth2 は、400 と `invalid_client_metadata` で拒否し、クライアントを保存せず、登録イベントを発行しない。
- 空文字、署名なしの `none`、対称方式、ES256 を含む未対応の方式を指定した場合、OAuth2 は、400 と `invalid_client_metadata` で拒否し、クライアントを保存せず、登録イベントを発行しない。
- ID トークンを発行するとき、OAuth2 は、クライアントに登録した方式で署名し、FAPI 2.0 のクライアントへ RS256 の ID トークンを発行しない。
- **判断**：通常の OIDC の RP が期待する RS256 のデフォルトと、FAPI 2.0 §5.4.1 が許す PS256 を、明示した登録値で両立させる。ES256 の鍵の提供には対応していないため、発行方式として広告せず登録も受け付けない。

#### REQ-OAUTH2-118 Client ID Metadata Document は管理者が許可した URL だけを解決する

- 管理者が許可し、アプリケーションか Agent に結び付いた URL の `client_id` を受けたとき、OAuth2 は、Client ID Metadata Document を取得して検証し、文書の名前、`redirect_uris`、グラント、認証方式と鍵をクライアントとして使う。
- 管理者がクライアントの作成で `client_id_metadata_document` を指定したとき、OAuth2 は、その URL を `client_id` とする許可を保存する。
- 文書から得る項目を `client_id_metadata_document` と合わせて指定した場合、OAuth2 は、400 と `invalid_client_metadata` で拒否する。
- テナントに同じ `client_id` のクライアントがある場合、OAuth2 は、409 と `protocol_already_registered` で拒否する。
- 許可した URL がアプリケーションにも Agent にも結び付いていない場合、OAuth2 は、Agent との束縛を解いた後を含めて、許可していない URL と同じく扱う。
- 許可した URL のクライアントのスコープの上限を決めるとき、OAuth2 は、管理者が許可の際に指定したスコープを使い、文書の `scope` を使わない。
- 許可した URL のクライアントで同意とリフレッシュトークンを保存するとき、OAuth2 は、登録したクライアントと同じ保存先に URL の `client_id` で保存し、アプリケーションの削除でそれらを消す（REQ-APPLICATION-018）。
- 許可していない URL の形式の `client_id` を受けた場合、OAuth2 は、文書を取得せず、未知の `client_id` として拒否し、`ClientIdMetadataDocumentRejected` を発行する。
- **判断**：管理者が使ってよい MCP クライアントを選び、割り当てと停止をほかのアプリケーションやエージェントと同じ操作で扱えるようにする。結び付きのない URL を使えるままにすると、誰にも割り当てていないクライアントが割当の関門を通らずに動くので、結び付きを使用の条件にする。どの文書でも受け入れる選択は設けない。許可のない URL へ取得に行かないので、外部への接続の契機も管理者の許可に限られる。
- **判断**：文書の `scope` はクライアントの自己申告であり、管理者の上限の代わりにならない。CIMD を使う MCP クライアントは文書に `scope` を書かないことが多く、そのままでは MCP のリソースからデフォルトのスコープを決められない（REQ-OAUTH2-054）。

#### REQ-OAUTH2-017 クライアントメタデータの取得では公開 IP と確かめた接続を使う

- 許可した HTTPS の URL の形式の `client_id` を受けたとき、OAuth2 は、[REQ-SYSTEM-038](../../system/features/startup-configuration.md#req-system-038-外向きの-http-通信は運用者の転送プロキシを検査済みの宛先に限って使う) の規則で宛先を検査した接続で Client ID Metadata Document を取得し、検証に成功した文書をクライアントとして使い、`ClientIdMetadataDocumentResolved` を発行する（REQ-OAUTH2-118）。
- メタデータのホストがプライベート、ループバック、リンクローカル、CGNAT（100.64.0.0/10）の IP に解決された場合、OAuth2 は、その IP へ接続せず、未知の `client_id` として拒否し、`ClientIdMetadataDocumentRejected` を発行する。
- 文書を取得できないか検証できない場合、OAuth2 は、未知の `client_id` として拒否し、`ClientIdMetadataDocumentRejected` を発行する。
- 認証方式が省略または `none` の CIMD を解決したとき、OAuth2 は、公開クライアントとして扱い、文書の鍵を認証資格情報へ取り込まない。
- `private_key_jwt` の CIMD を解決したとき、OAuth2 は、公開鍵だけの空でない `jwks` と HTTPS の `jwks_uri` のどちらか一方を持つ文書だけを confidential クライアントとして使い、PKCE を必須とし、文書の内容を保存しない。
- `private_key_jwt` の CIMD がインラインの鍵を持つとき、OAuth2 は、P-256 の EC または 2048 ビット以上の RSA の公開署名鍵だけを受け入れる。
- `private_key_jwt` の CIMD が両方の鍵情報、鍵不足、不正な URI、共有シークレット、秘密鍵を含むか、`authorization_code` と `refresh_token` 以外のグラントを指定する場合、OAuth2 は、文書を解決せず拒否し、公開クライアントへ降格しない。
- CIMD が `grant_types` を省いたとき、OAuth2 は、`authorization_code` だけを許す。
- **例**：EX-OAUTH2-017-01、EX-OAUTH2-017-02

### クライアントによるトークンエンドポイントでの認証

#### REQ-OAUTH2-007 不正なクライアント認証は invalid_client で一律拒否される

- 誤った `client_secret`、未知の `client_id`、登録と異なる認証方式のクライアント認証を受けた場合、OAuth2 は、理由を区別せずに 401 と `invalid_client` で拒否する。
- **例**：EX-OAUTH2-007-01、EX-OAUTH2-007-02

#### REQ-OAUTH2-028 改ざんされた client_assertion は invalid_client で拒否される

- `private_key_jwt` のクライアントの `client_assertion` を検証するとき、OAuth2 は、アルゴリズムの許可リスト、発行者、subject、audience、上限付きの有効期間、リプレイの防止を、Discovery の広告と同じ規則で確かめる。
- `private_key_jwt` のクライアントを認証するとき、OAuth2 は、PS256、ES256、PS384 の assertion を受け入れ、登録または CIMD から解決した鍵だけで検証し、JWT 自身が指定する取得先や埋め込み鍵を信頼元にしない。
- 署名を登録した鍵で検証できないか、いずれかの規則を満たさない `client_assertion` を受けた場合、OAuth2 は、401 と `invalid_client` で拒否する。
- `client_id` を持たない `client_assertion` の要求を受けたとき、OAuth2 は、アサーションの `sub` の登録を、`client_id` を持つ要求と同じ規則で確かめる。
- `client_id` を持つ要求で、その値がアサーションの `iss` か `sub` と異なる場合、OAuth2 は、401 と `invalid_client` で拒否する。
- **判断**：RFC 7521 §4.2 は `client_id` を OPTIONAL とし、クライアントをアサーションの subject で識別する。`client_id` を送らないクライアントがあるので、省いた要求を拒否しない。
- **例**：EX-OAUTH2-028-01

#### REQ-OAUTH2-089 `spiffe_jwt` のクライアントは、関連付けで対応する Agent の JWT-SVID で認証する

- `client_assertion_type` が `urn:ietf:params:oauth:client-assertion-type:jwt-spiffe` の要求を受けたとき、OAuth2 は、`client_id` のクライアントを探す。
- `client_assertion_type` が `jwt-spiffe` で `client_id` のない要求を受けたとき、OAuth2 は、JWT-SVID の `sub` の SPIFFE ID と等しい `client_id` のクライアントを探す。
- 探したクライアントの認証方式が `spiffe_jwt` の間、OAuth2 は、JWT-SVID の検証と対応付けを WorkloadIdentity に求める（REQ-WORKLOADIDENTITY-017）。
- WorkloadIdentity が検証を通し、JWT-SVID が `jti` を持たないか、`jti` を初めて使うとき、OAuth2 は、そのクライアントを認証し、信頼設定、関連付け、Agent、クライアント、[検証した主体](../../workloadidentity/features/attestation-exchange.md#検証した主体)、認証方式を載せた `WorkloadClientAuthenticated` を発行する。
- トークン、PAR、イントロスペクション、失効、デバイス認可のエンドポイントで `spiffe_jwt` のクライアントが認証するとき、OAuth2 は、同じ規則でクライアントを認証する。
- クライアントが見つからないか、その認証方式が `spiffe_jwt` でない場合、OAuth2 は、401 と `invalid_client` で拒否する。
- WorkloadIdentity が検証を拒否した場合、OAuth2 は、401 と `invalid_client` で拒否する。
- 有効期限内に同じ `jti` を再び受けた場合、OAuth2 は、401 と `invalid_client` で拒否し、理由 `replayed`、用途 `client_authentication`、検証した主体を載せた `WorkloadAttestationRejected` を発行する。
- **判断**：対応付けは [SPIFFECA03-CLIENT-ID](../standards.md#oauth-spiffe-client-authentication) のとおり Agent の関連付けだけで登録する。IdMagic の `client_id` は SPIFFE ID ではないため、`client_id` を省いた要求は通常は拒否になる。

#### REQ-OAUTH2-108 `federated_jwt` のクライアントは、関連付けで対応する Agent の OIDC のワークロードのトークンで認証する

- `client_assertion_type` が `urn:ietf:params:oauth:client-assertion-type:jwt-bearer` で `client_id` を持つ要求を受け、`client_id` のクライアントの認証方式が `federated_jwt` の間、OAuth2 は、`client_assertion` の検証と対応付けを WorkloadIdentity に求める（REQ-WORKLOADIDENTITY-019）。
- WorkloadIdentity が検証を通したとき、OAuth2 は、そのクライアントを認証し、信頼設定、関連付け、Agent、クライアント、[検証した主体](../../workloadidentity/features/attestation-exchange.md#検証した主体)、認証方式を載せた `WorkloadClientAuthenticated` を発行する。
- トークン、PAR、イントロスペクション、失効、デバイス認可のエンドポイントで `federated_jwt` のクライアントが認証するとき、OAuth2 は、同じ規則でクライアントを認証する。
- 有効期限内に同じ `client_assertion` を再び受けたとき、OAuth2 は、`jti` の有無によらず、初めての要求と同じ規則でクライアントを認証する。
- `client_id` のない要求を受けた場合、OAuth2 は、アサーションの `sub` と等しい `client_id` のクライアントの認証方式が `federated_jwt` であっても、401 と `invalid_client` で拒否する。
- WorkloadIdentity が検証を拒否した場合、OAuth2 は、401 と `invalid_client` で拒否する。
- Authorization Server Metadata を返すとき、OAuth2 は、`token_endpoint_auth_methods_supported`、`introspection_endpoint_auth_methods_supported`、`revocation_endpoint_auth_methods_supported` に `federated_jwt` を含める。
- **判断**：Microsoft Entra ID のフェデレーション資格情報と Keycloak の federated client authentication と同じく、外部の発行者のトークンをそのまま `client_assertion` として受け付ける。クライアントの登録と Agent への束縛をそのまま使え、Token Exchange のように要求するクライアントの認証を別に求めない。
- **判断**：外部のトークンの `sub` は IdMagic の `client_id` ではないので、`client_id` を必須にする。Entra ID も `client_id` を送らせる。RFC 7523 の 3 節が求める `sub` と `client_id` の一致は掛けず、クライアントとトークンの主体の対応は Agent への関連付けと束縛で確かめる。`token_endpoint_auth_method` の値は登録されたものがないので、Keycloak の federated-jwt にそろえた独自の値にする。
- **判断**：`jti` で一度だけの受理を確かめない。Kubernetes の投影 ServiceAccount トークンは kubelet が有効期間の 8 割まで同じものを使い回し、Pod の中の複数の要求と再試行が同じトークンを送る。Keycloak も Kubernetes のトークンでは再生を確かめず、Entra ID は定めていない。漏えいしたトークンを使える範囲は、`aud` をテナントの発行者識別子だけに限ること（REQ-WORKLOADIDENTITY-019）と、信頼設定の最大 TTL で抑える。`spiffe_jwt` は [SPIFFECA03-JTI](../standards.md#oauth-spiffe-client-authentication) に従って再生を確かめるので、二つの方式の水準はここで異なる。

### 管理者によるクライアントの管理

#### REQ-OAUTH2-035 管理者は所属テナントのクライアントを作成・更新・削除できる

- **上位の要件**：[REQ-OAUTH2-105](client.md#req-oauth2-105-リダイレクト-uri-の保存はフラグメントを拒否する)
- 管理者が `require_pkce` を指定してクライアントを作成または更新したとき、OAuth2 は、その値を保存し、作成、取得、一覧、更新のレスポンスに含める。
- 管理者が `require_pkce` を省いて作成したとき、OAuth2 は、false を保存する。
- 管理者が `scope` を省いてクライアントを作成したとき、OAuth2 は、REQ-OAUTH2-016 と同じデフォルトのスコープを保存する。
- 管理者が `require_pkce` を省いて更新したとき、OAuth2 は、保存値を維持する。
- public または FAPI 2.0 のクライアントを管理者が更新したとき、OAuth2 は、`require_pkce=false` でも認可の PKCE を必須とする（REQ-OAUTH2-005）。
- 管理者がクライアントを作成したとき、OAuth2 は、201 と、confidential のクライアントには一度だけ `client_secret` を返し、`AdminOAuth2ClientCreated` を発行する。
- 管理者がクライアントを一覧か取得したとき、OAuth2 は、200 と所属テナントのクライアントだけを返す。
- 管理者がクライアントを更新したとき、OAuth2 は、200 と更新したクライアントを返し、`AdminOAuth2ClientUpdated` を発行する。
- 管理者が単独のクライアントを削除したとき、OAuth2 は、クライアント、専用のリフレッシュトークン、クライアントへの同意、クライアント資格情報、クライアントのセッションの関連付け、Agent の資格情報の束縛を同じトランザクションで削除し、204 を返し、`AdminOAuth2ClientDeleted` を発行する。
- 管理者が単独のクライアントを削除したとき、OAuth2 は、OAuth2 クライアントと削除した同意の使用量を、その削除と同じトランザクションで減算する。
- 単独のクライアントの削除または確定に失敗した場合、OAuth2 は、クライアント、その関連状態と使用量を維持し、`AdminOAuth2ClientDeleted` を発行しない。
- 不正なページの指定か読めない本文を受けた場合、OAuth2 は、400 と `invalid_request` で拒否する。
- 検証を通らないメタデータを受けた場合、OAuth2 は、400 と `invalid_client_metadata` で拒否する。
- 存在しないか別のテナントの `client_id` の取得、更新、削除を受けた場合、OAuth2 は、存在しない `client_id` と同じ 404 と `client_not_found` で拒否し、クライアントを変えない。
- Application が所有するクライアントの更新か削除を受けた場合、OAuth2 は、409 と `application_owned_protocol` で拒否する。
- **例**：EX-OAUTH2-035-01、EX-OAUTH2-035-02

#### REQ-OAUTH2-080 組み込みクライアントの削除は、利用状況によらず拒否される

- `first_party` が真のクライアントの削除を要求された場合、OAuth2 は、409 と `first_party_client_protected` で拒否し、クライアントと使用量を変えず、削除のイベントを発行しない。
- Application 経由で `first_party` が真のクライアントの削除を要求された場合、OAuth2 は、クライアントを削除せず、`first_party_client_protected` に対応する拒否を呼び出し元へ返す。
- **判断**：管理コンソールとポータルの利用経路を維持するため、表示名や発行済みトークンの有無で削除可否を変えない。

### 管理者によるクライアントシークレットの管理

#### REQ-OAUTH2-036 管理者は Application から期限付きクライアントシークレットを追加発行し、個別に失効できる

- 管理者が `client_secret_basic` か `client_secret_post` の confidential のクライアントへ `expires_in_days` を指定してシークレットを追加発行したとき、OAuth2 は、新しいシークレットを一度だけ返し、その資格情報を `expires_at` 付きの `Active` にし、既存の資格情報の期限と状態を変えず、`ClientSecretIssued` を発行する。
- 複数の `Active` の資格情報を持つクライアントの認証を受けたとき、OAuth2 は、どの `Active` の資格情報のシークレットも受け付ける。
- 管理者が `Active` の資格情報を個別に失効させたとき、OAuth2 は、その資格情報を `Revoked` にし、以後そのシークレットを `invalid_client` で拒否し、`ClientSecretRevoked` を発行する。
- 管理者が `Revoked` の資格情報を再び失効させたとき、OAuth2 は、成功を返し、`ClientSecretRevoked` を発行しない。
- 同じ資格情報の失効が重なったとき、OAuth2 は、どちらにも成功を返し、`ClientSecretRevoked` を一度だけ発行する。
- `ClientSecretIssued` と `ClientSecretRevoked` を発行するとき、OAuth2 は、操作者、クライアント、資格情報、期限の非機密のメタデータだけを載せる。
- 1 から 730 の範囲の外の `expires_in_days` を受けた場合、OAuth2 は、400 と `invalid_request` で拒否する。
- `Active` の資格情報がすでに 2 件あるクライアントへの追加発行を受けた場合、OAuth2 は、422 と `client_secret_limit_exceeded` で拒否し、既存の資格情報を変えない。
- `private_key_jwt`、mTLS、公開のクライアントへの追加発行か失効を受けた場合、OAuth2 は、400 と `invalid_request` で拒否する。
- 別のクライアントの `credential_id`、存在しない `credential_id`、期限の切れた資格情報の失効を受けた場合、OAuth2 は、400 と `invalid_request` で拒否する。
- **例**：EX-OAUTH2-036-01、EX-OAUTH2-036-02、EX-OAUTH2-036-03、EX-OAUTH2-036-04、EX-OAUTH2-036-05、EX-OAUTH2-036-06

#### REQ-OAUTH2-037 管理者は互換インターフェースからクライアントシークレットを無停止でローテーションできる

- 管理者が `grace_days` を指定してシークレットをローテーションしたとき、OAuth2 は、新しいシークレットを一度だけ返し、以前のシークレットを `grace_until` まで受け付け、操作者、クライアント、`grace_until` だけを載せた `ClientSecretRotated` を発行する。
- シークレットをローテーションしたとき、OAuth2 は、新しいシークレットの保存と以前のシークレットへの期限の設定を一緒に確定し、途中で失敗するとどちらも変えない。
- ローテーションの間に以前のシークレットが失効したとき、OAuth2 は、そのシークレットを `Revoked` のまま残し、`grace_until` の前でも受け付けない。
- `grace_until` を過ぎた以前のシークレットのクライアント認証を受けた場合、OAuth2 は、401 と `invalid_client` で拒否する。
- 0 から 30 の範囲の外の `grace_days` を受けた場合、OAuth2 は、400 と `invalid_request` で拒否する。
- `private_key_jwt`、mTLS、公開のクライアントのローテーションを受けた場合、OAuth2 は、400 と `invalid_request` で拒否する。
- **例**：EX-OAUTH2-037-01、EX-OAUTH2-037-02、EX-OAUTH2-037-03

### Agent のカタログ接続先への自律的な発行

#### REQ-OAUTH2-084 操作割当は自律発行のスコープをクライアントの上限内へ絞る (superseded by REQ-OAUTH2-124)

接続先の登録がツールを持たなくなり、割当が許すスコープがトークンに載る。発行時の絞り込みは [REQ-OAUTH2-124](token.md#req-oauth2-124-接続先宛てのトークンは要求したスコープを主体と行為者の現在の割当に絞って発行する) に移した。

## セキュリティ上の考慮

クライアントの認証は `/token`、`/introspect`、`/revoke` などで行う。
認証に失敗した理由は区別せず、一律に `invalid_client` を返す。
`private_key_jwt` の検証は、アルゴリズムの許可リスト、発行者、subject、audience、上限付きの Assertion の有効期間、リプレイの防止という固定の規則に従い、Discovery の広告とサーバーでの強制を一致させる。

クライアントの管理（`admin:clients_manage`）は、`admin` ロールを持つ、有効かつ認証済みのユーザーが、所属テナントに対して行う。

## 実現方式

### アーキテクチャ

#### Client ID Metadata Documents（CIMD）による登録不要のクライアント解決

RFC 7591 の Dynamic Client Registration に加え、パスを持つ `https` URL 形式の `client_id` は、クライアントがホストする Client ID Metadata Document からその場で解決する。
管理者が許可した URL は、`client_id` を URL とする `oauth2_clients` の行として保存する。

行が持つのは、管理者が決めるスコープの上限、アプリケーションとの関連付け、メタデータを文書から得る印だけであり、文書の内容は保存しない。
`client_id` を URL にできるよう、`oauth2_clients.client_id` と、それを参照する同意、リフレッシュトークン、セッションの関連付けなどの列は TEXT である。

外部キーを保つので、同意、リフレッシュトークン、アプリケーションの削除、クォータは、登録したクライアントと同じ経路を通る。

統合点は、クライアントの Repository を包み、ID による取得だけを上書きする Decorator である。
印のない行は取得せずに返す。
印のある行は、文書を取得して 5 分間キャッシュし、他の処理経路と同じ `OAuth2Client` の形へ変換したうえで、行のスコープとアプリケーションの関連付けを重ねる。

行のない URL は取得せず、未知の `client_id` として扱う。
これにより、`redirect_uri` の照合、同意画面の描画、PKCE、スコープの処理、アプリケーションの割り当ての関門に CIMD 固有の分岐は不要になる。
保存、削除、一覧、資格情報の一覧は変更せず委譲する。
組み立て地点で一度だけ接続するため、認可要求、PAR、クライアント認証の各処理は CIMD を意識しない。

取得には、`jwks_uri` からの鍵の解決と同じ SSRF 対策済みの共有ダイヤラーを使う。
HTTPS のみ、DNS 解決後にパブリック IP だけを許可、検証済み IP への直接接続、タイムアウトとレスポンスボディサイズの上限を強制する。
運用者が転送プロキシを設定したときの扱いは [REQ-SYSTEM-038](../../system/features/startup-configuration.md#req-system-038-外向きの-http-通信は運用者の転送プロキシを検査済みの宛先に限って使う) が定める。

CIMD の取得はリダイレクトを追従せず、3xx を 200 以外の応答として拒否する（CIMD02-NO-REDIRECT）。
リダイレクトの方針は取得器の側で設定し、`jwks_uri` など共通パッケージのほかの用途は変えない。

プロキシは検査済みの接続経路の外で最終送信先を解決して接続し、トランスポート層の SSRF 境界を迂回し得るため、プロキシ経路でも接続の前に宛先を検査する。
共通パッケージでは 2 つの取得処理を別々に実装せず、1 つの堅牢化した実装の背後に置く。

認証方式省略または `none` は公開クライアントとし、文書の鍵情報は認証に使わない。
`private_key_jwt` は公開鍵だけの `jwks` または HTTPS の `jwks_uri` のいずれか一方を持つ文書から confidential クライアントへ変換する。
インライン鍵は P-256 または 2048 ビット以上の RSA の公開鍵を検証する。

認可コードと refresh だけを許し、`require_pkce=true` を保持するので、分類が confidential に変わっても PKCE が不要にならない。

文書の `client_id` フィールドは取得元 URL と完全に一致しなければならない。
共有シークレットや秘密鍵を公開している文書は、信頼モデルが壊れている印として解決しない（CIMD02-CREDENTIAL-MATERIAL）。
解決したクライアントの `scope` は、文書の自己申告ではなく、管理者が許可したときに指定した値とする（REQ-OAUTH2-118）。

許可した URL は、`Application` か Agent に結び付いている間だけ解決するので、認可エンドポイントの割当の関門と、発行済みのトークンの使用時の確認（REQ-OAUTH2-116）が、登録したクライアントと同じく働く。

#### 文書から鍵を得る秘密鍵クライアントの接続例

クライアントが `https://app.example/client.json` を公開する場合の文書は次の形になる。
共有シークレットは公開せず、`jwks_uri` には公開鍵だけの JWK Set を配信する。

```json
{
  "client_id": "https://app.example/client.json",
  "client_name": "連携アプリケーション",
  "redirect_uris": ["https://app.example/callback"],
  "token_endpoint_auth_method": "private_key_jwt",
  "jwks_uri": "https://app.example/keys",
  "grant_types": ["authorization_code", "refresh_token"]
}
```

管理者は、この URL と `openid profile offline_access` のようなスコープの上限を指定して、OIDC のアプリケーションを作る。
クライアントは、この URL を `client_id` とし、S256 の PKCE を付けて本人にログインと同意を求める。
コード交換、refresh、失効では、このクライアントの鍵で署名した毎回異なる `jti` の assertion を提示する。

refresh token の発行条件は REQ-OAUTH2-021 に従い、文書だけで本人の付与や Agent の束縛を作らない。
これは汎用 CIMD の接続例であり、企業の発見や付与の意味まで含む Poppy の適合例ではない。

### セキュリティ

#### クライアント認証

`token_endpoint_auth_method` は `private_key_jwt`、`tls_client_auth`、`spiffe_jwt`、`federated_jwt`、`none`、`client_secret_post`、`client_secret_basic` の 7 種類に対応する。FAPI 級の非対称認証から従来の共有シークレット方式までを覆い、新しいクライアントを最も強い選択肢へ誘導しながら、既存環境の移行を継続できるようにする。

`client_secret_jwt`（HMAC）は意図的に実装しない。`private_key_jwt` を利用できる場合、対称鍵による代替は能力を増やさずリスクだけを増やすためである。

クライアント認証の失敗では `client_id` の登録有無を明かさず、常に `401 invalid_client` を返す。未登録の `client_id` にも同程度の検証コストを課し、タイミングオラクルを避ける。

`handlers_http` の `private_key_jwt` 検証は固定した規則の集合に従い、Discovery Metadata での広告とサーバーの実際の検査を一致させる。署名アルゴリズムは `PS256`、`ES256`、`PS384` を許可し（`none` と HMAC は不可）、`iss == sub == client_id`、このサーバーの発行者またはエンドポイント URL に一致する `audience`、クライアントが登録したインラインの `jwks` または `jwks_uri` から解決した署名鍵、上限付きのアサーション有効期間、`jti` の一度限りの利用を検査する。

`jti` は DPoP と TTL および監査上の意味が異なるため、DPoP のリプレイストアとは別のストアに置く。同じリクエストで `client_assertion` と Basic 認証またはシークレット認証を組み合わせた場合は、RFC 6749 §2.3 に従い `invalid_request` として拒否する。
