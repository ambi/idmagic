namespace McpGateway.Contract {

@doc("テナントの IdP で使える設定。画面が使えない項目を示さないために使い、拒否は保存が行う。")
model Features {
  audience: boolean;
  approval: boolean;
  agent: boolean;
  downstream: boolean;
}

@doc("ログインした管理者のセッション。")
model Session {
  tenant: string;
  @doc("変更の要求の `X-CSRF-Token` に入れる値。")
  csrf: string;
  features: Features;
  @doc("上流と集約の公開 URL から、公開パスを除いた部分。")
  mcp_base_url: string;
  connections_url: string;
}

enum LimitUnit {
  User: "user",
  Agent: "agent",
}

@doc("許可する回数の固定窓の上限。")
model Limit {
  by?: LimitUnit[];
  max_requests: int32;
  window_seconds: int32;
}

@doc("一つのツールの規則。`scopes` を省くと、上流のすべてのスコープを求める。")
model ToolRule {
  scopes?: string[];
  deny_when?: string;
  require_approval_when?: string;
  require_approval?: boolean;
  limits?: Limit[];
}

model RESTTool {
  operation_id: string;
  name: string;
  description: string;
}

model RESTSelection {
  @doc("OpenAPI の文書。")
  openapi: string;
  tools: RESTTool[];
}

model Upstream {
  path: string;
  upstream: string;
  audience?: string;
  scopes: string[];
  tools?: Record<ToolRule>;
  connector_id?: string;
  downstream_resource?: string;
  rest?: RESTSelection;
}

@doc("集約に載せる上流。`tools` を省くと、すべてのツールを載せる。")
model Member {
  upstream_path: string;
  tools?: string[];
}

model Aggregation {
  path: string;
  audience?: string;
  members: Member[];
}

model Settings {
  upstreams: Upstream[];
  aggregations: Aggregation[];
}

model SettingsDocument {
  @doc("読んだ版。まだ保存していないテナントでは 0 である。")
  version: int64;
  settings: Settings;
}

enum ConnectorStatus {
  Active: "active",
  Disabled: "disabled",
}

enum TokenEndpointAuthMethod {
  ClientSecretBasic: "client_secret_basic",
  ClientSecretPost: "client_secret_post",
  None: "none",
}

enum RegistrationMethod {
  Manual: "manual",
  ClientIdMetadataDocument: "client_id_metadata_document",
  Dynamic: "dynamic",
}

model ConnectorFields {
  name: string;
  status: ConnectorStatus;
  authorization_endpoint: string;
  token_endpoint: string;
  @doc("失効のエンドポイントがなければ空文字列にする。")
  revocation_endpoint: string;
  client_id: string;
  token_endpoint_auth_method: TokenEndpointAuthMethod;
  allowed_scopes: string[];
}

@doc("管理者が入力するコネクタ。")
model ConnectorDefinition {
  ...ConnectorFields;
  @doc("更新で省くと、保存済みの値を保つ。応答には現れない。")
  client_secret?: string;
}

model ConnectorUpdate {
  @doc("読んだ版。保存済みの版と異なれば拒否する。")
  version: int64;
  ...ConnectorDefinition;
}

@doc("保存済みのコネクタ。`issuer` と `resource` は、検出で登録したコネクタだけが持つ。")
model Connector {
  id: string;
  version: int64;
  ...ConnectorFields;
  registration_method: RegistrationMethod;
  issuer?: string;
  resource?: string;
}

model ConnectorList {
  connectors: Connector[];
}

model DiscoveryRequest {
  url: string;
}

enum DiscoveredAuthentication {
  TenantToken: "tenant_token",
  UpstreamOAuth: "upstream_oauth",
  Unknown: "unknown",
}

enum DiscoveryFailure {
  AuthenticationNotRequired: "authentication_not_required",
  MetadataNotFound: "metadata_not_found",
  MetadataInvalid: "metadata_invalid",
  ResourceMismatch: "resource_mismatch",
  AuthorizationServerMetadataNotFound: "authorization_server_metadata_not_found",
  AuthorizationServerMetadataInvalid: "authorization_server_metadata_invalid",
  IssuerMismatch: "issuer_mismatch",
  PkceNotSupported: "pkce_not_supported",
  Unreachable: "unreachable",
}

model DiscoveredServer {
  issuer: string;
  resource: string;
  authorization_endpoint: string;
  token_endpoint: string;
  revocation_endpoint?: string;
  scopes: string[];
  registration_method: RegistrationMethod;
}

@doc("検出の結果。`authorization_server` は `upstream_oauth` のとき、`failure` は `unknown` のときだけ持つ。")
model Discovery {
  authentication: DiscoveredAuthentication;
  authorization_server?: DiscoveredServer;
  failure?: DiscoveryFailure;
}

@doc("検出した認可サーバーへの登録。`client_id` と `client_secret` を省くと、クライアントを自動で登録する。")
model DiscoveredConnector {
  name: string;
  upstream: string;
  @doc("管理者が検出の結果で確かめた発行者。")
  issuer: string;
  client_id?: string;
  client_secret?: string;
  allowed_scopes: string[];
}

model ToolListingRequest {
  upstream: string;
  connector_id?: string;
}

enum ToolsStatus {
  Fetched: "fetched",
  ConnectionRequired: "connection_required",
  Unauthorized: "unauthorized",
  Forbidden: "forbidden",
  Unreachable: "unreachable",
  InvalidResponse: "invalid_response",
}

@doc("上流が返したツール。注釈は上流の自己申告で、許可の根拠にしない。")
model ListedTool {
  name: string;
  title?: string;
  read_only_hint?: boolean;
  destructive_hint?: boolean;
}

@doc("取得したツール。`tools` と `complete` は `fetched` のときだけ意味を持つ。")
model ToolListing {
  status: ToolsStatus;
  @doc("ツールが一つもなければ省く。")
  tools?: ListedTool[];
  complete: boolean;
}

@doc("接続を持つ本人。")
model Connection {
  user_id: string;
  @doc("本人を表すクレームの値。")
  subject: string;
  @doc("本人が接続したコネクタの名前。")
  connectors: string[];
  last_used_at: utcDateTime | null;
}

model ConnectionList {
  connections: Connection[];
}

enum ErrorCode {
  LoginRequired: "login_required",
  Forbidden: "forbidden",
  InvalidRequest: "invalid_request",
  InvalidSettings: "invalid_settings",
  InvalidConnector: "invalid_connector",
  TooLarge: "too_large",
  TooManyRequests: "too_many_requests",
  Conflict: "conflict",
  ConnectorInUse: "connector_in_use",
  AuthorizationServerChanged: "authorization_server_changed",
  ClientRegistrationFailed: "client_registration_failed",
  NotFound: "not_found",
  Unavailable: "unavailable",
}

model ErrorDetail {
  code: ErrorCode;
  message: string;
  @doc("`connector_in_use` のとき、コネクタを使っている上流の公開パス。")
  paths?: string[];
}

model ErrorBody {
  error: ErrorDetail;
}
}
