namespace IdMagic.Contract {

@doc("IdMagic の管理コンソールやポータルが使う first_party クライアントの削除は拒否する。HTTP 409 の Problem Details で、type は urn:idmagic:error:first_party_client_protected である。")
model FirstPartyClientProtectedError is ProblemDetails;

@doc("エンドユーザーのアカウントポータルが返す、接続済みのアプリケーションの一つ（セルフサービス）。呼び出し元自身の `sub` に固定されるので、`sub` も `tenant_id` も現れない。表示のために、client_id、表示名、付与したスコープ、付与と期限の時刻を返す。")
model AccountConsentResponse {
  client_id: string;
  @doc("client_id から解決した表示名。`OAuth2Client.client_name`、Application のカタログの名前の順に解決し、どちらもなければ client_id そのものを使う。")
  client_name: string;
  scopes: string[];
  state: ConsentState;
  granted_at: utcDateTime;
  expires_at: utcDateTime;
}


@doc("EndpointRateLimitPolicy の閾値を超えた。これは届いたすべてのリクエストを数える汎用のエンドポイントのレート制限で、アカウントごとと IP ごとに失敗を数えるログインの抑制とは別である。フェイルクローズで、共有のカウンターのストアに到達できないときもリクエストを拒否する。ボディが `retry_after_seconds` を含むので、Problem Details ではなく、`support_http.WriteRateLimited` が `Content-Type: application/json` で書く。レスポンスは同じ秒数の `Retry-After` ヘッダーも含む。")
model RateLimitedError {
  @doc("常に `rate_limited` である。")
  error: string;
  @doc("再試行の前に待つ秒数。`Retry-After` のレスポンスヘッダーにも繰り返す。")
  retry_after_seconds: int32;
  @doc("コードでローカライズしない呼び出し元のための、英語の代わりのテキスト。ローカライズする UI は、代わりに `rate_limited` を自身のメッセージへ対応付ける。")
  message: string;
}


@doc("SPA の認証のステップの後に示す次の画面、またはクライアントのリダイレクト URI。")
model BrowserFlowResponse {
  next?: string;
  redirect_to?: url;
}


@doc("認可エンドポイントが redirect_uri へコードを届ける方法。送受信の値は OAuth 2.0 Multiple Response Type Encoding Practices と OAuth 2.0 Form Post Response Mode に従う。")
enum ResponseMode {
  Query: "query",
  FormPost: "form_post",
}


@doc("`token_type_hint` と失効の監査イベントが運ぶトークンの種類。送受信の値は RFC 7009 の 2.1 節に従う。")
enum TokenType {
  AccessToken: "access_token",
  RefreshToken: "refresh_token",
}


@doc("トークンを保持者にどう結び付けるか（RFC 7800）。`dpop` は DPoP の公開鍵のサムプリント、`mtls` は mTLS のクライアント証明書のサムプリントである。")
enum SenderConstraintKind {
  Dpop: "dpop",
  Mtls: "mtls",
}


@doc("発行するアクセストークンに適用する送信者の制約。`none` は bearer のトークンを意味する。")
enum AccessTokenSenderConstraint {
  None: "none",
  Dpop: "dpop",
  Mtls: "mtls",
}


@doc("PKCE の `code_challenge` のハッシュの方式（RFC 7636）。このアプリケーションは S256 だけを許し、`plain` は弱いとして拒否する。")
enum CodeChallengeMethod {
  S256: "S256",
}


@doc("AuthorizationCodeFlow の状態機械がとりうる状態。状態機械の節も参照する。")
enum AuthorizationCodeState {
  Received: "received",
  AuthenticationPending: "authentication_pending",
  Authenticated: "authenticated",
  ConsentPending: "consent_pending",
  Consented: "consented",
  CodeIssued: "code_issued",
  Exchanged: "exchanged",
  Rejected: "rejected",
  Expired: "expired",
}


@doc("DeviceCodeFlow の状態機械（RFC 8628）がとりうる状態。状態機械の節も参照する。")
enum DeviceCodeState {
  Issued: "issued",
  UserCodeEntered: "user_code_entered",
  Approved: "approved",
  Denied: "denied",
  Exchanged: "exchanged",
  Expired: "expired",
}


@doc("ApprovalRequestLifecycle の状態機械がとりうる状態。CIBA のトランスポートの語彙ではなく、「事前条件がまだ満たされていない」ことの一般的な形として保持する。`consumed` は `approved` からだけ到達できる終端の状態で、トークンへの一度だけの交換を表す。状態機械の節も参照する。")
enum ApprovalRequestState {
  Pending: "pending",
  Approved: "approved",
  Denied: "denied",
  Expired: "expired",
  Consumed: "consumed",
}


@doc("RefreshTokenLifecycle の状態機械がとりうる状態。`rotated` は子のトークンへ使われたこと、`revoked` は失効したこと、`expired` は期限が切れたことを表す。")
enum RefreshTokenState {
  Active: "Active",
  Rotated: "Rotated",
  Revoked: "Revoked",
  Expired: "Expired",
}


@doc("AuthorizationCodeRecordLifecycle の状態機械がとりうる状態。AuthorizationCodeFlow とは別の軸で、コードそのもののライフサイクルを記述する。")
enum AuthorizationCodeRecordState {
  Issued: "issued",
  Redeemed: "redeemed",
  Expired: "expired",
}


@doc("ConsentLifecycle の状態機械がとりうる状態。GDPR 第 7 条 3 項の撤回の権利により、`granted` から `revoked` への遷移がありうる。")
enum ConsentState {
  Granted: "granted",
  Revoked: "revoked",
  Expired: "expired",
}


@doc("PARRecordLifecycle の状態機械がとりうる状態。`stored` から、`/authorize` が読むと `used` に、期限が切れると `expired` になる。")
enum PARRecordState {
  Stored: "Stored",
  Used: "Used",
  Expired: "Expired",
}


@doc("OAuth 2.0 / OpenID Connect のプロトコルのエラーコード。OAuthError のボディの `error` のメンバーで運ぶ。送受信の値は、RFC 6749 の 4.1.2.1 節と 5.2 節、RFC 6750 の 3.1 節（invalid_token、insufficient_scope）、RFC 8628 の 3.5 節（authorization_pending、slow_down、expired_token）、RFC 8707 の 2 節（invalid_target）、RFC 9449 の 7.1 節（invalid_dpop_proof）、RFC 7591 の 3.2.2 節（invalid_client_metadata、invalid_redirect_uri）、RFC 9126 の 2.2 節（invalid_request_uri）、RFC 9396 の 5 節（invalid_authorization_details）、OpenID Connect Core の 3.1.2.6 節（login_required）、OpenID Connect CIBA Core の 13 節（unknown_user_id、invalid_binding_message）が登録する。")
enum OAuthErrorCode {
  InvalidRequest: "invalid_request",
  InvalidClient: "invalid_client",
  InvalidGrant: "invalid_grant",
  UnauthorizedClient: "unauthorized_client",
  UnsupportedGrantType: "unsupported_grant_type",
  InvalidScope: "invalid_scope",
  InvalidToken: "invalid_token",
  ServerError: "server_error",
  InvalidDpopProof: "invalid_dpop_proof",
  AccessDenied: "access_denied",
  ExpiredToken: "expired_token",
  SlowDown: "slow_down",
  InsufficientScope: "insufficient_scope",
  AuthorizationPending: "authorization_pending",
  InvalidTarget: "invalid_target",
  UnsupportedResponseType: "unsupported_response_type",
  LoginRequired: "login_required",
  InvalidRequestUri: "invalid_request_uri",
  RequestNotSupported: "request_not_supported",
  RequestUriNotSupported: "request_uri_not_supported",
  InvalidClientMetadata: "invalid_client_metadata",
  InvalidRedirectUri: "invalid_redirect_uri",
  InvalidAuthorizationDetails: "invalid_authorization_details",
  UnknownUserId: "unknown_user_id",
  InvalidBindingMessage: "invalid_binding_message",
  TemporarilyUnavailable: "temporarily_unavailable",
}


@doc("FAPI 2.0 の拡張を備えた RFC 7591 のクライアント。`application_id` が null のカタログの外のクライアントも許す。null でないときは同じテナントの `oidc` の Application を指し、一つの Application に結び付くクライアントは一つまでである。")
model OAuth2Client {
  @doc("属するテナント。")
  tenant_id: string = "default";
  @minLength(1)
  @maxLength(128)
  client_id: string;
  @doc("対応する Application。通常の CRUD はこれを変えず、関係を管理するのは Application の一括作成と一括削除だけである。")
  application_id?: string;
  client_secret_hash?: string;
  @maxLength(200)
  client_name?: string;
  client_type: ClientType;
  @doc("リダイレクトを使うグラント（authorization_code）では必須である。client_credentials だけを使うマシン間のクライアントにはない（RFC 6749 の 3.1.2 節）。")
  redirect_uris?: url[];
  grant_types: GrantType[];
  response_types: ResponseType[];
  token_endpoint_auth_method: TokenEndpointAuthMethod;
  scope: string;
  jwks_uri?: url;
  jwks?: JWKS;
  tls_client_auth_subject_dn?: string;
  id_token_signed_response_alg: IDTokenSigningAlgorithm = IDTokenSigningAlgorithm.RS256;
  require_pushed_authorization_requests: boolean = false;
  @doc("PKCE を必須にする明示設定。デフォルトは false。public、認証方式 none、FAPI 2.0 はこの値によらず必須である。")
  require_pkce: boolean = false;
  dpop_bound_access_tokens: boolean = false;
  fapi_profile: FapiProfile = FapiProfile.None;
  first_party: boolean = false;
  @doc("OpenID Connect Back-Channel Logout 1.0 の通知の宛先。設定すると、セッションの失効のたびに、署名したログアウトトークンをこの URI へ POST する。")
  backchannel_logout_uri?: url;
  @doc("RP がログアウトトークンに `sid` のクレームを求めるかどうか。true のときは、`sid` のない対象のセッションには何も配送しない。ブラウザーのセッションのない発行には、通知する対象がないためである。")
  backchannel_logout_session_required: boolean = false;
  @doc("OpenID Connect Front-Channel Logout 1.0 の通知の宛先。`/end_session` のレスポンスは、この URI を指す iframe を含む。")
  frontchannel_logout_uri?: url;
  @doc("iframe の URI に `iss` と `sid` のクエリパラメーターを加えるかどうか。")
  frontchannel_logout_session_required: boolean = false;
  @doc("このクライアントに対するクレームの発行のポリシーで、アプリケーションごとの開示の上書きである。NameID の役割を果たす取得元の属性を `sub` の取得元に使う。ClaimExposed の属性をそもそも開示してよいかは、標準のスコープ（openid、profile、email など）によるスコープと同意で決まり、このポリシーとは独立に先に適用する。このポリシーはその範囲の中で絞り込みと対応付け直しを行い、ID トークンと UserInfo に合わせる。")
  claim_policy: ClaimMappingPolicy;
  created_at: utcDateTime;
  @doc("作成時は `created_at` と等しく、以降はクライアントのメタデータに対する管理操作のたびに更新する。")
  updated_at: utcDateTime;
}


@doc("シークレット方式の OAuth2 のクライアントの認証の資格情報。平文は発行のレスポンスでだけ返し、どのストレージ、イベント、一覧にも現れない。新しいものを発行しても既存の資格情報は変えず、個別に失効させるか期限が切れるまで一致し続ける。移行に停止時間が要らないように、有効期限のない既存の資格情報も許す。")
model ClientSecretCredential {
  id: string;
  client_id: string;
  secret_hash: string;
  created_at: utcDateTime;
  @doc("資格情報が期限切れになる時刻。追加発行する資格情報では必須である。null は、移行前の有効期限のない従来の資格情報、互換のローテーションの現在の資格情報、またはクライアントの登録時に発行した最初の資格情報を表す。動的登録のクライアントには自らシークレットを更新する経路がないので、登録時の資格情報に期限を付けない。")
  expires_at?: utcDateTime;
  @doc("完全に失効させた時刻。`revoked_at` のある資格情報は、`expires_at` にかかわらず認証に使わない。")
  revoked_at?: utcDateTime;
}


@doc("GDPR の同意の記録。状態は ConsentLifecycle の状態機械に従う。`user_id` と `client_id` は既存の User と OAuth2Client を指す。")
model Consent {
  user_id: string;
  @doc("同意の相手のクライアント。`agent_id` とどちらか一方だけを持つ。")
  client_id?: string;
  @doc("代行を許した Agent（REQ-OAUTH2-057）。`client_id` とどちらか一方だけを持つ。")
  agent_id?: string;
  @doc("代行の付与を最後に Token Exchange で使った時刻。クライアントの同意と、まだ使っていない付与では省く。")
  last_used_at?: utcDateTime;
  scopes: string[];
  state: ConsentState;
  created_at: utcDateTime;
  updated_at: utcDateTime;
  granted_at: utcDateTime;
  @doc("通常は `granted_at` に 365 日を加えたもの。")
  expires_at: utcDateTime;
  @doc("状態が `revoked` になった時刻。監査のためのものである。")
  revoked_at?: utcDateTime;
  @doc("RFC 9396：ユーザーが同意した構造化された詳細。発行と交換のときの部分集合の検査の基準である。")
  authorization_details?: AuthorizationDetail[];
}


union BuiltinAuthorizationDetailType {
  "idmagic_approved_operation",
}

@doc("RFC 9396 の `authorization_details` の一要素。IdMagic が定義する種類ごとに形を検証する。")
model AuthorizationDetail {
  @doc("組み込みの種類または管理者が登録した種類の識別子。")
  @minLength(1)
  type: string;
  @doc("RFC 9396：詳細が対象とするリソースサーバーの URI。")
  locations?: string[];
  @doc("RFC 9396：対象に対して許す操作。")
  actions?: string[];
  @doc("RFC 9396：アクセスするデータの種類。")
  datatypes?: string[];
  @doc("RFC 9396：対象のリソースの識別子。")
  identifier?: string;
  @doc("RFC 9396：対象に対する権限の水準。")
  privileges?: string[];
  @doc("種類に固有の構造化されたフィールド。たとえば `instructedAmount` と `creditorAccount`。種類がその意味を定める。")
  fields?: Record<unknown>;
}


@doc("ツールの変更度。`none` は変更しない、`reversible` は取り消せる変更、`irreversible` は取り消せない変更である。ツールが求める段階のスコープを決める（REQ-OAUTH2-083）。")
union ToolChanges {
  "none",
  "reversible",
  "irreversible",
}


@doc("登録者が申告した権限の影響度。省略と personal_data=false を区別する。")
model PermissionImpact {
  changes: "none" | "reversible" | "irreversible";
  personal_data: boolean;
}

@doc("McpResourceServer の運用上の状態。リソースインジケーターの検査を通るのは `active` だけで、`disabled` は新たな発行を拒否し、発行済みのトークンは期限が切れるまで有効なままである。")
enum McpResourceServerState {
  Active: "active",
  Disabled: "disabled",
}


@doc("MCP のリソースサーバー（ツールまたはデータソース）の、テナントに属する登録。正規のリソースの URI と許可するスコープを管理し、Protected Resource Metadata（RFC 9728）とリソースインジケーターの検査（RFC 8707）の基準である。管理は AdminMcpResourcesManage が守る。")
model McpResourceServer {
  @doc("属するテナント。")
  tenant_id: string = "default";
  @doc("登録の一意な識別子（UUID）。テナントをまたいで全体で一意である。")
  @minLength(1)
  id: string;
  @doc("発行するトークンの `aud` に厳密に結び付く正規のリソースの URI。テナントの中で一意である。")
  resource: ResourceIndicator;
  @doc("管理 UI での表示名。")
  @minLength(1)
  @maxLength(200)
  name: string;
  @doc("このリソースにアクセスするときに許す、段階のスコープ以外のスコープの許可リスト。空でもよい。`resource` とともに求めるスコープは、これと段階のスコープ（`mcp.read`、`mcp.write`、`mcp.destructive`）の部分集合でなければならない。段階のスコープの名前は含められない。")
  scopes: string[];
  scope_hints?: Record<PermissionImpact>;
  @doc("接続先宛てのアクセストークンの有効期間の上限（秒）。")
  @minValue(60)
  @maxValue(600)
  access_token_ttl_seconds: int32 = 600;
  @doc("接続先が DPoP の束縛を求めるか。省略した既存の登録も true として扱う（REQ-OAUTH2-137）。")
  dpop_bound_access_tokens_required: boolean = true;
  state: McpResourceServerState = McpResourceServerState.Active;
  created_at: utcDateTime;
  updated_at: utcDateTime;
}


@doc("RFC 8707 の `resource` パラメーター。求めるオーディエンスを指す、フラグメントのない絶対 URI である。トークンごとに一つだけ許し、複数を指定すると `invalid_target` で拒否する。")
model ResourceIndicator {
  @minLength(1)
  value: url;
}


@doc("RFC 9728 の Protected Resource Metadata。レルムの IdMagic API では ApiTokenScopes から、外部のリソースでは McpResourceServer の登録から導く。")
model ProtectedResourceMetadata {
  resource: url;
  @doc("このリソースを守る認可サーバー、すなわち IdMagic の発行者。")
  authorization_servers: url[];
  @doc("外部のリソースでは、段階のスコープと登録のスコープ（REQ-OAUTH2-126）。")
  scopes_supported: string[];
  bearer_methods_supported: string[] = #["header"];
  dpop_signing_alg_values_supported?: string[];
  dpop_bound_access_tokens_required?: boolean;
}


@doc("接続先の登録と同時に保存する、マネージド型の Gateway の上流（REQ-OAUTH2-140）。接続先の `resource` は `{issuer}/mcp/{path}` になる。")
model McpResourceServerRelay {
  path: McpGatewayPath;
  @doc("上流の MCP の入口または REST API の固定の基底 URL。")
  upstream_url: url;
  authentication: "token_exchange" | "upstream_oauth";
  @doc("`upstream_oauth` の上流が使う、登録済みのコネクタの ID。`connector` とは同時に指定できない。")
  connector_id?: string;
  @doc("`upstream_oauth` の上流と同じ保存で作るコネクタ。API アクセストークンには `connectors:write` も求める。")
  connector?: UpstreamOAuthConnectorCreateRequest;
  @doc("検出した認可サーバーに、同じ保存で登録するコネクタ。`connector` と `connector_id` とは同時に指定できない。API アクセストークンには `connectors:write` も求める。")
  discovered_connector?: UpstreamOAuthDiscoveredConnectorRequest;
  @doc("REST の上流でのみ指定する OpenAPI と公開する操作。省略した場合は MCP の上流とする。")
  rest?: McpRestUpstream;
  @doc("公開 URL が受け入れる `Origin` の値。")
  @maxItems(20)
  allowed_origins?: url[];
  @doc("ツールごとの規則（REQ-OAUTH2-123）。")
  gateway_rules?: GatewayRules;
}


@doc("管理者が McpResourceServer を登録または更新する JSON のリクエスト。`resource` と `relay` は作成時にだけ設定できる。")
model McpResourceServerRequest {
  @doc("`relay` のない作成では必須で、`relay` のある作成と更新では指定できない。後から変えると、発行済みのトークンの `aud` の意味が変わってしまうためである。")
  resource?: string;
  @doc("IdMagic 経由で中継する上流。作成でだけ指定できる（REQ-OAUTH2-140）。")
  relay?: McpResourceServerRelay;
  @minLength(1)
  @maxLength(200)
  name: string;
  @doc("MCP サーバー自身が検査するスコープ。作成で省くと空になり、更新で省くと変えない。")
  scopes?: string[];
  @doc("省略は維持、空のオブジェクトは解除。登録したスコープだけを指定できる。")
  scope_hints?: Record<PermissionImpact>;
  @doc("アクセストークンの有効期間の上限（秒）。作成で省くと 600、更新で省くと維持する。")
  @minValue(60)
  @maxValue(600)
  access_token_ttl_seconds?: int32;
  @doc("DPoP の束縛を求めるか。作成で省くと MCP サーバーの保護リソースのメタデータの宣言から決め、更新で省くと維持する（REQ-OAUTH2-137）。")
  dpop_bound_access_tokens_required?: boolean;
  state?: McpResourceServerState;
}


@doc("McpResourceServer の表現。管理 UI の一覧と詳細の表示は同じ表現を返す。")
model McpResourceServerResponse {
  tenant_id: string;
  id: string;
  resource: url;
  name: string;
  scopes: string[];
  scope_hints?: Record<PermissionImpact>;
  @minValue(60)
  @maxValue(600)
  access_token_ttl_seconds: int32;
  dpop_bound_access_tokens_required: boolean;
  state: McpResourceServerState;
  created_at: utcDateTime;
  updated_at: utcDateTime;
}


@doc("セルフホスト型の Gateway の上流が交換で得るトークンの宛先（REQ-OAUTH2-117）。評価の交換先と、交換で発行するトークンの `aud` とスコープになる。")
model McpDownstreamDestination {
  @doc("Gateway の設定の上流の `downstream.resource` と同じ値。`https` の絶対 URL で、上流の接続先の `resource` と異なる。")
  @maxLength(2048)
  resource: url;
  @doc("交換で発行するスコープ。`offline_access` と `account:` で始まるスコープは指定できない。")
  @minItems(1)
  @maxItems(32)
  scopes: string[];
}


@doc("管理 API の McpResourceServer の一覧。")
model McpResourceServerListResponse {
  resource_servers: McpResourceServerResponse[];
}

@doc("Gateway の配置方法。`managed` は IdMagic の `api` プロセスが中継し、`self_hosted` は利用者が配置した `idmagic-mcp-gateway` が中継する。作成後は変えられない。")
enum McpGatewayHosting {
  Managed: "managed",
  SelfHosted: "self_hosted",
}


@doc("Gateway の上流の公開パス。小文字の英数字とハイフンの 1〜63 文字で、先頭と末尾はハイフンでない。`_` は集約のツール名の区切りに使うので含められない（REQ-OAUTH2-127）。")
@pattern("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
scalar McpGatewayPath extends string;


@doc("OpenAPI の操作から公開する MCP のツール（REQ-OAUTH2-135）。")
model McpRestTool {
  operation_id: string;
  @maxLength(128)
  name: string;
  description: string;
}

@doc("REST の上流から公開する操作（REQ-OAUTH2-135）。")
model McpRestUpstream {
  @doc("OpenAPI 3.0 または 3.1 の JSON または YAML 文書。")
  openapi: string;
  @doc("公開する操作の明示的な選択。")
  tools: McpRestTool[];
}

@doc("Gateway が中継する一つの MCP サーバーまたは REST API。上流ごとに一つの接続先が対応する（REQ-OAUTH2-127）。")
model McpGatewayUpstream {
  path: McpGatewayPath;
  @doc("この上流に対応する、同じテナントの接続先の ID。一つの接続先はテナントの中で一つの上流か集約にだけ対応する。マネージド型では、接続先の `resource` が `{issuer}/mcp/{path}` でなければならない。")
  resource_server_id: string;
  @doc("上流の MCP の入口または REST API の固定の基底 URL。マネージド型では必須で、セルフホスト型では持たない（セルフホスト型の上流は設定ファイルに書く）。")
  upstream_url?: url;
  @doc("REST の上流でのみ指定する OpenAPI と公開する操作。省略した場合は MCP の上流とする。")
  rest?: McpRestUpstream;
  @doc("マネージド型の上流の認証の方式。マネージド型では必須である。")
  authentication?: "token_exchange" | "upstream_oauth";
  @doc("`upstream_oauth` の上流のコネクタ ID。")
  connector_id?: string;
  @doc("マネージド型の公開 URL が受け入れる `Origin` の値。")
  @maxItems(20)
  allowed_origins?: url[];
  @doc("マネージド型の Gateway が適用するツールごとの規則（REQ-OAUTH2-123）。セルフホスト型の規則は設定ファイルに書く。")
  gateway_rules?: GatewayRules;
  @doc("セルフホスト型の上流が交換で得るトークンの宛先（REQ-OAUTH2-117）。マネージド型では持たない。")
  downstream?: McpDownstreamDestination;
}


@doc("Gateway の上流の表現。")
model McpGatewayUpstreamResponse {
  ...McpGatewayUpstream;
  @doc("対応する接続先の `resource`。マネージド型では MCP クライアントが接続する公開 URL である。")
  resource: url;
}


@doc("集約に載せる一つの上流と、その上流から載せるツール（REQ-OAUTH2-129）。")
model McpGatewayAggregationMember {
  @doc("同じ Gateway の上流の公開パス。")
  upstream_path: McpGatewayPath;
  @doc("載せるツールの元の名前。省くとその上流のすべてのツールを載せる。")
  @maxItems(200)
  tools?: string[];
}


@doc("マネージド型の Gateway の、複数の上流を一つの公開 URL に集めた接続先（REQ-OAUTH2-129）。ツール名は `{upstream_path}_{元のツール名}` になる。")
model McpGatewayAggregation {
  path: McpGatewayPath;
  @doc("集約に対応する、同じテナントの接続先の ID。接続先の `resource` は `{issuer}/mcp/{path}` でなければならない。")
  resource_server_id: string;
  @minItems(1)
  @maxItems(20)
  members: McpGatewayAggregationMember[];
}


@doc("集約の表現。")
model McpGatewayAggregationResponse {
  ...McpGatewayAggregation;
  @doc("対応する接続先の `resource`。MCP クライアントが接続する公開 URL である。")
  resource: url;
}


@doc("管理者が McpGateway を作成または更新する JSON のリクエスト。更新で省いた項目は変えない。`upstreams` と `aggregations` は送ると一覧全体を置き換える。")
model McpGatewayRequest {
  @doc("作成時は必須で、更新では変えられない。")
  hosting?: McpGatewayHosting;
  @minLength(1)
  @maxLength(200)
  name?: string;
  @doc("承認の API と上流へのトークン交換を行う同じテナントの機密クライアント。テナントの中で一つの Gateway にだけ束縛できる。作成時は必須である。")
  client_id?: string;
  @maxItems(50)
  upstreams?: McpGatewayUpstream[];
  @doc("マネージド型だけが持てる。")
  @maxItems(20)
  aggregations?: McpGatewayAggregation[];
}


@doc("Gateway の登録の表現。接続先とは別に、配置方法、Gateway のクライアント、上流、集約を持つ（REQ-OAUTH2-127）。管理は AdminMcpResourcesManage が守る。")
model McpGatewayResponse {
  tenant_id: string;
  id: string;
  name: string;
  hosting: McpGatewayHosting;
  client_id: string;
  upstreams: McpGatewayUpstreamResponse[];
  aggregations: McpGatewayAggregationResponse[];
  @doc("マネージド型の Gateway 専用の下流 DPoP の公開鍵。`token_exchange` の上流は、この鍵に束縛したトークンだけを受け付ける。秘密の要素は含めない。")
  gateway_dpop_jwk?: Record<unknown>;
  created_at: utcDateTime;
  updated_at: utcDateTime;
}


@doc("管理 API の McpGateway の一覧。")
model McpGatewayListResponse {
  gateways: McpGatewayResponse[];
}


@doc("リフレッシュトークンのストアの記録。平文の値は保存しない。状態は RefreshTokenLifecycle の状態機械に従う。テナントはトークンの行に重複して保持せず、全体で識別される User と OAuth2Client から導き、両者がテナントの中にあるという不変条件はユースケースが確かめる。")
model RefreshTokenRecord {
  id: string;
  @doc("SHA-256 のハッシュ。")
  hash: string;
  @doc("一回の認可コードの交換から派生したすべてのトークンが共有する識別子。")
  family_id: string;
  parent_id?: string;
  client_id: string;
  user_id: string;
  scopes: string[];
  state: RefreshTokenState;
  created_at: utcDateTime;
  updated_at: utcDateTime;
  issued_at: utcDateTime;
  expires_at: utcDateTime;
  @doc("絶対の期限。ローテーションでは延びない。")
  absolute_expires_at: utcDateTime;
  sender_constraint?: RefreshTokenSenderConstraint;
  @doc("元の AuthorizationCodeRecord の `sid`（OIDC のセッションの id）。ローテーションは親の値をそのまま引き継ぐ。null は、client_credentials のようなブラウザーのセッションのない発行を意味する。値が Authentication の SessionEnded の `sessionId` と一致するすべてのファミリー（複数のクライアントにまたがることがある）をこのフィールドで解決するので、セッションの失効はそれらをまとめて RevokeToken へ移す。")
  sid?: string;
  @doc("元のリソースインジケーター（`AuthorizationCodeRecord.resource`）。ローテーションは親の値をそのまま引き継ぐので、以降もオーディエンスは同じ McpResourceServer に厳密に限られる。null は `resource` のない発行を意味する。")
  resource?: ResourceIndicator;
}


@doc("あるブラウザーのセッション（`sid`）が特定の OAuth2Client に認証の結果を発行したことの記録（RP の参加）。`sid` は Authentication の `LoginSession.id` に等しく、RP の間で共有する。セッションの状態そのものはここに写さず、セッションを失効させたときにフロントチャネルとバックチャネルのログアウトで通知する RP を解決するための索引としてだけ存在する。")
model ClientSession {
  @doc("OIDC のセッションの id。`LoginSession.id` に等しい。")
  sid: string;
  client_id: string;
  @doc("属するテナント。")
  tenant_id: string = "default";
  first_issued_at: utcDateTime;
  @doc("同じ RP への再発行（再認可）のたびに更新する。通知先の解決には影響しない。")
  last_issued_at: utcDateTime;
}


@doc("一回のバックチャネルログアウトの配送の試行の記録。この記録を作る前に、ローカルのセッションとリフレッシュトークンの失効はすでに確定しており、配送の失敗はそれを元に戻さない。配送そのものは、Jobs の境界づけられたコンテキストの永続ジョブ（`kind=backchannel_logout_delivery`）に委ねる。")
model LogoutNotification {
  id: string;
  @doc("属するテナント。")
  tenant_id: string = "default";
  @doc("通知の対象の OIDC のセッションの id。")
  sid: string;
  @doc("通知する RP。")
  client_id: string;
  @doc("発行したログアウトトークンの `jti`。RP はリプレイの検出に、IdMagic は監査での関連付けに使う。")
  logout_token_jti: string;
  @doc("配送先。配送を始めた時点の、クライアントの `backchannel_logout_uri` のスナップショットである。")
  target_uri: url;
  state: LogoutNotificationState;
  attempts: int64 = 0;
  last_error?: string;
  @doc("配送の実行を関連付ける、Jobs モジュールの `JobRef.id`。")
  job_id?: string;
  created_at: utcDateTime;
  delivered_at?: utcDateTime;
}


@doc("LogoutNotification の配送の状態。Jobs の JobStatus とは一対一に対応せず、配送そのものが成功したかどうかだけを示し、ジョブ自身の再試行とリースは Jobs が扱う。")
enum LogoutNotificationState {
  Pending: "Pending",
  Delivered: "Delivered",
  Failed: "Failed",
}


@doc("フローを追跡するサーバー内部の中間の状態。")
model AuthorizationRequest {
  id: string;
  @doc("属するテナント。")
  tenant_id: string = "default";
  state: AuthorizationCodeState;
  client_id: string;
  redirect_uri: url;
  @doc("要求が `redirect_uri` を省き、登録が一件の登録値で `redirect_uri` を埋めたときだけ `true`。RFC 6749 の 4.1.3 節に従い、トークン要求で `redirect_uri` を省けるかを決める。")
  redirect_uri_omitted?: boolean;
  response_type: ResponseType;
  scope: string;
  state_param?: string;
  nonce?: string;
  code_challenge?: string;
  code_challenge_method?: CodeChallengeMethod;
  prompt?: string;
  max_age?: int64;
  par_request_uri?: string;
  user_id?: string;
  auth_time?: int64;
  @doc("認証が成功した方式。`advance(authenticate_user)` が AuthenticationContext から伝える。")
  amr?: string[];
  @doc("AuthenticationContextPolicy に従って amr から導いた URN。")
  acr?: string;
  @doc("クライアントが `/authorize` に与えた `acr_values` パラメーター（RFC 8176）。ステップアップを決める。")
  acr_values?: string;
  @doc("`advance(authenticate_user)` が `AuthenticationContext.session_id` から伝える OIDC のセッションの id で、Authentication モジュールの `LoginSession.id` に等しい。AuthorizationCodeRecord、RefreshTokenRecord、IdTokenClaims へ引き継ぎ、セッションの失効が始めるファミリーの失効と、フロントチャネルとバックチャネルのログアウトの両方を関連付ける。")
  sid?: string;
  @doc("RFC 9396：クライアントが求めた構造化された詳細。検証済みで、登録した種類に合うものだけを保持する。")
  authorization_details?: AuthorizationDetail[];
  created_at: utcDateTime;
  expires_at: utcDateTime;
}


@doc("発行した認可コードの永続的な記録。コードそのものは短命である。状態は AuthorizationCodeRecordLifecycle に従い、これは AuthorizationCodeFlow とは別の軸で、コードそのもののライフサイクルを記述する。")
model AuthorizationCodeRecord {
  code: string;
  @doc("属するテナント。")
  tenant_id: string = "default";
  authorization_request_id: string;
  client_id: string;
  user_id: string;
  scopes: string[];
  redirect_uri: url;
  @doc("認可リクエストから引き継ぐ。`true` のときだけ、`redirect_uri` を省いた交換を受け入れる。")
  redirect_uri_omitted?: boolean;
  code_challenge?: string;
  code_challenge_method?: CodeChallengeMethod;
  nonce?: string;
  auth_time: int64;
  @doc("認可リクエストから引き継いだ認証の方式。ID トークンとアクセストークンに出力する。")
  amr?: string[];
  @doc("認可リクエストから引き継いだ ACR の URN。ID トークンとアクセストークンに出力する。")
  acr?: string;
  @doc("認可リクエストから引き継いだ OIDC のセッションの id。ID トークンの `sid` のクレームと、発行する RefreshTokenRecord の `sid` へ伝わる。")
  sid?: string;
  @doc("RFC 9396：同意した構造化された詳細。交換はこれを発行するトークンに反映する。")
  authorization_details?: AuthorizationDetail[];
  state: AuthorizationCodeRecordState;
  issued_at: utcDateTime;
  expires_at: utcDateTime;
  @doc("状態が `redeemed` になった時刻。監査のためのものである。")
  redeemed_at?: utcDateTime;
  @doc("成功した交換が発行したリフレッシュのファミリー。リプレイを検出したときにファミリーを失効させるのに使う。")
  issued_family_id?: string;
}


@doc("Pushed Authorization Request の保存した記録。状態は PARRecordLifecycle に従う。")
model PARRecord {
  request_uri: string;
  @doc("属するテナント。")
  tenant_id: string = "default";
  client_id: string;
  parameters: Record<string>;
  state: PARRecordState;
  issued_at: utcDateTime;
  expires_at: utcDateTime;
}


@doc("RFC 8628 のデバイス認可の記録。`device_code` はハッシュだけを保存する。")
model DeviceAuthorization {
  device_code_hash: string;
  @doc("属するテナント。")
  tenant_id: string = "default";
  @doc("紛らわしい文字を避けた短いコード。")
  user_code: string;
  client_id: string;
  scopes: string[];
  state: DeviceCodeState;
  user_id?: string;
  auth_time?: int64;
  interval_seconds: int64;
  last_polled_at?: utcDateTime;
  issued_family_id?: string;
  issued_at: utcDateTime;
  expires_at: utcDateTime;
}


@doc("人が確定するまでクライアントのリクエストを保留する承認のリクエスト。判断の状態と内容は CIBA のトランスポートの管理情報とは分けて保持するが、競合する判断と問い合わせが一つのストアの境界の中で直列化するように、同じ記録に置く。`id` は UUID で、`auth_req_id` は SHA-256 のハッシュだけを索引として保存する。")
model ApprovalRequest {
  tool_name?: string;
  @doc("承認を求めた Gateway が申告したツールの変更度（REQ-OAUTH2-093）。Gateway の申告であり、IdMagic は確かめない。")
  tool_impact?: ToolChanges;
  id: string;
  @doc("属するテナント。")
  tenant_id: string = "default";
  @doc("承認のリクエストを起こしたクライアント。")
  client_id: string;
  @doc("クライアントに結び付いた Agent があれば、その Agent。承認の画面と、発行するトークンの `agent_id` のクレームに使う。")
  agent_id?: string;
  @doc("判断する User の `sub`。`login_hint` または `id_token_hint` から解決し、以降はその User だけが判断できる。")
  user_id: string;
  @doc("承認されたときに発行するトークンのスコープ。")
  scopes: string[];
  @doc("RFC 9396：承認の対象の構造化された権限のリクエスト。承認の画面は、人が読めるようにこれを描画する。")
  authorization_details?: AuthorizationDetail[];
  @doc("誤ったリクエストを取り違えて承認しないように、承認の画面に示す短い識別のテキスト（CIBA Core の 7.1 節、`binding_message`）。")
  @maxLength(64)
  binding_message?: string;
  state: ApprovalRequestState;
  @doc("起票者。`client_backchannel` は CIBA で要求したクライアント、`resource_server` は評価で起票したリソースサーバーである。省略は `client_backchannel` を表す。")
  initiator?: "client_backchannel" | "resource_server";
  @doc("`initiator` が `resource_server` のとき、起票した登録。")
  resource_server_id?: string;
  @doc("CIBA の `auth_req_id` の SHA-256 のハッシュ。トランスポートの層の索引であり、判断の意味には関わらない。CIBA の起票だけが持つ。")
  auth_req_id_hash?: string;
  @doc("トランスポートの管理情報。クライアントに守らせる問い合わせの最小の間隔（秒）である。`slow_down` のたびに増える。CIBA の起票だけが持つ。")
  interval_seconds?: int64;
  @doc("トランスポートの管理情報。最後に問い合わせた時刻である。`slow_down` を決める。")
  last_polled_at?: utcDateTime;
  requested_at: utcDateTime;
  expires_at: utcDateTime;
  decided_at?: utcDateTime;
  consumed_at?: utcDateTime;
}


@doc("送信者の制約の証明（RFC 7800）。")
model SenderConstraintCnf {
  @doc("DPoP の鍵の SHA-256 のサムプリント（RFC 9449 の 6.1 節）。")
  jkt?: string;
  @doc("mTLS のクライアント証明書のサムプリント（`x5t#S256`、RFC 8705）。")
  x5t_s256?: string;
}


@doc("DPoP の証明の JWT のクレーム（RFC 9449 の 4.2 節）。`typ` は `dpop+jwt` で、公開鍵は `jwk` ヘッダーで提示する。")
model DpopProofClaims {
  @doc("証明ごとに一意な識別子。リプレイのウィンドウの中では再利用できない。")
  jti: string;
  @doc("対象のリクエストの HTTP のメソッド。")
  htm: string;
  @doc("対象のリクエストの、クエリとフラグメントを除いた HTTP の URI。")
  htu: url;
  @doc("証明を発行した時刻。許容する時計のずれの外のものは拒否する。")
  iat: utcDateTime;
  @doc("提示するアクセストークンの SHA-256 の base64url（RFC 9449 の 4.3 節）。保護されたリソースへのアクセスでは必須で、まだそのトークンのないトークンエンドポイントでは含まない。")
  ath?: string;
}


@doc("リフレッシュトークンに付く送信者の制約。発行時に結び付けたもの、すなわち DPoP の鍵のサムプリントまたは mTLS の証明書のサムプリントを保持する。")
model RefreshTokenSenderConstraint {
  type: SenderConstraintKind;
  jkt?: string;
  x5t_s256?: string;
}


@doc("JWT のアクセストークンのクレーム（RFC 9068）。TTL は 600 秒である。")
model AccessTokenClaims {
  iss: url;
  @doc("`client_credentials` では client_id に等しい。")
  sub: string;
  aud: Audience;
  client_id: string;
  @doc("空白で区切ったスコープ。")
  scope: string;
  @doc("Unix エポックからの秒数")
  exp: int64;
  iat: int64;
  nbf?: int64;
  jti: string;
  auth_time?: int64;
  acr?: string;
  amr?: string[];
  cnf?: SenderConstraintCnf;
  @doc("RFC 8693 の 4.1 節の `act` のクレーム。委任の現在の操作者を示す。`subject_token` が `act` を含んでいたときは入れ子になる。")
  act?: Record<unknown>;
  @doc("RFC 8693 の 4.4 節の `may_act` のクレーム。サブジェクトに代わって操作してよい操作者を示す。")
  may_act?: Record<unknown>;
  @doc("RFC 9396：トークンに結び付く構造化された詳細。リソースサーバーの検査点である。後方互換のために任意とする。")
  authorization_details?: AuthorizationDetail[];
  @doc("トークンを発行した対象の Agent の id。発行するクライアントが Agent に結び付いているときだけ含む。トークンが人でない主体のものであることを示し、イントロスペクションはこれを読んで委任のモードを導く（REQ-OAUTH2-049）。Agent の種類については何も示さない。`supervised` の Agent のトークンも同じクレームを含み、それを許した承認は代わりに監査証跡で追跡できる（REQ-OAUTH2-050）。")
  agent_id?: string;
}


@doc("OpenID Connect の ID トークンのクレーム。TTL は 3600 秒である。")
model IdTokenClaims {
  iss: url;
  sub: string;
  aud: Audience;
  exp: int64;
  iat: int64;
  auth_time: int64;
  @doc("OIDC のセッションの id（OpenID Connect Front-Channel Logout 1.0 と Back-Channel Logout 1.0）。ブラウザーのセッションに結び付く発行のときだけ含む。RP はこれを `id_token_hint` として `/end_session` へ送り返し、フロントチャネルとバックチャネルのログアウトを関連付ける。")
  sid?: string;
  nonce?: string;
  acr?: string;
  amr?: string[];
  azp?: string;
  at_hash?: string;
  c_hash?: string;
  name?: string;
  preferred_username?: string;
  email?: string;
  email_verified?: boolean;
  @doc("スコープから決まる属性のクレーム（ClaimsForScopes）と、クライアントごとの ClaimMapping のクレームのポリシーを合わせた追加のクレーム。キーが標準のクレームと衝突するときは、標準のクレームを優先する。")
  additional_claims?: Record<unknown>;
}


@doc("文字列、または一つ以上の文字列の配列（JWT、RFC 7519 の 4.1.3 節）。")
model Audience {
  @doc("JSON の文字列、または一つ以上の JSON の文字列の配列。")
  one_or_many: string | string[];
}


@doc("RFC 8414 と OpenID Connect Discovery 1.0 のメタデータ。")
model DiscoveryDocument {
  issuer: url;
  authorization_endpoint: url;
  token_endpoint: url;
  userinfo_endpoint: url;
  jwks_uri: url;
  introspection_endpoint: url;
  revocation_endpoint: url;
  pushed_authorization_request_endpoint: url;
  device_authorization_endpoint: url;
  @doc("CIBA Core の 4 節：バックチャネル認証のエンドポイント。CIBA を提供するときだけ示す。")
  backchannel_authentication_endpoint?: url;
  @doc("CIBA Core の 4 節：実装したトークンの配送のモード。この実装は poll だけを提供し、ping も push も示さない。")
  backchannel_token_delivery_modes_supported?: string[] = #["poll"];
  @doc("CIBA Core の 4 節：`user_code` のパラメーターには対応しない。承認の画面はユーザー自身の認証済みのセッションとステップアップで守るので、二つ目の共有のシークレットは含めない。")
  backchannel_user_code_parameter_supported?: boolean = false;
  registration_endpoint: url;
  end_session_endpoint?: url;
  frontchannel_logout_supported: boolean = true;
  frontchannel_logout_session_supported: boolean = true;
  backchannel_logout_supported: boolean = true;
  backchannel_logout_session_supported: boolean = true;
  check_session_iframe?: url;
  scopes_supported: string[] = #["openid", "profile", "email", "phone", "address", "custom_attribute", "offline_access", "idmagic.admin", "idmagic.account", "account:read", "account:write", "account:mfa:write", "account:sessions:write", "account:consents:write", "account:password:write"];
  response_types_supported: ResponseType[];
  response_modes_supported?: ResponseMode[];
  grant_types_supported: GrantType[];
  token_endpoint_auth_methods_supported: TokenEndpointAuthMethod[];
  @doc("`private_key_jwt` の client assertion の受理方式。`spiffe_jwt` と `federated_jwt` のアサーションは信頼設定の鍵で検証し、この値に従わない。発行する ID トークンと DPoP の方式から独立して広告する。")
  token_endpoint_auth_signing_alg_values_supported: string[] = #["PS256", "ES256", "PS384"];
  introspection_endpoint_auth_methods_supported: TokenEndpointAuthMethod[] = #[TokenEndpointAuthMethod.ClientSecretBasic, TokenEndpointAuthMethod.PrivateKeyJwt, TokenEndpointAuthMethod.TlsClientAuth, TokenEndpointAuthMethod.SpiffeJwt, TokenEndpointAuthMethod.FederatedJwt];
  revocation_endpoint_auth_methods_supported: TokenEndpointAuthMethod[] = #[TokenEndpointAuthMethod.ClientSecretBasic, TokenEndpointAuthMethod.PrivateKeyJwt, TokenEndpointAuthMethod.TlsClientAuth, TokenEndpointAuthMethod.SpiffeJwt, TokenEndpointAuthMethod.FederatedJwt, TokenEndpointAuthMethod.None];
  id_token_signing_alg_values_supported: IDTokenSigningAlgorithm[];
  code_challenge_methods_supported: CodeChallengeMethod[];
  require_pushed_authorization_requests: boolean;
  require_pkce: boolean;
  authorization_response_iss_parameter_supported?: boolean;
  dpop_signing_alg_values_supported?: SignatureAlgorithm[];
  tls_client_certificate_bound_access_tokens?: boolean;
  @doc("ID-JAG を発行できることを示す（draft-ietf-oauth-identity-assertion-authz-grant-05 の 7.1 節）。")
  identity_chaining_requested_token_types_supported?: string[];
  @doc("ID-JAG の署名の方式。")
  id_jag_signing_alg_values_supported?: string[];
  @doc("処理できる認可グラントのプロファイル。信頼する発行者の一覧ではない（同 7.2 節）。")
  authorization_grant_profiles_supported?: string[];
  @doc("client_id を、HTTPS の URL である Client ID Metadata Document として、リクエストのたびに解決してもよいことを示す。")
  client_id_metadata_document_supported: boolean = true;
  subject_types_supported: string[] = #["public"];
  claims_supported?: string[] = #["sub", "iss", "aud", "exp", "iat", "auth_time", "nonce", "acr", "amr", "azp", "name", "given_name", "family_name", "preferred_username", "email", "email_verified", "updated_at"];
  acr_values_supported?: string[] = #["urn:idmagic:acr:pwd", "urn:idmagic:acr:mfa"];
  ui_locales_supported?: string[] = #["en", "ja"];
  @doc("RFC 9396：このテナントが受け付ける `authorization_details` の種類。組み込みの種類を広告する。")
  authorization_details_types_supported?: string[];
}


@doc("ID トークンとして発行できる署名方式。通常の OIDC は RS256 または PS256、FAPI 2.0 は PS256 の明示指定だけを受け入れる。DPoP と client assertion の方式はこの列挙で決めない。")
enum IDTokenSigningAlgorithm {
  RS256: "RS256",
  PS256: "PS256",
}

@doc("`/register` への動的クライアント登録のリクエストのボディ（RFC 7591）。結果の OAuth2Client はここから導く。ID トークンの方式は省略時に RS256 とし、FAPI 2.0 では PS256 の明示指定を必須とする。`require_pkce` は PKCE の追加の必須化を指定でき、public と FAPI 2.0 の必須条件を解除しない。")
model ClientRegistrationRequest {
  @doc("認可のリダイレクト URI。空のフラグメントも許さず、クエリは保持する。")
  redirect_uris: url[];
  client_name?: string;
  client_type?: ClientType;
  @doc("省くと `authorization_code` だけと読む（RFC 7591 の 2 節）。")
  grant_types?: GrantType[];
  response_types?: ResponseType[];
  token_endpoint_auth_method?: TokenEndpointAuthMethod;
  scope?: string;
  jwks_uri?: url;
  jwks?: JWKS;
  tls_client_auth_subject_dn?: string;
  @doc("省略時は RS256。FAPI 2.0 は PS256 だけを受け入れ、未対応方式は invalid_client_metadata で拒否する。")
  id_token_signed_response_alg?: IDTokenSigningAlgorithm;
  fapi_profile?: FapiProfile;
  require_pkce?: boolean;
  require_pushed_authorization_requests?: boolean;
  dpop_bound_access_tokens?: boolean;
  backchannel_logout_uri?: url;
  backchannel_logout_session_required?: boolean;
  frontchannel_logout_uri?: url;
  frontchannel_logout_session_required?: boolean;
  @doc("RP-Initiated Logout の戻り先（OpenID Connect RP-Initiated Logout 1.0 の 3.1 節）。ホストのある HTTPS の URL だけを受け付け、利用者情報とフラグメントを拒否する。省くと空の一覧を保存し、`redirect_uris` を戻り先に使わない。")
  post_logout_redirect_uris?: url[];
}


@doc("クライアントが自らホストする HTTPS の URL から取得する Client ID Metadata Document。client_id は取得 URL と完全一致する。認証方式は省略または none と private_key_jwt を受け入れ、後者は公開鍵情報と PKCE を必須にし、authorization_code と refresh_token だけを許す。")
model ClientIDMetadataDocument {
  @doc("取得元の URL と完全に一致しなければならない。")
  client_id: url;
  client_name: string;
  client_uri?: url;
  logo_uri?: url;
  redirect_uris: url[];
  grant_types?: GrantType[];
  response_types?: ResponseType[];
  @doc("ないときは none と読む。none と private_key_jwt 以外は拒否する。")
  token_endpoint_auth_method?: TokenEndpointAuthMethod;
  @doc("private_key_jwt の公開 JWK Set。空の鍵集合と秘密鍵を拒否し、jwks_uri との同時指定も拒否する。")
  jwks?: JWKS;
  @doc("private_key_jwt の公開鍵の HTTPS URL。jwks とどちらか一方だけを指定する。取得は SSRF 対策済みの経路を使う。")
  jwks_uri?: url;
  @doc("ないときは `openid` だけを許す。")
  scope?: string;
}


@doc("管理者が、自身のテナントに OAuth のクライアントを作成する。生成した `client_secret` は作成のレスポンスで一度だけ返す。")
model AdminOAuth2ClientCreateRequest {
  @doc("事前登録の代わりに許可する Client ID Metadata Document の URL（REQ-OAUTH2-118）。この URL をクライアントの `client_id` にし、名前、リダイレクト URI、グラント、認証方式、鍵は文書から得る。指定したときは `scope` だけを合わせて指定でき、`scope` は文書の `scope` によらない上限になる。作成したクライアントは、Agent に束縛するまで使えない。")
  @maxLength(2048)
  client_id_metadata_document?: url;
  @doc("認可のリダイレクト URI。空のフラグメントも許さず、クエリは保持する。`client_id_metadata_document` を省くとき必須である。")
  redirect_uris?: url[];
  @maxLength(200)
  client_name?: string;
  client_type?: ClientType;
  @doc("`client_id_metadata_document` を省くとき必須である。")
  grant_types?: GrantType[];
  response_types?: ResponseType[];
  token_endpoint_auth_method?: TokenEndpointAuthMethod;
  scope?: string;
  jwks_uri?: url;
  jwks?: JWKS;
  tls_client_auth_subject_dn?: string;
  @doc("省略時は RS256。FAPI 2.0 は PS256 の明示指定を必須とする。")
  id_token_signed_response_alg?: IDTokenSigningAlgorithm;
  fapi_profile?: FapiProfile;
  require_pkce?: boolean;
  require_pushed_authorization_requests?: boolean;
  dpop_bound_access_tokens?: boolean;
  backchannel_logout_uri?: url;
  backchannel_logout_session_required?: boolean;
  frontchannel_logout_uri?: url;
  frontchannel_logout_session_required?: boolean;
}


@doc("管理者がクライアントのメタデータを更新する。client_id、認証の方式、シークレットは変えない。シークレットのローテーションには専用のエンドポイントがある。")
model AdminOAuth2ClientUpdateRequest {
  @maxLength(200)
  client_name?: string;
  @doc("認可のリダイレクト URI。指定された URI は、空のフラグメントも許さず、クエリは保持する。省略時は保存済みの値を保持する。")
  redirect_uris?: url[];
  grant_types?: GrantType[];
  response_types?: ResponseType[];
  scope?: string;
  require_pkce?: boolean;
  require_pushed_authorization_requests?: boolean;
  dpop_bound_access_tokens?: boolean;
  backchannel_logout_uri?: url;
  backchannel_logout_session_required?: boolean;
  frontchannel_logout_uri?: url;
  frontchannel_logout_session_required?: boolean;
}


@doc("管理 API でのクライアントの表現。`client_secret` と `client_secret_hash` は意図して契約に含めない。")
model AdminOAuth2ClientResponse {
  tenant_id: string;
  client_id: string;
  client_name?: string;
  client_type: ClientType;
  redirect_uris: url[];
  grant_types: GrantType[];
  response_types: ResponseType[];
  token_endpoint_auth_method: TokenEndpointAuthMethod;
  scope: string;
  require_pkce: boolean;
  jwks_uri?: url;
  jwks?: JWKS;
  tls_client_auth_subject_dn?: string;
  id_token_signed_response_alg: IDTokenSigningAlgorithm;
  require_pushed_authorization_requests: boolean;
  dpop_bound_access_tokens: boolean;
  fapi_profile: FapiProfile;
  backchannel_logout_uri?: url;
  backchannel_logout_session_required: boolean;
  frontchannel_logout_uri?: url;
  frontchannel_logout_session_required: boolean;
  created_at: utcDateTime;
  updated_at: utcDateTime;
}


@doc("クライアントの作成のレスポンス。`client_secret` は、生成したときだけ一度返す。")
model AdminOAuth2ClientCreateResponse {
  client: AdminOAuth2ClientResponse;
  client_secret?: string;
}


@doc("テナントのクライアント。")
model AdminOAuth2ClientListResponse {
  clients: AdminOAuth2ClientResponse[];
}


@doc("Application のエディターが示す、シークレットの資格情報の機微でないメタデータ。状態は `revoked_at`、`expires_at`、評価の時刻の順に導く。")
model ClientSecretCredentialMetadata {
  id: string;
  created_at: utcDateTime;
  expires_at?: utcDateTime;
  revoked_at?: utcDateTime;
  status: ClientSecretCredentialStatus;
}


@doc("既存の資格情報を変えずに、有効期限付きの追加のクライアントシークレットを発行するリクエスト。`expires_in_days` は省くと 90 で、受け付けるのは 1 から 730 日だけである。")
model IssueClientSecretRequest {
  expires_in_days?: int64;
}


@doc("追加で発行したシークレットを一度だけ返すレスポンス。既存のシークレットもハッシュも、平文を再び読む方法も含まない。")
model IssueClientSecretResponse {
  client_secret: string;
  credential: ClientSecretCredentialMetadata;
  credentials: ClientSecretCredentialMetadata[];
}


@doc("資格情報を一つ失効させた後の、機微でない資格情報のメタデータ。シークレットもハッシュも含まない。")
model RevokeClientSecretResponse {
  credentials: ClientSecretCredentialMetadata[];
}


@doc("既存のシークレットを何日重ねるかを指定するローテーションのリクエスト。0 は即座に失効させ、1 から 30 は猶予を与え、省くと 7 日である。")
model RotateClientSecretRequest {
  grace_days?: int64;
}


@doc("新しいシークレットを一度だけ返すローテーションのレスポンス。後から読む API はない。")
model RotateClientSecretResponse {
  client_secret: string;
  grace_until?: utcDateTime;
  credentials: ClientSecretCredentialMetadata[];
}


@doc("管理 API でのテナントの Consent の表現。client_id と user_id は UUID なので、解決した人が読める名前（`client_name` と `preferred_username`）を表示のために並べて返す。")
model AdminConsentResponse {
  user_id: string;
  @doc("user_id から解決した表示名。該当する User が見つからないときは省く。")
  preferred_username?: string;
  client_id: string;
  @doc("client_id から解決した表示名。`OAuth2Client.client_name`、Application のカタログの名前の順に解決し、どちらもなければ client_id そのものを使う。")
  client_name: string;
  scopes: string[];
  state: ConsentState;
  granted_at: utcDateTime;
  expires_at: utcDateTime;
  revoked_at?: utcDateTime;
}


@doc("テナントの Consent。")
model AdminConsentListResponse {
  consents: AdminConsentResponse[];
}


@doc("本人が代行を付与できる Agent の一つ。")
model DelegableAgentResponse {
  agent_id: string;
  name: string;
  @doc("所有者の表示名。解決できないときは省く。")
  owner_name?: string;
}


@doc("本人が代行を付与できる、所属テナントの `Active` な Agent の一覧。")
model DelegableAgentListResponse {
  agents: DelegableAgentResponse[];
}


@doc("本人が Agent へ代行を付与するリクエスト。")
model AgentDelegationGrantRequest {
  agent_id: string;
  @doc("代行を許すスコープ。空は拒否する。")
  @minItems(1)
  scopes: string[];
  @doc("付与の期限。省くと 365 日後である。過去か 365 日より先は拒否する。")
  expires_at?: utcDateTime;
}


@doc("本人の代行の付与（セルフサービス）。")
model AccountAgentDelegationResponse {
  agent_id: string;
  agent_name: string;
  @doc("所有者の表示名。解決できないときは省く。")
  owner_name?: string;
  scopes: string[];
  state: ConsentState;
  granted_at: utcDateTime;
  expires_at: utcDateTime;
  last_used_at?: utcDateTime;
}


@doc("本人の `Granted` の代行の付与の一覧。")
model AccountAgentDelegationListResponse {
  delegations: AccountAgentDelegationResponse[];
  scope_hints: Record<PermissionImpact>;
}


@doc("管理 API でのテナントの代行の付与の表現。参照だけで、管理者は付与も撤回もできない。")
model AdminAgentDelegationResponse {
  user_id: string;
  @doc("user_id から解決した表示名。該当する User が見つからないときは省く。")
  preferred_username?: string;
  agent_id: string;
  agent_name: string;
  scopes: string[];
  state: ConsentState;
  granted_at: utcDateTime;
  expires_at: utcDateTime;
  revoked_at?: utcDateTime;
  last_used_at?: utcDateTime;
}


@doc("テナントの代行の付与のページ。")
model AdminAgentDelegationListResponse {
  delegations: AdminAgentDelegationResponse[];
}


@doc("エンドユーザー自身の接続済みのアプリケーション、すなわち有効な Consent（セルフサービス）。")
model AccountConsentListResponse {
  consents: AccountConsentResponse[];
}


@doc("`application/x-www-form-urlencoded` で送るトークンエンドポイントのリクエスト。")
model TokenRequest {
  grant_type: GrantType;
  code?: string;
  redirect_uri?: string;
  code_verifier?: string;
  refresh_token?: string;
  device_code?: string;
  @doc("CIBA のグラント（`urn:openid:params:grant-type:ciba`）の `auth_req_id`。承認が確定するまでは `authorization_pending` または `slow_down` を返し、確定した後はちょうど一度だけトークンと交換する。")
  auth_req_id?: string;
  @doc("draft-ietf-oauth-identity-assertion-authz-grant-05：`requested_token_type` が `urn:ietf:params:oauth:token-type:id-jag` のトークン交換で、ID-JAG の宛先にするリソースの認可サーバーの発行者識別子。1 個だけ指定する。アクセストークンを求めるトークン交換では受け付けず、`invalid_target` で拒否する。")
  audience?: string;
  @doc("JWT の認可グラントで提示する ID-JAG または WAG。WAG は JWT Bearer グラントで提示する。")
  assertion?: string;
  client_id?: string;
  client_secret?: string;
  client_assertion?: string;
  client_assertion_type?: string;
  @doc("リフレッシュのグラントでは元の付与の部分集合だけを要求でき、省略時は元の範囲を使う。アクセストークンを絞っても、新しいリフレッシュトークンのスコープは親と同じに保つ。")
  scope?: string;
  @doc("RFC 8693 のトークン交換のグラントの `subject_token`。自身が発行したアクセストークン（`urn:ietf:params:oauth:token-type:access_token`）か、登録した WorkloadTrustBundle の発行者が発行した外部のアテステーションの JWT（`urn:ietf:params:oauth:token-type:jwt`）か、ID-JAG を要求するときの自身が発行した ID Token（`urn:ietf:params:oauth:token-type:id_token`）である。")
  subject_token?: string;
  @doc("`subject_token` の種類を示す URN。省くと自身が発行したアクセストークンとして扱う。")
  subject_token_type?: string;
  @doc("RFC 8693 のトークン交換のグラントの任意の `actor_token`。自身が発行したアクセストークンでなければならない。")
  actor_token?: string;
  actor_token_type?: string;
  requested_token_type?: string;
  @doc("RFC 9396：トークン交換で絞り込みを求める、構造化された詳細の JSON の文字列。任意である。")
  authorization_details?: string;
  @doc("RFC 8707：authorization_code の引き換え、refresh_token、client_credentials、device_code、トークン交換と WAG のためのリソースインジケーター。アクセストークンを求めるトークン交換と WAG では必須である。ID-JAG の発行を除き、パラメーターを複数回指定すると `invalid_target` になる。refresh_token のグラントでは、元の付与に束縛された登録済みの有効な対象だけを再指定でき、省略時と新しいリフレッシュトークンには元の束縛を保持する。")
  resource?: ResourceIndicator;
}


@doc("成功した `/token` のレスポンスのボディ（RFC 6749 の 5.1 節）。発行したトークンとその種類を返す。")
model TokenResponse {
  access_token: string;
  @doc("\"Bearer\" または \"DPoP\"")
  token_type: string;
  expires_in?: int64;
  refresh_token?: string;
  id_token?: string;
  scope?: string;
}


@doc("リソースサーバーが、トークンが有効かどうかを認可サーバーに問い合わせる `/introspect` のリクエスト（RFC 7662 の 2.1 節）。")
model IntrospectionRequest {
  token: string;
  token_type_hint?: TokenType;
}


@doc("トークンのサブジェクトが現在どう動いているか。この導出した値は `act` の連鎖と主体の種類から決まり、独立した永続的な状態はない。`OnBehalfOf` は別の主体がサブジェクトのために動いていること（`act` がサブジェクトと異なる操作者を含む）を意味する。`Autonomous` は委任がなく、サブジェクトが人でない主体（Agent またはクライアント）であることを意味する。`Direct` は委任がなく、サブジェクトが人のユーザーであることを意味する。")
enum DelegationMode {
  Direct: "direct",
  Autonomous: "autonomous",
  OnBehalfOf: "on_behalf_of",
}


@doc("`/introspect` のレスポンス（RFC 7662 の 2.2 節）。トークンが有効かどうかと、有効なときはそのメタデータを返す。")
model IntrospectionResponse {
  active: boolean;
  scope?: string;
  client_id?: string;
  sub?: string;
  @doc("WAG で発行された有効なトークンの外部ワークロード主体の種別。")
  principal_type?: "external_workload";
  aud?: Audience;
  exp?: int64;
  iat?: int64;
  @doc("RFC 7662 の 2.2 節が求める、イントロスペクションしたアクセストークンの提示の方法（RFC 6749 の 5.1 節の種類）。`DPoP` は RFC 9449 の 5 節の送信者の制約付きの提示で、証明書に結び付いたトークンは RFC 8705 の 3 節に従って `Bearer` のままである。有効でないトークンと、固有の提示の種類のないリフレッシュトークンでは含まない。この語彙は、リクエストがどのトークンについてのものかを示す `TokenType` とは別である。")
  token_type?: "Bearer" | "DPoP";
  jti?: string;
  cnf?: SenderConstraintCnf;
  @doc("RFC 8693 の 4.1 節の `act` のクレーム。委任したトークンでは、現在の操作者と操作者の連鎖を返す。")
  act?: Record<unknown>;
  @doc("有効なトークンが、自律的な実行、代理の実行、直接の実行のどれを表すか。リソースサーバーが `act` と主体の種類の規則を実装し直さずに済むように、認可サーバーが導出した値を返す。値は、監査イベントと同じ導出の関数が生成する。")
  delegation_mode?: DelegationMode;
  @doc("RFC 9396 の 9.1 節の、トークンに結び付いた細かい権限。トークンが authorization_details を持つときだけ含む。")
  authorization_details?: AuthorizationDetail[];
}


@doc("リソースサーバーが、提示されたトークンの主体について承認を起票または消費する `/resource-access/approval` のリクエスト。主体、行為者、テナントはトークンと要求先のテナントから導く。")
model ResourceAccessApprovalRequest {
  @doc("リソースサーバーへ提示されたアクセストークン。")
  token: string;
  @doc("要求を受けた上流の接続先の `resource`。認証したクライアントに束縛した Gateway の上流の中から接続先を決める（REQ-OAUTH2-062）。")
  @maxLength(2048)
  resource: url;
  @doc("承認する操作の種類。")
  resource_type: "idmagic_mcp_operation";
  @doc("承認するツール名。記録と承認の照合に使う。")
  resource_id: string;
  @doc("承認する操作の動詞。")
  relation: "invoke";
  @doc("リソースサーバーが受け取った DPoP の証明。DPoP に束縛したトークンで必須である。")
  dpop_proof?: string;
  @doc("DPoP の証明が対象とする HTTP メソッド。")
  htm?: string;
  @doc("DPoP の証明が対象とする URI。登録の `resource` の配下でなければならない。")
  htu?: string;
  @doc("リソースサーバーが終端した mTLS の接続のクライアント証明書の SHA-256 拇印。mTLS に束縛したトークンで必須である。")
  client_certificate_thumbprint?: string;
  @doc("承認の使用を一つの実行へ結び付ける、執行点が決めた鍵。同じ鍵の再送を許す執行点は実行の重複を排除する。MCP ゲートウェイは要求ごとに新しい鍵を使い、転送を最大一回に制限する。")
  @maxLength(256)
  operation_key: string;
  @doc("実行しようとする引数の JSON オブジェクトを表す文字列。承認した明細の `fields` と比べる。")
  operation_parameters?: string;
  @doc("Gateway の規則が宣言したツールの変更度（REQ-OAUTH2-083）。`idmagic_mcp_operation` の `invoke` にだけ添える。省くと `irreversible` として扱う。Gateway の申告である。")
  tool_impact?: ToolChanges;
  @doc("承認が必要で承認がないとき、IdMagic に承認リクエストを起票させる。`true` か `false`。主体が利用者のトークンだけで起票する。")
  approval_start?: boolean;
  @doc("この入口の起票で作られた承認リクエストの UUID。トークンを差し替えずに、その承認で評価する。")
  approval_request_id?: string;
}


@doc("評価が起票したか参照した、保留中の承認リクエスト。承認の URL を利用者へ示すためにだけ使う。")
model StartedApprovalRequest {
  @doc("承認リクエストの UUID。")
  id: string;
  status: "pending";
  expires_at: utcDateTime;
  @doc("アカウントポータルで承認リクエストを開く URL。承認リクエストの UUID だけを含み、開いた者が本人として認証されなければ判断できない。")
  approval_uri: url;
}


@doc("評価が許可した、人が承認した操作の相関。実行の再送を許す資源は自身の結果とともに記録し、MCP ゲートウェイは転送の監査へ記録する。業務の成功を表すものではない。")
model ApprovedOperationUse {
  approval_request_id: string;
  @doc("正規化した引数の SHA-256 の 16 進表現。")
  operation_digest: string;
  @doc("同じ `operation_key` の再送である。実行側は重複を排除するか、MCP ゲートウェイのように転送を拒否する。")
  replayed: boolean;
}


@doc("`/resource-access/approval` のレスポンス。承認の起票または使用の結果を返す。")
model ResourceAccessApprovalResponse {
  @doc("承認の使用を確定したときに真になる。")
  decision: boolean;
  @doc("不許可の理由。識別子を含まない。")
  reasons?: string[];
  approved_operation?: ApprovedOperationUse;
  @doc("承認がないか使えないことで不許可にしたときだけ返す、承認に求める明細。")
  authorization_remediation?: AuthorizationRemediation;
  @doc("理由が `approval_pending` のときだけ返す、起票したか参照した承認リクエスト。")
  approval_request?: StartedApprovalRequest;
}


@doc("draft-ietf-oauth-rar-metadata-remediation-00 の `authorization_remediation` を符号化する前の JSON。要求と登録の写しであり、トークンのクレームを含まない。承認したトークンは一回限りなので `authorization_reference` を持たない。")
model AuthorizationRemediation {
  @doc("RAR の要求にそのまま載せる明細。")
  authorization_details: AuthorizationDetail[];
}


@doc("Gateway の規則の結果（REQ-MCPGATEWAY-017）。")
union GatewayRuleOutcome {
  "allow",
  "deny",
  "require_approval",
  "indeterminate",
}


@doc("一つのツールの Gateway の規則。式は Unicode のコードポイント数で 1024 文字以下とし、`tool`、`arguments`、`now` を読み、真偽値を返す。")
model GatewayToolRule {
  @doc("ツールの変更度。ツールが求める段階のスコープを決める。省くと `irreversible` と同じく `mcp.destructive` を求める。")
  impact?: ToolChanges;
  @doc("真なら拒否する。`require_approval_when` より優先する。")
  @maxLength(1024)
  deny_when?: string;
  @doc("真なら人の承認を求める。`require_approval` と併用できない。")
  @maxLength(1024)
  require_approval_when?: string;
  @doc("真なら常に人の承認を求める。")
  require_approval?: boolean;
  @doc("許可した呼び出しの回数の上限。Gateway がほかのすべての判定を通した呼び出しを数える（REQ-MCPGATEWAY-021）。評価の入口には送らない。")
  @maxItems(8)
  limits?: ResourceAccessLimit[];
}


@doc("Gateway のツールごとの規則（REQ-MCPGATEWAY-016）。")
model GatewayRules {
  @doc("ツール名から規則への対応。")
  tools?: Record<GatewayToolRule>;
  @doc("規則の内容から導いた SHA-256 の 16 進表現。リクエストでは読まない。")
  @visibility(Lifecycle.Read)
  version?: string;
}


@doc("評価の要求に添える、Gateway が求めた規則の結果。上限は含めず、Gateway が数える。ほかのメンバーを持つ値は `invalid_request` で拒否する。")
model GatewayRuleResult {
  @doc("規則の版。")
  @pattern("^[0-9a-f]{64}$")
  version: string;
  outcome: GatewayRuleOutcome;
}


@doc("操作を許可する回数の固定窓の上限。流量と総回数は窓の長さで区別する。")
model ResourceAccessLimit {
  @doc("回数を分ける単位。省くとツールの全体で一つの回数を持つ。")
  by?: ("agent" | "user")[];
  @minValue(1)
  @maxValue(1000000000)
  max_requests: int32;
  @minValue(1)
  @maxValue(2592000)
  window_seconds: int32;
}


@doc("指定したトークンを失効させる `/revoke` のリクエスト（RFC 7009 の 2.1 節）。")
model RevokeRequest {
  token: string;
  token_type_hint?: TokenType;
}


@doc("authorize のパラメーターをフォームとして受け取る。")
model ParRequest {
  parameters: Record<string>;
}


@doc("`/par` のレスポンス（RFC 9126 の 2.2 節）。後の `/authorize` が参照する短命の `request_uri` を発行する。")
model ParResponse {
  request_uri: string;
  expires_in: int64;
}


@doc("入力の制約されたデバイスからフローを開始する `/device_authorization` のリクエスト（RFC 8628 の 3.1 節）。")
model DeviceAuthorizationRequest {
  scope?: string;
  client_id?: string;
  client_secret?: string;
  client_assertion?: string;
  client_assertion_type?: string;
}


@doc("`/device_authorization` のレスポンス（RFC 8628 の 3.2 節）。`device_code`、`user_code`、`verification_uri` を返し、デバイスは問い合わせへ進む。")
model DeviceAuthorizationResponse {
  device_code: string;
  user_code: string;
  verification_uri: url;
  verification_uri_complete?: url;
  expires_in: int64;
  interval?: int64;
}


@doc("クライアントが人の承認のリクエストを起こす `/bc-authorize` のリクエスト（CIBA Core の 7.1 節）。`login_hint` と `id_token_hint` のちょうど一つを与え、どちらも解決しないときはフェイルクローズで `unknown_user_id` で拒否する。`user_code` には対応せず、ディスカバリーでも示さない。")
model BackchannelAuthenticationRequest {
  @doc("問い合わせる User を指すヒント。ユーザー名またはメールアドレスとして解決する。")
  login_hint?: string;
  @doc("この OP が発行した有効な ID トークン。問い合わせる User を解決するために、その署名、`iss`、`aud`、`sub`、`exp` を検証する。")
  id_token_hint?: string;
  @doc("承認されたときに発行するトークンのスコープ。必須で、`openid` を含み、クライアントが宣言したスコープの部分集合でなければならない。")
  scope: string;
  @doc("RFC 9396：承認の対象の構造化された権限のリクエスト。JSON の文字列で表す。登録した種類だけを受け付ける。")
  authorization_details?: string;
  @doc("承認の画面に示す短い識別のテキスト（CIBA Core の 7.1 節）。")
  @maxLength(64)
  binding_message?: string;
  @doc("クライアントが求める有効期間の秒数。600 以下の正の整数で、省くと 300 である。")
  requested_expiry?: int64;
  client_id?: string;
  client_secret?: string;
  client_assertion?: string;
  client_assertion_type?: string;
}


@doc("`/bc-authorize` のレスポンス（CIBA Core の 7.3 節）。`auth_req_id` は bearer のシークレットで、クライアントは問い合わせの間、CIBA のグラントでトークンエンドポイントへ提示する。")
model BackchannelAuthenticationResponse {
  auth_req_id: string;
  expires_in: int64;
  @doc("クライアントが守らなければならない問い合わせの最小の間隔（秒）。")
  interval?: int64;
}


@doc("エンドユーザーのアカウントポータルが返す、保留中の承認のリクエストの一つ（セルフサービス）。呼び出し元宛てのリクエストに固定されるので、`user_id` は現れない。`binding_message` を内容の代わりにはせず、誰が何を求めたかを並べて返す。")
model AccountApprovalRequest {
  scope_hints?: Record<PermissionImpact>;
  detail_impacts?: Record<PermissionImpact>;
  tool_name?: string;
  @doc("承認を求めた Gateway が申告したツールの変更度。Gateway の申告であり、IdMagic は確かめない。")
  declared_tool_changes?: ToolChanges;
  id: string;
  client_id: string;
  @doc("client_id から解決した表示名。`OAuth2Client.client_name`、Application のカタログの名前の順に解決し、どちらもなければ client_id そのものを使う。")
  client_name: string;
  @doc("クライアントに結び付いた Agent があれば、その表示名。")
  agent_name?: string;
  @doc("リソースサーバーが評価で起票した承認リクエストでは、起票した登録の表示名。")
  resource_server_name?: string;
  @doc("承認されたときに発行するトークンのスコープ。リソースサーバーが起票した承認リクエストでは空である。")
  scopes: string[];
  authorization_details?: AuthorizationDetail[];
  binding_message?: string;
  requested_at: utcDateTime;
  expires_at: utcDateTime;
}


@doc("エンドユーザー自身宛ての保留中の承認のリクエスト（セルフサービス）。")
model AccountApprovalRequestListResponse {
  approval_requests: AccountApprovalRequest[];
}


@doc("一つの承認のリクエストに対するエンドユーザーの判断。承認または拒否である。")
model AccountApprovalDecisionRequest {
  @doc("`approve` または `deny` のどちらか。")
  decision: string;
}


@doc("`GET /authorize` または PAR の認可のパラメーター。どのフィールドも単一の値で、パラメーターを複数回指定すると `invalid_request` として拒否する。`prompt` は一意なトークン `login`、`consent`、`none` を空白で区切った集合で、`none` をほかと組み合わせることはない。")
model AuthorizeParameters {
  response_type: ResponseType;
  client_id: string;
  @doc("登録した redirect URI と完全に一致する値。登録が一件のクライアントは、`scope` に `openid` を含まない要求で省ける。省くと登録値へ応答を返す。`openid` を含む要求と、登録が一件でないクライアントの要求では必須である。")
  redirect_uri?: string;
  scope?: string;
  state?: string;
  nonce?: string;
  @doc("public、認証方式 none、FAPI 2.0、または require_pkce=true のクライアントでは必須。ほかの confidential クライアントは method とともに省略できる。")
  code_challenge?: string;
  @doc("challenge を指定するときは S256 が必須。method だけの指定は拒否する。")
  code_challenge_method?: CodeChallengeMethod;
  prompt?: string;
  max_age?: int64;
  id_token_hint?: string;
  acr_values?: string;
  @doc("認可の応答の返し方（OAuth 2.0 Multiple Response Type Encoding Practices の 2.1 節）。省くと `query` である。ほかの値と重複は、`invalid_request` を `redirect_uri` のクエリで返す。")
  response_mode?: ResponseMode;
  @doc("request object には対応しない（OpenID Connect Core の 6.1 節）。値の有無によらず、このパラメーターを含む要求を `request_not_supported` で拒否する。")
  request?: string;
  @doc("PAR が発行した `urn:ietf:params:oauth:request_uri:` の値だけを受け付ける。未知、期限切れ、使用済みの PAR の値は `invalid_request_uri`、それ以外の値は request object の参照として `request_uri_not_supported` で拒否する（OpenID Connect Core の 6.2 節）。")
  request_uri?: string;
  authorization_details?: string;
  @doc("RFC 8707 のリソースインジケーター。登録済みで有効な McpResourceServer のどれにも一致しないときは `invalid_target` で拒否し、パラメーターを複数回指定したときも同じである。")
  resource?: ResourceIndicator;
}


@doc("SPA が `/api/auth/consent` へ POST する同意の判断。")
model BrowserConsentRequest {
  @doc("`allow` または `deny` のどちらか。")
  action: string;
}


@doc("SPA が `/api/auth/device` へ POST する、デバイスの `user_code` に対する判断。")
model BrowserDeviceRequest {
  user_code: string;
  @doc("ユーザーがどちらで答えたか。`approve` または `deny` である。エンドポイントはその答えを記録するためにあるので、これのないボディは何も決めない。")
  action: string;
}


@doc("SPA が現在のブラウザーの認可のトランザクションを描画するのに使う、no-store の JSON。")
model BrowserTransactionResponse {
  scope_hints?: Record<PermissionImpact>;
  authorization_details?: ConsentDetailView[];
  @doc("集約の接続先への同意で示す、集約に載る上流の接続先の名前（REQ-OAUTH2-132）。")
  aggregation_resource_names?: string[];
  @doc("描画する画面。login、totp、consent、device で、要素が加わればさらに増える。")
  kind: string;
  csrf_token: string;
  @doc("第二要素を待つ間に使用できる方法。")
  second_factor_methods?: ("totp" | "webauthn" | "recovery_code")[];
  @doc("第二要素の確認後にこのデバイスを記憶できるときに返す。")
  can_remember_device?: true;
  @doc("同意の画面に示すクライアントの読める名前。`OAuth2Client.client_name`、Application のカタログの名前、client_id の順に解決する。client_id は UUID なので、そのままの形では示さないようにする。")
  client_name?: string;
  scopes?: string[];
}

model ConsentDetailView {
  type: string;
  description?: string;
  summary: string;
  lines?: string[];
  impact?: PermissionImpact;
}

@doc("登録者の申告した影響度が変更された。before と after はスコープ名、ツール名、種類名に対応する変更前後の値である。")
model PermissionImpactChanged {
  occurredAt: utcDateTime;
  tenantId: string;
  actorUserId: string;
  targetKind: string;
  targetId: string;
  before: Record<PermissionImpact>;
  after: Record<PermissionImpact>;
}


@doc("SPA がデバイスの `user_code` の画面を描画するのに使う、no-store の JSON。")
model BrowserDeviceContextResponse {
  kind: string;
  user_code?: string;
  csrf_token: string;
}


@doc("RP-Initiated Logout v1 のクエリまたはフォームのパラメーター。`post_logout_redirect_uri` は、client_id または `id_token_hint` の `aud` が示すクライアントの `post_logout_redirect_uris` とバイト単位で完全一致するときだけ受け付け、`redirect_uris` とは照合しない。`id_token_hint` はこの OP が発行した ID トークンのときだけ受け付け、署名、`iss`、`aud`（client_id と矛盾するときは拒否する）、`sub`、`sid` をすべて検証する。ログアウトの時点ですでに期限切れの ID トークンを送るのは通常の RP の実装の振る舞いなので、`exp` は検証しない。")
model EndSessionParameters {
  client_id?: string;
  id_token_hint?: string;
  post_logout_redirect_uri?: url;
  state?: string;
}


@doc("FrontChannelLogout の結果の一つの項目。EndSession のレスポンスが埋め込む一つの iframe に対応する。")
model FrontChannelLogoutTarget {
  client_id: string;
  @doc("登録した `frontchannel_logout_uri`。`frontchannel_logout_session_required` を設定しているときは `iss` と `sid` を加える。")
  iframe_uri: url;
}


@doc("OpenID Connect Core の 5.3 節。変わりうる OIDC のクレームを含む。")
model UserInfoResponse {
  sub: string;
  @doc("スコープから決まる属性のクレーム（ClaimsForScopes）と、クライアントごとの ClaimMapping のクレームのポリシーを合わせた追加のクレーム。キーが標準のクレームと衝突するときは、標準のクレームを優先する。")
  claims?: Record<unknown>;
}


@doc("リクエストに必須のパラメーターがない、パラメーターが重複している、または不正な値を含む（RFC 6749 の 5.2 節、invalid_request）。OAuth 2.0 と OpenID Connect のエンドポイントは、この条件を OAuthError のボディで報告する。汎用の API は同じ条件を、RFC 9457 の Problem Details のボディである InvalidRequestError として報告する。")
model OAuthInvalidRequestError is OAuthError;

@doc("検証を通らないクライアントメタデータを受けた（RFC 7591 の 3.2.2 節、invalid_client_metadata）。フラグメント付きの認可リダイレクト URI を含む登録にもこのエラーを返す。")
model OAuthInvalidClientMetadataError is OAuthError;


@doc("リソースオーナーまたは認可サーバーがリクエストを拒否した（RFC 6749 の 5.2 節、access_denied）。RFC 6749 の 5.2 節はトークンエンドポイントのエラーのステータスを 400 と定め、401 は invalid_client にだけ許すので、ユーザーが CIBA やデバイスフローで示した拒否は、`/token` には 403 ではなく 400 として届く。汎用の API は同じ条件を RFC 9457 の Problem Details のボディである AccessDeniedError として報告し、`/authorize` がリダイレクトせずにブラウザーへ書く唯一の拒否も同じである。")
model OAuthAccessDeniedError is OAuthError;


@doc("トークンの状態、失効、関係のストア、提示の証明のリプレイ記録のどれかを読めず、評価できなかった（temporarily_unavailable）。リソースサーバーは、これを許可として扱わず、業務処理を呼ばない。")
model TemporarilyUnavailableError is OAuthError;


@doc("OAuth 2.0 / OpenID Connect の共有のエラーのレスポンスのボディ（RFC 6749 の 5.2 節）。`support_http.OAuthErrorBody` が `Content-Type: application/json` で書く。エラーの形を標準が定めるすべてのエンドポイントは、既製のクライアントが読めるように、RFC 9457 の Problem Details ではなくこのボディを返す。`is OAuthError` として宣言した名前付きの `*Error` モデルはこのボディを共有し、`error` の値で区別する。")
model OAuthError {
  @doc("プロトコルのエラーコード。どの条件が起きたかを識別する。")
  error: OAuthErrorCode;
  @doc("発生した事象の、人が読む説明。常に英語で、ローカライズしない。サーバーが安全に開示できるものがないときは値を空にし、メンバー自体はどちらの場合も含む。")
  error_description: string;
}


@doc("クライアントの認証に失敗したか、クライアントが登録されていない（RFC 6749 の 5.2 節、invalid_client）。詳細は返さないので、レスポンスは `client_id` が存在するかを明かさない。")
model InvalidClientError is OAuthError;


@doc("認可コード、リフレッシュトークン、デバイスコード、またはほかのグラントが、不正、期限切れ、再送されたもの、または `redirect_uri` や PKCE の検証子と一致しない（RFC 6749 の 5.2 節、invalid_grant）。")
model InvalidGrantError is OAuthError;


@doc("クライアントはこの `grant_type` を使うことを許されていない（RFC 6749 の 5.2 節、unauthorized_client）。")
model UnauthorizedClientError is OAuthError;


@doc("認可サーバーはこの `grant_type` に対応しない（RFC 6749 の 5.2 節、unsupported_grant_type）。")
model UnsupportedGrantTypeError is OAuthError;


@doc("求めたスコープの形式が誤っている、未知である、またはクライアントに許されていない（RFC 6749 の 5.2 節、invalid_scope）。")
model InvalidScopeError is OAuthError;


@doc("`resource` パラメーターが、未登録、無効、または複数回指定されている（RFC 8707 の 2 節、invalid_target）。フェイルクローズで拒否する。")
model InvalidTargetError is OAuthError;


@doc("要求が request object を `request` パラメーターで渡したが、認可サーバーは request object に対応しない（OpenID Connect Core の 6.1 節、request_not_supported）。")
model RequestNotSupportedError is OAuthError;


@doc("アクセストークンが、期限切れ、改ざん、形式の誤り、または失効済みである（RFC 6750 の 3.1 節、invalid_token）。")
model InvalidTokenError is OAuthError;


@doc("DPoP の証明の JWT の検証が、署名、`jti`、`htu`/`htm`、nonce、時計のずれ、またはそれに類する検査で失敗した（RFC 9449 の 7.1 節、invalid_dpop_proof）。")
model InvalidDpopProofError is OAuthError;


@doc("提示したトークンのスコープが、求めた OAuth 2.0 または OpenID Connect の操作を満たさない（RFC 6750 の 3.1 節、insufficient_scope）。汎用の API は同じ条件を、RFC 9457 の Problem Details のボディである InsufficientScopeError として報告する。")
model OAuthInsufficientScopeError is OAuthError;



@doc("Device Authorization Grant で、`device_code` が期限を過ぎた（RFC 8628 の 3.5 節、expired_token）。")
model ExpiredTokenError is OAuthError;


@doc("クライアントが Device Authorization Grant を速すぎる間隔で問い合わせており、間隔に 5 秒を加えなければならない（RFC 8628 の 3.5 節、slow_down）。")
model SlowDownError is OAuthError;


@doc("Device Authorization Grant で、ユーザーがまだ承認していない（RFC 8628 の 3.5 節、authorization_pending）。クライアントは `interval` 秒待って再試行する。")
model AuthorizationPendingError is OAuthError;


@doc("CIBA の /bc-authorize のエンドポイントで、`login_hint` も `id_token_hint` も、承認を求める User へ解決しない（OpenID Connect CIBA Core の 13 節、unknown_user_id）。有効でないユーザーと他のテナントのユーザーも同じエラーにまとめ、違いから User の存在が分からないようにする。")
model UnknownUserIdError is OAuthError;


@doc("CIBA の /bc-authorize のエンドポイントで、`binding_message` が長すぎるか、表示に適さない（OpenID Connect CIBA Core の 13 節、invalid_binding_message）。")
model InvalidBindingMessageError is OAuthError;


@doc("認可サーバーの予期しない内部の失敗（RFC 6749 の 4.1.2.1 節、server_error）。")
model ServerError is OAuthError;


@doc("一つの経路の固定ウィンドウのレート制限の設定。運用者は閾値とウィンドウを環境変数で調整し、このモデルは形だけを定め、仕様に具体的な値を埋め込まない。")
model EndpointRateLimitPolicy {
  @doc("対象の経路の識別子。`token`、`authorize`、`par`、`device_authorization`、`password_reset`、`login` など。")
  policy_id: string;
  max_requests: int64;
  window_seconds: int64;
  @doc("共有のカウンターのストアに到達できないときの動作。`fail_closed` に固定する。")
  fail_mode: string;
}


@doc("`/register`（RFC 7591）で新しいクライアントを動的に登録した。クライアントの登録の監査証跡の起点である。")
model ClientRegistered {
  occurredAt: utcDateTime;
  @doc("クライアントが属するテナント。")
  tenantId: string;
  clientId: string;
  clientType?: ClientType;
}


@doc("URL の形の client_id について、Client ID Metadata Document を取得して検証し、認可リクエストが先へ進んだ。永続的には何も登録しない。")
model ClientIdMetadataDocumentResolved {
  occurredAt: utcDateTime;
  @doc("認可リクエストが属するテナント。")
  tenantId: string;
  @doc("取得元の URL。")
  clientId: string;
}


@doc("URL の形の client_id について、Client ID Metadata Document の取得または検証に失敗し、リクエストをフェイルクローズで拒否した。")
model ClientIdMetadataDocumentRejected {
  occurredAt: utcDateTime;
  @doc("認可リクエストが属するテナント。")
  tenantId: string;
  @doc("取得元の URL。")
  clientId: string;
  @doc("拒否の分類。取得の失敗、形式の誤った JSON、client_id の不一致、`redirect_uris` の欠如、対応しない `token_endpoint_auth_method` などである。")
  reason: string;
}


@doc("管理者が、自身のテナントに OAuth のクライアントを作成した。シークレットは含まない。")
model AdminOAuth2ClientCreated {
  occurredAt: utcDateTime;
  @doc("クライアントが属するテナント。操作した主体と一致する。")
  tenantId: string;
  actorUserId: string;
  clientId: string;
}


@doc("管理者が OAuth のクライアントのメタデータを更新した。")
model AdminOAuth2ClientUpdated {
  occurredAt: utcDateTime;
  @doc("クライアントが属するテナント。操作した主体と一致する。")
  tenantId: string;
  actorUserId: string;
  clientId: string;
  changedFields: string[];
}


@doc("管理者が、自身のテナントから OAuth のクライアントを削除した。")
model AdminOAuth2ClientDeleted {
  occurredAt: utcDateTime;
  @doc("クライアントが属するテナント。操作した主体と一致する。")
  tenantId: string;
  actorUserId: string;
  clientId: string;
}


@doc("管理者が互換のインターフェースで、シークレット方式のクライアントの資格情報をローテーションしたか、即座に失効させた。ペイロードにはシークレットもハッシュも含まない。")
model ClientSecretRotated {
  occurredAt: utcDateTime;
  tenantId: string;
  actorUserId: string;
  clientId: string;
  graceUntil?: utcDateTime;
  revokedImmediately: boolean;
}


@doc("ResourceOwner が、クライアントに対するスコープに同意した。GDPR 第 6 条の法的根拠を得たことの記録である。")
model ConsentGranted {
  occurredAt: utcDateTime;
  @doc("同意が行われたテナント。")
  tenantId: string;
  userId: string;
  clientId: string;
  scopes: string[];
}


@doc("利用者が、Agent に自分の代行を許した（REQ-OAUTH2-057）。")
model AgentDelegationGranted {
  occurredAt: utcDateTime;
  tenantId: string;
  userId: string;
  agentId: string;
  scopes: string[];
  expiresAt: utcDateTime;
}


@doc("利用者が、Agent への代行の付与を撤回した（REQ-OAUTH2-058）。その利用者の発行済みの代行トークンは、以後イントロスペクションで無効になる。")
model AgentDelegationRevoked {
  occurredAt: utcDateTime;
  tenantId: string;
  userId: string;
  agentId: string;
}


@doc("ResourceOwner またはテナントの Administrator が、GDPR 第 7 条 3 項の撤回の権利を行使して、既存の同意を撤回した。以降の発行を止める。")
model ConsentRevoked {
  occurredAt: utcDateTime;
  @doc("同意が属するテナント。")
  tenantId: string;
  @doc("撤回が管理 API を通じて行われたときの、Administrator の `sub`。ResourceOwner が自ら撤回したときは省いてよい。")
  actorUserId?: string;
  userId: string;
  clientId: string;
}


@doc("RFC 9396：クライアントが `/authorize`、`/par`、`/token` で `authorization_details` を求め、リクエストが登録した種類に照らした検証を通った。")
model AuthorizationDetailsRequested {
  occurredAt: utcDateTime;
  tenantId: string;
  clientId: string;
  @doc("リクエストの時点で主体がすでに確定していたときの、その主体の `sub`。")
  userId?: string;
  @doc("求めた詳細の種類。")
  detailTypes: string[];
}


@doc("RFC 9396：ResourceOwner が、示された `authorization_details` に同意した。発行と交換のときの部分集合の検査の基準になる。")
model AuthorizationDetailsConsented {
  occurredAt: utcDateTime;
  tenantId: string;
  userId: string;
  clientId: string;
  detailTypes: string[];
}


@doc("RFC 9396：`authorization_details` の形式が誤っている、未登録の種類を指定している、スキーマに合わない、同意を超えている、または絞り込みを超えているので、リクエストをフェイルクローズで拒否した。")
model AuthorizationDetailsRejected {
  occurredAt: utcDateTime;
  tenantId: string;
  clientId: string;
  @doc("拒否した理由。たとえば `invalid_authorization_details`。")
  reason: string;
}


@doc("`/authorize` の完了とともに AuthorizationCode を発行した。60 秒以内に `/token` で交換しなければならない。")
model AuthorizationCodeIssued {
  occurredAt: utcDateTime;
  @doc("認可コードを発行したテナント。")
  tenantId: string;
  clientId: string;
  userId: string;
  scopes: string[];
  codeChallengeMethod?: string;
}


@doc("AuthorizationCode を `/token` で正しく交換した。同じコードを再び使うと、ファミリーを失効させる。")
model AuthorizationCodeRedeemed {
  occurredAt: utcDateTime;
  @doc("交換が行われたテナント。")
  tenantId: string;
  clientId: string;
  userId: string;
}


@doc("アクセストークン（JWT）を発行した。`senderConstraint` があるときは、DPoP または mTLS による所持の証明に結び付く。")
model AccessTokenIssued {
  occurredAt: utcDateTime;
  @doc("トークンを発行したテナント。")
  tenantId: string;
  jti: string;
  clientId: string;
  userId: string;
  scopes: string[];
  senderConstraint: AccessTokenSenderConstraint = AccessTokenSenderConstraint.None;
  @doc("トークンを要求したクライアントに結び付いた Agent。代理で動いた Agent を `userId` と並べて示し（REQ-OAUTH2-122）、Agent の棚卸しが最終の発行時刻を読む（REQ-IDMANAGEMENT-094）。グラントの種類によらず載せる。")
  agentId?: string;
}


@doc("リフレッシュトークンを発行した。`familyId` は元の認可コードから派生したファミリーを識別し、ローテーションを通じて引き継ぐ。")
model RefreshTokenIssued {
  occurredAt: utcDateTime;
  @doc("トークンを発行したテナント。")
  tenantId: string;
  tokenId: string;
  familyId: string;
  parentId?: string;
  clientId: string;
  userId: string;
}


@doc("リフレッシュトークンを `/token` で交換した。新しい子のトークンを発行し、親は `rotated` へ移った。")
model RefreshTokenRotated {
  occurredAt: utcDateTime;
  @doc("ローテーションが行われたテナント。")
  tenantId: string;
  oldTokenId: string;
  newTokenId: string;
  familyId: string;
}


@doc("`/revoke` または管理操作によって、トークンを失効させた（RFC 7009）。監査と即時性の要件をともなう。")
model TokenRevoked {
  occurredAt: utcDateTime;
  @doc("失効が行われたテナント。")
  tenantId: string;
  tokenType: TokenType;
  tokenId: string;
  reason?: string;
}


@doc("`/introspect` を呼び出し、トークンの状態を返した（RFC 7662）。リソースサーバーの振る舞いの分析に使う。")
model TokenIntrospected {
  occurredAt: utcDateTime;
  @doc("イントロスペクションが行われたテナント。")
  tenantId: string;
  rsClientId: string;
  tokenId: string;
  active: boolean;
}


@doc("承認の API またはマネージド型 Gateway で操作を判定した。")
model ResourceAccessEvaluated {
  occurredAt: utcDateTime;
  tenantId: string;
  rsClientId: string;
  resourceServerId: string;
  tokenId: string;
  resourceType: string;
  relation: string;
  permitted: boolean;
  reasons: string[];
  @doc("許可した、人が承認した操作の承認リクエスト。理由が `approval_pending` の不許可では、起票したか参照した承認リクエストである。")
  approvalRequestId?: string;
  @doc("正規化した引数の SHA-256 の 16 進表現。")
  operationDigest?: string;
  replayed?: boolean;
  @doc("適用した Gateway の規則の版。")
  gatewayRuleVersion?: string;
  @doc("Gateway が申告した規則の結果。")
  gatewayRuleOutcome?: GatewayRuleOutcome;
  @doc("超えた上限の `by`。全体の上限では空である。マネージド型の Gateway の評価で、理由が `limit_exceeded` のときだけ持つ（REQ-OAUTH2-092）。")
  exceededLimitBy?: ("agent" | "user")[];
  @doc("超えた上限の窓の秒数。")
  exceededLimitWindowSeconds?: int32;
}


@doc("RFC 8693：トークン交換で、委任したトークンを発行した。`delegationDepth` は、発行したトークンの `act` のクレームの入れ子の深さである。")
model TokenExchanged {
  occurredAt: utcDateTime;
  @doc("トークン交換が行われたテナント。")
  tenantId: string;
  @doc("発行したトークンの現在の操作者（`act.sub`）。")
  actorUserId: string;
  @doc("発行したトークンのサブジェクト（`sub`）。`subject_token` の `sub` を保つ。")
  subjectUserId: string;
  @doc("発行したトークンの `aud`。`resource` パラメーターから得る。")
  audience: string;
  @doc("発行したトークンの `act` のクレームの入れ子の深さ。")
  delegationDepth: int64;
  @doc("この判断に適用した委任の最大の深さ。テナントに上書きがないときはシステムのデフォルトを適用する。適用した上限を記録することで、判断を監査イベントから再現できる。")
  maxDelegationDepth: int64;
  @doc("発行したトークンの委任のモード。イントロスペクションと同じ導出の関数が生成する。")
  delegationMode: DelegationMode;
  @doc("REQ-OAUTH2-079 の登録済み Gateway の交換で別の鍵へ束縛したとき真である。")
  senderConstraintRebound?: boolean;
  @doc("交換するクライアントが Agent に結び付いているときの、その Agent。操作者の種類を推測ではなくイベントから読めるようにし、監査の `actor.type` と `agent.id` の軸が必要とする（REQ-AUDIT-005）。")
  agentId?: string;
  @doc("発行したトークンの `act` の連鎖のすべての主体。現在の操作者を先頭に、サブジェクトを最後に、それぞれ一度ずつ並べる。深さだけでは委任がどこまで及んだかは分かっても誰を経由したかは分からず、途中の操作者を見つけられない。このリストが、監査の `delegation.actor` の軸が検索するものである（REQ-AUDIT-006）。これらは Agent の id ではなくトークンのサブジェクトである。交換の時点で解決できるのは現在の操作者の Agent だけで、それだけを示すと、連鎖のどこに Agent がいたかを取り違える。Agent の単位の問いには、代わりに `agentId` が答える。ResolvableUserEventPayloadPolicy に従い、識別子だけを含め、ユーザー名は含めない。")
  actorChain: string[];
}


@doc("RFC 8693：ポリシー違反または検査の失敗により、トークン交換のリクエストをフェイルクローズで拒否した。")
model TokenExchangeRejected {
  occurredAt: utcDateTime;
  @doc("トークン交換を拒否したテナント。")
  tenantId: string;
  @doc("拒否の時点で分かっていたときの、現在の操作者。分かっていなかったときは空である。")
  actorUserId?: string;
  @doc("拒否した理由。たとえば OAuth のエラーコード。")
  reason: string;
}


@doc("ID-JAG の発行の許可。テナントの中のクライアントが、どのリソースの認可サーバーへの ID-JAG を得られるかを定める。")
model CrossAppAccessIssuePolicy {
  tenant_id: string;
  @minLength(1)
  id: string;
  @doc("ID-JAG を要求する、このテナントのクライアント。")
  client_id: string;
  @doc("リソースの認可サーバーの発行者識別子。ID-JAG の `aud` になる。")
  audience: string;
  @doc("リソースの認可サーバーをシングルサインオンの RP として登録した、このテナントのクライアント。利用者のアクセスの判定に使う。")
  relying_party_client_id: string;
  @doc("リソースの認可サーバーでのクライアント識別子。ID-JAG の `client_id` になる。")
  target_client_id: string;
  @doc("要求を許すリソース識別子。")
  resources: string[];
  @doc("与えてよいスコープ。リソースの認可サーバーでの意味を持つ。")
  scopes: string[];
  @doc("載せてよい `authorization_details` の種類。")
  authorization_detail_types: BuiltinAuthorizationDetailType[];
  @doc("確認済みのメールアドレスを ID-JAG に載せるかどうか。")
  release_email: boolean;
  created_at: utcDateTime;
}


@doc("`CrossAppAccessIssuePolicy` を登録するリクエスト。")
model CrossAppAccessIssuePolicyRequest {
  client_id: string;
  audience: string;
  relying_party_client_id: string;
  target_client_id: string;
  resources: string[];
  scopes: string[];
  authorization_detail_types?: BuiltinAuthorizationDetailType[];
  release_email?: boolean;
}


model CrossAppAccessIssuePolicyListResponse {
  policies: CrossAppAccessIssuePolicy[];
}


@doc("ID-JAG の受け入れの許可。どの ID プロバイダーの接続が発行した ID-JAG を、どのクライアントが償還できるかを定める。")
model CrossAppAccessRedeemPolicy {
  tenant_id: string;
  @minLength(1)
  id: string;
  @doc("信頼する、このテナントの OIDC の IdentityProviderConnection。")
  provider_id: string;
  @doc("償還するクライアント。")
  client_id: string;
  @doc("与えてよいスコープ。")
  scopes: string[];
  created_at: utcDateTime;
}


@doc("`CrossAppAccessRedeemPolicy` を登録するリクエスト。")
model CrossAppAccessRedeemPolicyRequest {
  provider_id: string;
  client_id: string;
  scopes: string[];
}


model CrossAppAccessRedeemPolicyListResponse {
  policies: CrossAppAccessRedeemPolicy[];
}


@doc("指定したCross App Access の許可が、このテナントに存在しない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:cross_app_access_policy_not_found` である。")
model CrossAppAccessPolicyNotFoundError is ProblemDetails;


@doc("同じ組のCross App Access の許可が、このテナントにすでにある。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:cross_app_access_policy_exists` である。")
model CrossAppAccessPolicyExistsError is ProblemDetails;


@doc("ID-JAG を発行した（draft-ietf-oauth-identity-assertion-authz-grant-05 の 9.2 節）。本文は載せない。")
model IdJagIssued {
  occurredAt: utcDateTime;
  tenantId: string;
  clientId: string;
  userId: string;
  audience: string;
  resources: string[];
  scopes: string[];
  jti: string;
}


@doc("ID-JAG をアクセストークンへ償還した。")
model IdJagRedeemed {
  occurredAt: utcDateTime;
  tenantId: string;
  issuer: string;
  clientId: string;
  userId: string;
  jti: string;
}


@doc("ID-JAG の発行または償還を拒否した。")
model IdJagRejected {
  occurredAt: utcDateTime;
  tenantId: string;
  clientId: string;
  @doc("`issue` または `redeem`。")
  stage: string;
  @doc("OAuth のエラーコード。")
  reason: string;
}


@doc("Cross App Access の許可を登録した。")
model CrossAppAccessPolicyCreated {
  occurredAt: utcDateTime;
  tenantId: string;
  policyId: string;
  @doc("`issue` または `redeem`。")
  direction: string;
  clientId: string;
}


@doc("Cross App Access の許可を削除した。")
model CrossAppAccessPolicyDeleted {
  occurredAt: utcDateTime;
  tenantId: string;
  policyId: string;
  @doc("`issue` または `redeem`。")
  direction: string;
  clientId: string;
}


@doc("RFC 9728：`/.well-known/oauth-protected-resource` が、登録済みの McpResourceServer のメタデータを返した。")
model ProtectedResourceMetadataServed {
  occurredAt: utcDateTime;
  @doc("メタデータを返した対象のテナント。")
  tenantId: string;
  @doc("メタデータを返した対象のリソースの URI。")
  resource: string;
}


@doc("RFC 8707：リソースインジケーターに従い、オーディエンスを一つの McpResourceServer に厳密に限ったアクセストークンを発行した。authorize、PAR、token（authorization_code）の経路を対象とする。トークン交換でリソースに限った発行は `TokenExchanged.audience` で表し、このイベントは発行しない。")
model ResourceScopedTokenIssued {
  occurredAt: utcDateTime;
  @doc("トークンを発行したテナント。")
  tenantId: string;
  clientId: string;
  @doc("発行したトークンの `aud` に結び付くリソースの URI。")
  resource: string;
  scopes: string[];
}

@doc("WAG の交換を許可または拒否した。主体は署名検証済みの値だけを含む。")
model WorkloadAuthorizationGrantExchanged {
  occurredAt: utcDateTime;
  tenantId: string;
  providerId?: string;
  workloadSubjectId?: string;
  externalSubject?: string;
  resource?: string;
  scopes?: string[];
  outcome: "issued" | "denied";
  reason?: string;
  jti?: string;
}


@doc("RFC 8707：リソースインジケーターが未登録、無効、または複数回指定されていたので、リクエストをフェイルクローズで拒否した。authorize、PAR、token（authorization_code）の経路を対象とする。トークン交換での拒否は `TokenExchangeRejected.reason` で表し、このイベントは発行しない。")
model ResourceAudienceRejected {
  occurredAt: utcDateTime;
  @doc("拒否が行われたテナント。")
  tenantId: string;
  clientId: string;
  @doc("拒否した理由。たとえば `invalid_target`。")
  reason: string;
}


@doc("すでに `rotated` の状態のリフレッシュトークンが再び提示された。ファミリー全体の失効を引き起こす（RFC 9700 の 4.14 節）。")
model RefreshTokenReuseDetected {
  occurredAt: utcDateTime;
  @doc("再利用を検出したテナント。")
  tenantId: string;
  familyId: string;
  tokenId: string;
  clientId?: string;
  @doc("再利用されたトークンの主体。")
  userId?: string;
}


@doc("`/par` に届いた authorize のパラメーターをサーバー側に保存し、短命の `request_uri` を発行した（RFC 9126）。")
model PARStored {
  occurredAt: utcDateTime;
  @doc("PAR を受け付けたテナント。")
  tenantId: string;
  requestUri: string;
  clientId: string;
}


@doc("RFC 8628 の 3.1 節：`device_code` と `user_code` を発行した。`user_code` は監査ログに届かない。")
model DeviceAuthorizationRequested {
  occurredAt: utcDateTime;
  @doc("デバイス認可を受け付けたテナント。")
  tenantId: string;
  clientId: string;
  scopes: string[];
}


@doc("RFC 8628 の 3.3 節：ユーザーが承認した。")
model DeviceAuthorizationApproved {
  occurredAt: utcDateTime;
  @doc("承認が行われたテナント。")
  tenantId: string;
  clientId: string;
  userId: string;
}


@doc("RFC 8628 の 3.3 節：ユーザーが拒否したか、誤った `user_code` を入力し続けた。")
model DeviceAuthorizationDenied {
  occurredAt: utcDateTime;
  @doc("拒否が行われたテナント。")
  tenantId: string;
  clientId: string;
  userId?: string;
}


@doc("Agent の種類が、この経路が記録しない人の承認を求めるので、発行をフェイルクローズで拒否した（REQ-OAUTH2-050）。`client_credentials`、トークン交換、ワークロード ID フェデレーションの交換を対象とする。承認をともなう経路は CIBA で、その結果は代わりに BackchannelAuthApproved で表す。読んだ種類を含めることで、Agent を再び解決せずに、監査イベントだけから判断を再現できる。")
model AgentApprovalRequired {
  occurredAt: utcDateTime;
  @doc("拒否が行われたテナント。")
  tenantId: string;
  agentId: string;
  @doc("Agent が結び付き、認証に使ったクライアント。")
  clientId: string;
  @doc("判断に使った種類。AgentKind の外の値も読んだまま記録する。それこそがフェイルクローズの規則が対象とする場合だからである。")
  kind: string;
  @doc("拒否したリクエストが求めたグラントの種類。たとえば `client_credentials`。")
  grantType: string;
}


@doc("Agent がユーザーの代理で動く認可を、MCP サーバーの割当、Agent か所有者の状態、サインインポリシーのどれかの不足で拒否した（REQ-OAUTH2-122、REQ-OAUTH2-142）。")
model AgentDelegationDenied {
  occurredAt: utcDateTime;
  tenantId: string;
  agentId: string;
  clientId: string;
  @doc("サインインしたユーザー。")
  userId: string;
  reason: string;
}


@doc("管理者が、ユーザーが Agent に代理を任せるサインインのポリシーを更新した（REQ-OAUTH2-142）。")
model AgentSignInPolicyUpdated {
  occurredAt: utcDateTime;
  tenantId: string;
  actorUserId: string;
  agentId: string;
}


@doc("一つの Agent のサインインのポリシー。有効な規則を一つでも含むときは、その Agent についてテナントのデフォルトを丸ごと置き換え、ないときはデフォルトを適用する。")
model AgentSignInPolicy {
  agent_id: string;
  rules: SignInRule[];
  created_at: utcDateTime;
  updated_at: utcDateTime;
}


@doc("管理者が Agent のサインインのポリシーを置き換えるリクエスト。空の規則はテナントのデフォルトに戻す。")
model AgentSignInPolicyRequest {
  rules: SignInRule[];
}


@doc("Agent のサインインのポリシーの表現。Agent 自身の上書き、テナントのデフォルト、実際に適用される規則の並びを分けて返す。")
model AgentSignInPolicyResponse {
  policy: AgentSignInPolicy;
  tenant_default: TenantDefaultSignInPolicy;
  @doc("実際に評価する規則の並び。Agent が有効な規則を含むときは `policy.rules`、含まないときは `tenant_default.rules` である。")
  effective_rules: SignInRule[];
  @doc("Agent のポリシーがデフォルトより弱いときに true。UI の警告のためのもので、評価は止めない。")
  weaker_than_default: boolean;
}


@doc("Agent に束縛したクライアントの認証方式とグラントの組を許さないので、トークンの要求を拒否した（REQ-OAUTH2-055）。応答は束縛の有無を区別しない `invalid_client` なので、拒否の理由はこのイベントだけに残る。")
model AgentClientAuthenticationRejected {
  occurredAt: utcDateTime;
  @doc("拒否が行われたテナント。")
  tenantId: string;
  agentId: string;
  @doc("Agent が結び付き、認証に使ったクライアント。")
  clientId: string;
  @doc("判断に使ったクライアントの `token_endpoint_auth_method`。たとえば `client_secret_basic`。")
  tokenEndpointAuthMethod: string;
  @doc("拒否したリクエストが求めたグラントの種類。たとえば `client_credentials`。")
  grantType: string;
}


@doc("CIBA Core の 7.3 節：人が確定する承認のリクエストを起こした。`auth_req_id` は bearer のシークレットで、監査ログに届かない。")
model BackchannelAuthRequested {
  occurredAt: utcDateTime;
  @doc("承認のリクエストを受け付けたテナント。")
  tenantId: string;
  approvalRequestId: string;
  clientId: string;
  agentId?: string;
  userId: string;
  scopes: string[];
}


@doc("CIBA Core の 7.3 節：問い合わせを受けた User がリクエストを承認した。")
model BackchannelAuthApproved {
  occurredAt: utcDateTime;
  @doc("承認が行われたテナント。")
  tenantId: string;
  approvalRequestId: string;
  clientId: string;
  @doc("求めたクライアントが Agent に結び付いているときの、承認の対象の Agent。`supervised` の Agent の発行を、それを許した人へたどれるようにする（REQ-OAUTH2-050）。")
  agentId?: string;
  userId: string;
}


@doc("CIBA Core の 7.3 節：問い合わせを受けた User がリクエストを拒否した。")
model BackchannelAuthDenied {
  occurredAt: utcDateTime;
  @doc("拒否が行われたテナント。")
  tenantId: string;
  approvalRequestId: string;
  clientId: string;
  userId: string;
}


@doc("CIBA Core の 11 節：承認のリクエストが判断されないまま期限に達した。")
model BackchannelAuthExpired {
  occurredAt: utcDateTime;
  @doc("期限切れが起きたテナント。")
  tenantId: string;
  approvalRequestId: string;
  clientId: string;
  userId: string;
}


@doc("承認のリクエストを、承認済みのトークンへ一度だけ使うライフサイクルのイベント。")
model Consume {
  occurredAt: utcDateTime;
}


@doc("認可リクエストを検証するライフサイクルのイベント。")
model Validate {
  occurredAt: utcDateTime;
}


@doc("ライフサイクルを拒否の終端の状態へ移すイベント。")
model Reject {
  occurredAt: utcDateTime;
}


@doc("リソースオーナーの認証が成功したイベント。")
model AuthenticateUser {
  occurredAt: utcDateTime;
}


@doc("リソースオーナーに同意を求めるイベント。")
model RequestConsent {
  occurredAt: utcDateTime;
}


@doc("リソースオーナーが同意したイベント。")
model GrantConsent {
  occurredAt: utcDateTime;
}


@doc("認可コードを発行するライフサイクルのイベント。")
model IssueCode {
  occurredAt: utcDateTime;
}


@doc("認可コードを一度だけ引き換えるライフサイクルのイベント。")
model RedeemCode {
  occurredAt: utcDateTime;
}


@doc("期限に達したことを表すライフサイクルのイベント。")
model Expire {
  occurredAt: utcDateTime;
}


@doc("デバイスのユーザーコードが入力されたイベント。")
model EnterUserCode {
  occurredAt: utcDateTime;
}


@doc("デバイス認可が承認されたイベント。")
model Approve {
  occurredAt: utcDateTime;
}


@doc("デバイス認可が拒否されたイベント。")
model Deny {
  occurredAt: utcDateTime;
}


@doc("デバイスコードをトークンと交換したイベント。")
model Exchange {
  occurredAt: utcDateTime;
}


@doc("リフレッシュトークンを子のトークンへローテーションするイベント。")
model Rotate {
  occurredAt: utcDateTime;
}


@doc("トークンを失効させるライフサイクルのイベント。")
model RevokeToken {
  occurredAt: utcDateTime;
}


@doc("同意を論理的に撤回するライフサイクルのイベント。")
model RevokeConsent {
  occurredAt: utcDateTime;
}


@doc("PAR の `request_uri` を一度だけ使うライフサイクルのイベント。")
model Use {
  occurredAt: utcDateTime;
}


@doc("LogoutNotification の配送に成功したライフサイクルのイベント。")
model Deliver {
  occurredAt: utcDateTime;
}


@doc("LogoutNotification が `max_attempts` に達し、デッドレターとして確定したライフサイクルのイベント。")
model Exhaust {
  occurredAt: utcDateTime;
}


@doc("ListAdminRolePolicies が報告する、一つの管理用のロールとそれが含む権限。一覧はコンパイルした契約から導くので、サーバーが実際に公開する操作と常に一致する。")
model AdminRolePolicy {
  @doc("ロールの名前。User の `roles` に現れる値である。")
  name: string;
  @doc("ロールの用途。常に英語で、ローカライズしない。")
  description: string;
  @doc("同じロールへ解決する別名。")
  aliases: string[];
  permissions: AdminRolePermission[];
}


@doc("ロールが含む一つの権限と、その権限が開く HTTP のインターフェース。")
model AdminRolePermission {
  @doc("権限の名前。")
  name: string;
  @doc("権限が許す操作。`read` や `write` など。")
  action: string;
  @doc("権限が許すことの説明。常に英語で、ローカライズしない。")
  description: string;
  interfaces: AdminRoleInterface[];
}


@doc("権限が開く一つの HTTP のインターフェース。コンパイルした契約と同じ方法で識別する。")
model AdminRoleInterface {
  @doc("`@TypeSpec.OpenAPI.operationId` で宣言した操作の id。")
  name: string;
  @doc("HTTP のメソッド。")
  method: string;
  @doc("経路のテンプレート。")
  path: string;
}


@doc("Dynamic Client Registration のクライアント情報のレスポンス（RFC 7591 の 3.2.1 節）。登録したメタデータをサーバーが保存したとおりに繰り返し、confidential のクライアントでは登録時にちょうど一度だけ `client_secret` を含む。")
model ClientRegistrationResponse {
  client_id: string;
  @doc("保存した ID トークンの署名方式。発行した ID トークンの alg と一致する。")
  id_token_signed_response_alg: IDTokenSigningAlgorithm;
  @doc("`client_id` を発行した時刻。UNIX 時刻の秒である。")
  client_id_issued_at: int64;
  @doc("confidential のクライアントで、このレスポンスでだけ返す。後から読み直すことはできない。")
  client_secret?: string;
  @doc("`client_secret` を返すときだけ含む。動的登録の資格情報は期限を持たないので、常に 0 である（RFC 7591 の 3.2.1 節）。")
  client_secret_expires_at?: int64;
  @doc("登録が名前を与えたときだけ繰り返す。")
  client_name?: string;
  client_type: ClientType;
  redirect_uris: url[];
  grant_types: GrantType[];
  response_types: ResponseType[];
  token_endpoint_auth_method: TokenEndpointAuthMethod;
  scope: string;
  @doc("保存した PKCE の追加の必須化。public と FAPI 2.0 の必須条件はこの値によらない。")
  require_pkce: boolean;
  @doc("クライアントがプッシュ型の認可リクエスト（RFC 9126）を使わなければならないかどうか。")
  require_pushed_authorization_requests: boolean;
  @doc("このクライアントに発行するアクセストークンを DPoP に結び付けるかどうか（RFC 9449）。")
  dpop_bound_access_tokens: boolean;
  fapi_profile: FapiProfile;
  @doc("登録がインラインの JWK Set を与えたときだけ繰り返す。")
  jwks?: JWKS;
  @doc("登録が JWKS の URL を与えたときだけ繰り返す。")
  jwks_uri?: url;
  @doc("`tls_client_auth`（RFC 8705 の 2.1 節）のときだけ繰り返す。")
  tls_client_auth_subject_dn?: string;
  backchannel_logout_uri?: url;
  backchannel_logout_session_required: boolean;
  frontchannel_logout_uri?: url;
  frontchannel_logout_session_required: boolean;
  @doc("保存した RP-Initiated Logout の戻り先。登録で省いたときは空の一覧である。")
  post_logout_redirect_uris: url[];
}


@doc("このテナントに、指定した `client_id` の OAuth 2.0 のクライアントが存在しない。他のテナントのクライアントは存在しないものとして扱い、同じように答えるので、呼び出し元が見られないテナントのクライアントの存在を id だけで確かめることはできない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:client_not_found` である。")
model OAuth2ClientNotFoundError is ProblemDetails;




@doc("リクエストが指定した MCP のリソースサーバーが、このテナントに存在しない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:resource_server_not_found` である。")
model McpResourceServerNotFoundError is ProblemDetails;


@doc("指定した利用者と `client_id` の組の Consent が、このテナントに存在しない。本人の操作では、本人の Consent だけを探す。他のテナントや他の利用者の Consent は存在しないものとして扱い、同じように答える。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:consent_not_found` である。")
model ConsentNotFoundError is ProblemDetails;


@doc("同じ `resource` が、このテナントの MCP のリソースサーバーとしてすでに登録されている。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:resource_exists` である。")
model McpResourceServerExistsError is ProblemDetails;

@doc("読み取り後に接続先が変更され、古い更新を保存できない。型は urn:idmagic:error:resource_server_conflict。")
model McpResourceServerConflictError is ProblemDetails;

@doc("クライアントの登録メタデータが無効である。型は urn:idmagic:error:invalid_client_metadata。")
model AdminInvalidClientMetadataError is ProblemDetails;

@doc("MCP リソースサーバーの設定または操作対象が無効である。型は urn:idmagic:error:invalid_resource_server。")
model InvalidMcpResourceServerError is ProblemDetails;

@doc("Gateway の上流か集約が参照している接続先は削除できない（REQ-OAUTH2-128）。型は urn:idmagic:error:resource_server_in_use。")
model McpResourceServerInUseError is ProblemDetails;

@doc("Gateway の登録が無効である。型は urn:idmagic:error:invalid_mcp_gateway。")
model InvalidMcpGatewayError is ProblemDetails;

@doc("リクエストが指定した Gateway が、このテナントに存在しない。他のテナントの Gateway は存在しないものとして扱う。型は urn:idmagic:error:mcp_gateway_not_found。")
model McpGatewayNotFoundError is ProblemDetails;

@doc("読み取り後に Gateway が変更され、古い更新を保存できない。型は urn:idmagic:error:mcp_gateway_conflict。")
model McpGatewayConflictError is ProblemDetails;

@doc("MCP リソースサーバーのゲートウェイ署名鍵またはツール検出を利用できない。型は urn:idmagic:error:temporarily_unavailable。")
model McpResourceServerTemporarilyUnavailableError is ProblemDetails;

@doc("認可トランザクションが参照するクライアントが存在しない。型は urn:idmagic:error:invalid_transaction。")
model InvalidTransactionError is ProblemDetails;

@doc("操作に必要な認可トランザクションまたはその応答を利用できない。型は urn:idmagic:error:transaction_unavailable。")
model TransactionUnavailableError is ProblemDetails;

model TransactionUnavailableResponse {
  @TypeSpec.Http.statusCode statusCode: 401;
  @TypeSpec.Http.header contentType: "application/problem+json";
  @TypeSpec.Http.body body: TransactionUnavailableError;
}


@doc("ガードレールの超過の扱い。`deny` は拒否し、`require_approval` は Agent の所有者の承認へ降格する。")
union AgentGuardrailViolationAction {
  Deny: "deny",
  RequireApproval: "require_approval",
}

@doc("発行の流量の上限。")
model AgentGuardrailIssuanceRate {
  @minValue(1)
  @maxValue(1000000)
  max_issuances: int32;
  @minValue(1)
  @maxValue(86400)
  window_seconds: int32;
}

@doc("種別ごとの超過の扱い。省略は `deny` である。委譲深さは降格できない。")
model AgentGuardrailOnViolation {
  allowed_resources?: AgentGuardrailViolationAction;
  allowed_authorization_detail_types?: AgentGuardrailViolationAction;
  issuance_rate?: AgentGuardrailViolationAction;
  expires_at?: AgentGuardrailViolationAction;
}

@doc("ガードレールの宣言。未設定の項目は制限しない。空の配列は何も許さない。")
model AgentGuardrailLimits {
  @maxItems(100)
  allowed_resources?: string[];
  @maxItems(100)
  allowed_authorization_detail_types?: BuiltinAuthorizationDetailType[];
  issuance_rate?: AgentGuardrailIssuanceRate;
  @minValue(1)
  @maxValue(86400)
  max_token_ttl_seconds?: int32;
  expires_at?: utcDateTime;
  @minValue(0)
  @maxValue(16)
  max_delegation_depth?: int32;
  require_approval?: boolean;
  on_violation?: AgentGuardrailOnViolation;
}

@doc("ガードレールの保存の要求。`expected_version` は読んだバージョンで、ポリシーがなければ空文字列である。")
model AgentGuardrailPolicyRequest {
  ...AgentGuardrailLimits;
  expected_version: string;
}

@doc("保存したガードレール。`version` は内容から導く。`agent_id` がなければテナントのデフォルトである。")
model AgentGuardrailPolicy {
  ...AgentGuardrailLimits;
  agent_id?: string;
  version: string;
  updated_at: utcDateTime;
}

@doc("Agent に効くガードレールの二層。実効の判定は層ごとに行う。")
model AgentGuardrailPolicySet {
  agent?: AgentGuardrailPolicy;
  tenant_default?: AgentGuardrailPolicy;
}

@doc("保存の `expected_version` が現在のバージョンと異なる。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:agent_guardrail_conflict` である。")
model AgentGuardrailConflictError is ProblemDetails;

@doc("ガードレールの宣言が検証を通らない。RFC 9457 の Problem Details で、`type` は `urn:idmagic:error:invalid_agent_guardrail` である。")
model InvalidAgentGuardrailError is ProblemDetails;

@doc("発行のガードレールの評価（REQ-OAUTH2-078）。")
model AgentGuardrailEvaluated {
  occurredAt: utcDateTime;
  tenantId: string;
  agentId: string;
  clientId: string;
  grantType: string;
  outcome: "allowed" | "approved" | "approval_required" | "denied";
  reasons: string[];
  policyVersions: string[];
  requestId?: string;
  tokenId?: string;
}

@doc("ガードレールの保存か削除。`policy` は変更後の内容で、削除ではない。")
model AgentGuardrailPolicyChanged {
  occurredAt: utcDateTime;
  tenantId: string;
  agentId?: string;
  actorUserId: string;
  policy?: AgentGuardrailPolicy;
}



@doc("MCP サーバーの Protected Resource Metadata の取得の結果。`found` のときだけメタデータの値を含める。")
model McpToolDiscoveryMetadata {
  status: "found" | "not_found" | "invalid" | "resource_mismatch" | "unreachable";
  @doc("最後に取得したメタデータの URL。")
  url?: string;
  authorization_servers?: string[];
  scopes_supported?: string[];
  @doc("`authorization_servers` がテナントの issuer を含むなら `true`。")
  issuer_trusted?: boolean;
}


@doc("MCP サーバーの `tools/list` の取得の結果。`skipped` はメタデータが IdMagic を認可サーバーとして宣言していないため、トークンを送らなかったことを表す。")
model McpToolDiscoveryTools {
  status: "fetched" | "skipped" | "unauthorized" | "forbidden" | "unreachable" | "invalid_response";
  @doc("`fetched` のとき、上流の一覧をすべて取得できたなら `true`。")
  complete?: boolean;
  @doc("`fetched` のとき、取得したツール。100 件まで。Gateway の規則の候補にだけ使い、保存しない。")
  @maxItems(100)
  items?: DiscoveredTool[];
}


@doc("MCP サーバーの `tools/list` で取得したツール。注釈は上流の自己申告であり、変更度の提案にだけ使う。")
model DiscoveredTool {
  @minLength(1)
  @maxLength(128)
  name: string;
  @maxLength(256)
  title?: string;
  @doc("MCP の注釈の `readOnlyHint`。省略は上流が示さなかったことを表す。")
  read_only_hint?: boolean;
  @doc("MCP の注釈の `destructiveHint`。省略は上流が示さなかったことを表す。")
  destructive_hint?: boolean;
  @doc("注釈から求めた変更度の提案（REQ-OAUTH2-095）。管理者が確かめて規則に書く。")
  suggested_impact: ToolChanges;
}


@doc("MCP サーバーからの取得の結果。取得したツールは保存しない。")
model McpToolDiscoveryResult {
  @doc("一覧取得用のトークンの `sub` と `client_id`。MCP サーバーの運用者が許可に使う。")
  client_id: string;
  metadata: McpToolDiscoveryMetadata;
  tools: McpToolDiscoveryTools;
}


@doc("管理者が MCP サーバーから PRM と `tools/list` を取得した。トークンと応答の本文は含めない。")
model McpToolDiscoveryAttempted {
  occurredAt: utcDateTime;
  tenantId: string;
  actorUserId: string;
  resourceServerId: string;
  resource: string;
  metadataStatus: string;
  toolsStatus: string;
}

}
