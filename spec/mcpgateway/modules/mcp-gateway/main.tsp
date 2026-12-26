import "@typespec/http";
import "@typespec/openapi";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

namespace McpGateway.Contract {

@doc("管理画面のログインが置くセッションの cookie。名前は `__Host-gateway-admin-{tenant}` で、公開のオリジンが HTTP なら `__Host-` を持たない。")
model AdministratorSession is ApiKeyAuth<ApiKeyLocation.cookie, "__Host-gateway-admin-{tenant}">;

@doc("変更の要求が管理画面から来たことを確かめる値（REQ-MCPGATEWAY-029）。")
model ChangeRequest {
  @doc("ゲートウェイの公開のオリジン。")
  @header("Origin") origin: string;
  @doc("セッションの `csrf` の値。")
  @header("X-CSRF-Token") csrf_token: string;
}

@doc("本文か値が検証を通らない。")
model InvalidResponse {
  @statusCode statusCode: 400;
  @body body: ErrorBody;
}

@doc("経路のテナントのセッションがない。")
model LoginRequiredResponse {
  @statusCode statusCode: 401;
  @body body: ErrorBody;
}

@doc("`Origin` か `X-CSRF-Token` が管理画面のものでない。")
model ForbiddenResponse {
  @statusCode statusCode: 403;
  @body body: ErrorBody;
}

@doc("指定したものがない。")
model NotFoundResponse {
  @statusCode statusCode: 404;
  @body body: ErrorBody;
}

@doc("読んだ後に変わったか、ほかの設定と両立しない。")
model ConflictResponse {
  @statusCode statusCode: 409;
  @body body: ErrorBody;
}

@doc("本文が上限を超える。")
model TooLargeResponse {
  @statusCode statusCode: 413;
  @body body: ErrorBody;
}

@doc("保存先を使えないなど、操作を完了できない。")
model UnavailableResponse {
  @statusCode statusCode: 503;
  @body body: ErrorBody;
}

@doc("検出とツール名の取得の回数が、管理者ごとの上限を超えた。")
model TooManyRequestsResponse {
  @statusCode statusCode: 429;
  @header("Retry-After") retry_after: int32;
  @body body: ErrorBody;
}
}

