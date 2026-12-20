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
}

@doc("コネクタが代理実行を許す要求の組。")
model UpstreamOAuthExecutionRule {
  @doc("イベントに記す、コネクタの中で一意の規則の ID。")
  id: string;
  @doc("`GET`、`HEAD`、`POST`、`PUT`、`PATCH`、`DELETE` のどれか。")
  method: string;
  @doc("`https://host[:port]` の形のオリジン。")
  origin: string;
  @doc("`/` で始まるパスの接頭辞。セグメントの境界で照合する。")
  path_prefix: string;
  @doc("接続の付与スコープに含まれるべきスコープ。`allowed_scopes` の部分集合である。")
  required_scopes: string[];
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
  allowed_scopes: string[];
  rules: UpstreamOAuthExecutionRule[];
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
  rules: UpstreamOAuthExecutionRule[];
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
  rules?: UpstreamOAuthExecutionRule[];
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
model UpstreamOAuthExecutionPerformed { occurredAt: utcDateTime; tenantId: string; connectorId: string; userId: string; agentId: string; ruleId: string; method: string; origin: string; upstreamStatus: int32; }

@doc("代理実行を拒否した。上流へは送っていない。")
model UpstreamOAuthExecutionDenied { occurredAt: utcDateTime; tenantId: string; connectorId: string; userId?: string; agentId?: string; reason: string; }

}
