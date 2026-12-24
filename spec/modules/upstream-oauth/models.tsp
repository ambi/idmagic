import "@typespec/http";

using TypeSpec.Http;

namespace IdMagic.Contract {

@doc("コネクタの状態。`disabled` は接続を保持したまま連携と代理実行を止める。")
enum UpstreamOAuthConnectorStatus {
  active: "active",
  disabled: "disabled",
}

@doc("接続の状態。`reauthorization_required` はトークンを消してあり、本人の再連携を待つ。")
enum UpstreamOAuthConnectionStatus {
  active: "active",
  reauthorization_required: "reauthorization_required",
}

@doc("上流のトークンエンドポイントでのクライアント認証。")
enum UpstreamOAuthTokenEndpointAuthMethod {
  client_secret_basic: "client_secret_basic",
  client_secret_post: "client_secret_post",
  @doc("PKCE だけを使う公開クライアント。自動で登録したコネクタだけが持つ。")
  none: "none",
}

@doc("コネクタのクライアントを認可サーバーへ登録した方法（REQ-UPSTREAMOAUTH-021）。")
enum UpstreamOAuthRegistrationMethod {
  manual: "manual",
  client_id_metadata_document: "client_id_metadata_document",
  dynamic: "dynamic",
}

@doc("外部サービスのコネクタ。クライアントシークレットは応答に現れない。")
model UpstreamOAuthConnector {
  id: string;
  tenant_id: string;
  name: string;
  status: UpstreamOAuthConnectorStatus;
  authorization_endpoint: url;
  token_endpoint: url;
  revocation_endpoint?: url;
  client_id: string;
  token_endpoint_auth_method: UpstreamOAuthTokenEndpointAuthMethod;
  client_secret_configured: boolean;
  registration_method: UpstreamOAuthRegistrationMethod;
  @doc("検出した認可サーバーの発行者。検出で登録していなければ省く。")
  issuer?: string;
  @doc("トークンを送ってよい保護リソース。検出で登録していなければ省く。")
  resource?: string;
  allowed_scopes: string[];
  created_at: utcDateTime;
  updated_at: utcDateTime;
}

model UpstreamOAuthConnectorCreateRequest {
  name: string;
  authorization_endpoint: url;
  token_endpoint: url;
  revocation_endpoint?: url;
  client_id: string;
  token_endpoint_auth_method?: UpstreamOAuthTokenEndpointAuthMethod;
  client_secret: string;
  allowed_scopes: string[];
}

@doc("検出した認可サーバーに登録するコネクタ。エンドポイントは受け取らず、保存の時点で読み直す（REQ-UPSTREAMOAUTH-021）。")
model UpstreamOAuthDiscoveredConnectorRequest {
  name: string;
  @doc("管理者が検出の結果で確かめた認可サーバーの発行者。")
  issuer: string;
  allowed_scopes: string[];
  @doc("手入力のクライアント ID。`client_secret` と一緒に指定する。省略した場合は自動で登録する。")
  client_id?: string;
  client_secret?: string;
}

@doc("検出の要求。")
model UpstreamOAuthDiscoveryRequest {
  @doc("中継先の MCP サーバーの URL。")
  url: url;
}

@doc("中継先が求める認証。")
enum UpstreamOAuthDiscoveredAuthentication {
  idmagic_token: "idmagic_token",
  upstream_oauth: "upstream_oauth",
  `unknown`: "unknown",
}

@doc("検出できなかった理由（REQ-UPSTREAMOAUTH-020）。")
enum UpstreamOAuthDiscoveryFailure {
  authentication_not_required: "authentication_not_required",
  metadata_not_found: "metadata_not_found",
  metadata_invalid: "metadata_invalid",
  resource_mismatch: "resource_mismatch",
  authorization_server_metadata_not_found: "authorization_server_metadata_not_found",
  authorization_server_metadata_invalid: "authorization_server_metadata_invalid",
  issuer_mismatch: "issuer_mismatch",
  pkce_not_supported: "pkce_not_supported",
  unreachable: "unreachable",
}

@doc("検出した認可サーバー。")
model UpstreamOAuthDiscoveredAuthorizationServer {
  issuer: string;
  resource: string;
  authorization_endpoint: url;
  token_endpoint: url;
  revocation_endpoint?: url;
  scopes: string[];
  @doc("資格情報を入力しないときに使う登録方法。`manual` ならクライアント ID とシークレットの入力が要る。")
  registration_method: UpstreamOAuthRegistrationMethod;
}

@doc("検出の結果。何も保存していない。")
model UpstreamOAuthDiscovery {
  authentication: UpstreamOAuthDiscoveredAuthentication;
  @doc("`authentication` が `upstream_oauth` のときだけ含む。")
  authorization_server?: UpstreamOAuthDiscoveredAuthorizationServer;
  @doc("`authentication` が `unknown` のときだけ含む。")
  failure?: UpstreamOAuthDiscoveryFailure;
}

@doc("コネクタごとに公開するクライアント ID の文書（REQ-UPSTREAMOAUTH-022）。")
model UpstreamOAuthClientMetadataDocument {
  client_id: url;
  client_name: string;
  redirect_uris: url[];
  grant_types: string[];
  response_types: string[];
  token_endpoint_auth_method: "none";
}

model UpstreamOAuthConnectorUpdateRequest {
  name?: string;
  status?: UpstreamOAuthConnectorStatus;
  authorization_endpoint?: url;
  token_endpoint?: url;
  revocation_endpoint?: url;
  client_id?: string;
  token_endpoint_auth_method?: UpstreamOAuthTokenEndpointAuthMethod;
  @doc("省略すると保存したシークレットを維持する。")
  client_secret?: string;
  allowed_scopes?: string[];
}

model UpstreamOAuthConnectorList {
  items: UpstreamOAuthConnector[];
}

@doc("本人から見たコネクタと接続。トークンと有効期限は現れない。")
model UpstreamOAuthMyConnection {
  connector_id: string;
  connector_name: string;
  connector_status: UpstreamOAuthConnectorStatus;
  @doc("接続がなければ省く。")
  status?: UpstreamOAuthConnectionStatus;
  granted_scopes: string[];
  last_used_at?: utcDateTime;
}

model UpstreamOAuthMyConnectionList {
  items: UpstreamOAuthMyConnection[];
}

model UpstreamOAuthAuthorizeRequest {
  @doc("省略するとコネクタの `allowed_scopes` を要求する。")
  scopes?: string[];
}

model UpstreamOAuthAuthorizeResponse {
  authorization_url: url;
}

@doc("コネクタが存在しないか、別のテナントのものである。`type` は `urn:idmagic:error:connector_not_found` である。")
model UpstreamOAuthConnectorNotFoundError is ProblemDetails;

@doc("同じ名前のコネクタがテナントにある。`type` は `urn:idmagic:error:connector_conflict` である。")
model UpstreamOAuthConnectorConflictError is ProblemDetails;

@doc("管理者が確かめた後に、中継先が宣言する認可サーバーが変わったか、検出できなくなった。`type` は `urn:idmagic:error:authorization_server_changed` である。")
model UpstreamOAuthAuthorizationServerChangedError is ProblemDetails;

@doc("認可サーバーへクライアントを自動で登録できない。`type` は `urn:idmagic:error:client_registration_failed` である。")
model UpstreamOAuthClientRegistrationFailedError is ProblemDetails;

@doc("本人の接続がない。`type` は `urn:idmagic:error:connection_not_found` である。")
model UpstreamOAuthConnectionNotFoundError is ProblemDetails;

@doc("接続は本人の再連携を待っている。`type` は `urn:idmagic:error:connection_reauthorization_required` である。")
model UpstreamOAuthConnectionReauthorizationRequiredError is ProblemDetails;

@doc("上流へ到達できないか、時間内に応答しない。`type` は `urn:idmagic:error:upstream_unreachable` である。")
model UpstreamOAuthUpstreamUnreachableError is ProblemDetails;

@doc("要求したスコープをコネクタが許していない。`type` は `urn:idmagic:error:invalid_scope` である。")
model UpstreamOAuthInvalidScopeError is ProblemDetails;

@doc("失効かトークンの状態、更新を確かめられない。`type` は `urn:idmagic:error:temporarily_unavailable` である。")
model UpstreamOAuthTemporarilyUnavailableError is ProblemDetails;

@doc("管理者がコネクタを作成した。")
model UpstreamOAuthConnectorCreated { occurredAt: utcDateTime; tenantId: string; connectorId: string; }

@doc("管理者がコネクタを更新した。")
model UpstreamOAuthConnectorUpdated { occurredAt: utcDateTime; tenantId: string; connectorId: string; status: UpstreamOAuthConnectorStatus; }

@doc("管理者がコネクタを削除した。接続も消える。")
model UpstreamOAuthConnectorDeleted { occurredAt: utcDateTime; tenantId: string; connectorId: string; }

@doc("本人が接続を連携した。")
model UpstreamOAuthConnectionLinked { occurredAt: utcDateTime; tenantId: string; connectorId: string; userId: string; }

@doc("コールバックのコード交換に失敗した。")
model UpstreamOAuthConnectionLinkFailed { occurredAt: utcDateTime; tenantId: string; connectorId: string; userId: string; }

@doc("本人が接続を解除した。`upstreamRevocation` は `succeeded`、`failed`、`not_configured` のどれかである。")
model UpstreamOAuthConnectionUnlinked { occurredAt: utcDateTime; tenantId: string; connectorId: string; userId: string; upstreamRevocation: string; }

@doc("上流の拒否により接続が再認可必須になった。")
model UpstreamOAuthConnectionReauthorizationRequired { occurredAt: utcDateTime; tenantId: string; connectorId: string; userId: string; }

@doc("代理実行を上流へ送った。パス、クエリ、本文、トークンを載せない。上流へ到達できなければ `upstreamStatus` は 0 である。")
model UpstreamOAuthExecutionPerformed { occurredAt: utcDateTime; tenantId: string; connectorId: string; userId: string; agentId: string; method: string; origin: string; upstreamStatus: int32; }

@doc("代理実行を拒否した。上流へは送っていない。")
model UpstreamOAuthExecutionDenied { occurredAt: utcDateTime; tenantId: string; connectorId: string; userId?: string; agentId?: string; reason: string; }

}