@tag("Gateway Management")
@route("/t/{tenant}/admin/api")
@useAuth(McpGateway.Contract.AdministratorSession)
namespace McpGateway.Management {

@doc("ログインした管理者のセッションと、画面が示す URL を返す。")
@operationId("GetSession")
@route("/session")
@get
op GetSession(
  @path tenant: string
): { @statusCode statusCode: 200; @body body: McpGateway.Contract.Session; }
  | McpGateway.Contract.LoginRequiredResponse;

@doc("管理画面のセッションを終える。")
@operationId("EndSession")
@route("/logout")
@post
op EndSession(
  @path tenant: string,
  ...McpGateway.Contract.ChangeRequest
): { @statusCode statusCode: 204; }
  | McpGateway.Contract.LoginRequiredResponse
  | McpGateway.Contract.ForbiddenResponse;

@doc("上流、規則、集約の文書と版を返す（REQ-MCPGATEWAY-030）。")
@operationId("GetSettings")
@route("/settings")
@get
op GetSettings(
  @path tenant: string
): { @statusCode statusCode: 200; @body body: McpGateway.Contract.SettingsDocument; }
  | McpGateway.Contract.LoginRequiredResponse
  | McpGateway.Contract.UnavailableResponse;

@doc("文書の全体を検証し、読んだ版の上に保存する（REQ-MCPGATEWAY-030、REQ-MCPGATEWAY-032）。")
@operationId("SaveSettings")
@route("/settings")
@put
op SaveSettings(
  @path tenant: string,
  ...McpGateway.Contract.ChangeRequest,
  @body body: McpGateway.Contract.SettingsDocument
): { @statusCode statusCode: 200; @body body: McpGateway.Contract.SettingsDocument; }
  | McpGateway.Contract.LoginRequiredResponse
  | McpGateway.Contract.ForbiddenResponse
  | McpGateway.Contract.InvalidResponse
  | McpGateway.Contract.ConflictResponse
  | McpGateway.Contract.TooLargeResponse
  | McpGateway.Contract.UnavailableResponse;

@doc("コネクタを名前の順に返す。クライアントシークレットを含めない（REQ-MCPGATEWAY-035）。")
@operationId("ListConnectors")
@route("/connectors")
@get
op ListConnectors(
  @path tenant: string
): { @statusCode statusCode: 200; @body body: McpGateway.Contract.ConnectorList; }
  | McpGateway.Contract.LoginRequiredResponse
  | McpGateway.Contract.UnavailableResponse;

@doc("管理者が入力した定義でコネクタを作る（REQ-MCPGATEWAY-035）。")
@operationId("CreateConnector")
@route("/connectors")
@post
op CreateConnector(
  @path tenant: string,
  ...McpGateway.Contract.ChangeRequest,
  @body body: McpGateway.Contract.ConnectorDefinition
): { @statusCode statusCode: 201; @body body: McpGateway.Contract.Connector; }
  | McpGateway.Contract.LoginRequiredResponse
  | McpGateway.Contract.ForbiddenResponse
  | McpGateway.Contract.InvalidResponse
  | McpGateway.Contract.ConflictResponse
  | McpGateway.Contract.TooLargeResponse
  | McpGateway.Contract.UnavailableResponse;

@doc("検出で確かめた発行者のままなら、コネクタを作る（REQ-UPSTREAMOAUTH-021）。")
@operationId("CreateDiscoveredConnector")
@route("/connectors/discovered")
@post
op CreateDiscoveredConnector(
  @path tenant: string,
  ...McpGateway.Contract.ChangeRequest,
  @body body: McpGateway.Contract.DiscoveredConnector
): { @statusCode statusCode: 201; @body body: McpGateway.Contract.Connector; }
  | McpGateway.Contract.LoginRequiredResponse
  | McpGateway.Contract.ForbiddenResponse
  | McpGateway.Contract.InvalidResponse
  | McpGateway.Contract.ConflictResponse
  | McpGateway.Contract.TooLargeResponse
  | McpGateway.Contract.UnavailableResponse;

@doc("読んだ版のままなら、コネクタの定義を置き換える（REQ-MCPGATEWAY-035）。")
@operationId("UpdateConnector")
@route("/connectors/{id}")
@put
op UpdateConnector(
  @path tenant: string,
  @path id: string,
  ...McpGateway.Contract.ChangeRequest,
  @body body: McpGateway.Contract.ConnectorUpdate
): { @statusCode statusCode: 200; @body body: McpGateway.Contract.Connector; }
  | McpGateway.Contract.LoginRequiredResponse
  | McpGateway.Contract.ForbiddenResponse
  | McpGateway.Contract.InvalidResponse
  | McpGateway.Contract.NotFoundResponse
  | McpGateway.Contract.ConflictResponse
  | McpGateway.Contract.TooLargeResponse
  | McpGateway.Contract.UnavailableResponse;

@doc("上流が使っていないコネクタと、その接続を消す（REQ-MCPGATEWAY-035）。")
@operationId("DeleteConnector")
@route("/connectors/{id}")
@delete
op DeleteConnector(
  @path tenant: string,
  @path id: string,
  ...McpGateway.Contract.ChangeRequest
): { @statusCode statusCode: 204; }
  | McpGateway.Contract.LoginRequiredResponse
  | McpGateway.Contract.ForbiddenResponse
  | McpGateway.Contract.NotFoundResponse
  | McpGateway.Contract.ConflictResponse
  | McpGateway.Contract.UnavailableResponse;

@doc("中継先の認証と認可サーバーを検出する。何も保存しない（REQ-UPSTREAMOAUTH-020）。")
@operationId("DiscoverAuthorizationServer")
@route("/discoveries")
@post
op DiscoverAuthorizationServer(
  @path tenant: string,
  ...McpGateway.Contract.ChangeRequest,
  @body body: McpGateway.Contract.DiscoveryRequest
): { @statusCode statusCode: 200; @body body: McpGateway.Contract.Discovery; }
  | McpGateway.Contract.LoginRequiredResponse
  | McpGateway.Contract.ForbiddenResponse
  | McpGateway.Contract.InvalidResponse
  | McpGateway.Contract.TooLargeResponse
  | McpGateway.Contract.TooManyRequestsResponse
  | McpGateway.Contract.UnavailableResponse;

@doc("上流のツール名を取得する。何も保存しない（REQ-MCPGATEWAY-039）。")
@operationId("ListUpstreamTools")
@route("/tool-listings")
@post
op ListUpstreamTools(
  @path tenant: string,
  ...McpGateway.Contract.ChangeRequest,
  @body body: McpGateway.Contract.ToolListingRequest
): { @statusCode statusCode: 200; @body body: McpGateway.Contract.ToolListing; }
  | McpGateway.Contract.LoginRequiredResponse
  | McpGateway.Contract.ForbiddenResponse
  | McpGateway.Contract.InvalidResponse
  | McpGateway.Contract.TooLargeResponse
  | McpGateway.Contract.TooManyRequestsResponse
  | McpGateway.Contract.UnavailableResponse;

@doc("接続を持つ本人を一覧する（REQ-MCPGATEWAY-037）。")
@operationId("ListConnections")
@route("/connections")
@get
op ListConnections(
  @path tenant: string
): { @statusCode statusCode: 200; @body body: McpGateway.Contract.ConnectionList; }
  | McpGateway.Contract.LoginRequiredResponse
  | McpGateway.Contract.UnavailableResponse;

@doc("本人の接続をすべて削除する（REQ-MCPGATEWAY-037）。")
@operationId("DeleteConnections")
@route("/connections/{user}")
@delete
op DeleteConnections(
  @path tenant: string,
  @path user: string,
  ...McpGateway.Contract.ChangeRequest
): { @statusCode statusCode: 204; }
  | McpGateway.Contract.LoginRequiredResponse
  | McpGateway.Contract.ForbiddenResponse
  | McpGateway.Contract.NotFoundResponse
  | McpGateway.Contract.UnavailableResponse;
}
