import "@typespec/http";
import "@typespec/openapi";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

@tag("UpstreamOAuth")
namespace IdMagic.UpstreamOAuth {

namespace Operations {

model AdminForbidden {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: IdMagic.Contract.CsrfFailedError | IdMagic.Contract.InsufficientScopeError | IdMagic.Contract.InvalidOriginError | IdMagic.Contract.AccessDeniedError;
}

model AccountForbidden {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: IdMagic.Contract.CsrfFailedError | IdMagic.Contract.InvalidOriginError | IdMagic.Contract.AccessDeniedError;
}

model InvalidRequest {
  @statusCode statusCode: 400;
  @header contentType: "application/problem+json";
  @body body: IdMagic.Contract.InvalidRequestError;
}

model ConnectorNotFound {
  @statusCode statusCode: 404;
  @header contentType: "application/problem+json";
  @body body: IdMagic.Contract.UpstreamOAuthConnectorNotFoundError;
}

model ConnectorConflict {
  @statusCode statusCode: 409;
  @header contentType: "application/problem+json";
  @body body: IdMagic.Contract.UpstreamOAuthConnectorConflictError;
}

model ConnectorCreated {
  @statusCode statusCode: 201;
  @body body: IdMagic.Contract.UpstreamOAuthConnector;
}

model ConnectorOk {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.UpstreamOAuthConnector;
}

model NoContent {
  @statusCode statusCode: 204;
}

@doc("管理者がコネクタを作成する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["connectors:write"])
@TypeSpec.OpenAPI.operationId("CreateUpstreamOAuthConnector")
@route("/api/admin/v1/upstream-oauth/connectors")
@post
op CreateUpstreamOAuthConnector(@body body: IdMagic.Contract.UpstreamOAuthConnectorCreateRequest): ConnectorCreated | InvalidRequest | IdMagic.Contract.AuthenticationRequiredResponse | AdminForbidden | ConnectorConflict;

model DiscoveryRateLimited {
  @statusCode statusCode: 429;
  @header contentType: "application/json";
  @header cacheControl: "no-store";
  @doc("本文の retry_after_seconds と同じ再試行待ち時間（秒）。")
  @header("Retry-After") retryAfter: int32;
  @body body: IdMagic.Contract.RateLimitedError;
}

@doc("管理者が中継先の URL から、必要な認証と認可サーバーを検出する。何も保存しない（REQ-UPSTREAMOAUTH-020）。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["connectors:write"])
@TypeSpec.OpenAPI.operationId("DiscoverUpstreamOAuth")
@route("/api/admin/v1/upstream-oauth/discoveries")
@post
op DiscoverUpstreamOAuth(@body body: IdMagic.Contract.UpstreamOAuthDiscoveryRequest): { @statusCode statusCode: 200; @body body: IdMagic.Contract.UpstreamOAuthDiscovery; } | InvalidRequest | IdMagic.Contract.AuthenticationRequiredResponse | AdminForbidden | DiscoveryRateLimited;

@doc("管理者がテナントのコネクタを一覧する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["connectors:read"])
@TypeSpec.OpenAPI.operationId("ListUpstreamOAuthConnectors")
@route("/api/admin/v1/upstream-oauth/connectors")
@get
op ListUpstreamOAuthConnectors(): { @statusCode statusCode: 200; @body body: IdMagic.Contract.UpstreamOAuthConnectorList; } | IdMagic.Contract.AuthenticationRequiredResponse | AdminForbidden;

@doc("管理者がコネクタを参照する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["connectors:read"])
@TypeSpec.OpenAPI.operationId("GetUpstreamOAuthConnector")
@route("/api/admin/v1/upstream-oauth/connectors/{id}")
@get
op GetUpstreamOAuthConnector(@path id: string): ConnectorOk | IdMagic.Contract.AuthenticationRequiredResponse | AdminForbidden | ConnectorNotFound;

@doc("管理者がコネクタを更新する。`status` で無効化と再開を行う。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["connectors:write"])
@TypeSpec.OpenAPI.operationId("UpdateUpstreamOAuthConnector")
@route("/api/admin/v1/upstream-oauth/connectors/{id}")
@patch(#{ implicitOptionality: false })
op UpdateUpstreamOAuthConnector(@path id: string, @body body: IdMagic.Contract.UpstreamOAuthConnectorUpdateRequest): ConnectorOk | InvalidRequest | IdMagic.Contract.AuthenticationRequiredResponse | AdminForbidden | ConnectorNotFound | ConnectorConflict;

@doc("管理者がコネクタと、その接続と進行中の連携を削除する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["connectors:write"])
@TypeSpec.OpenAPI.operationId("DeleteUpstreamOAuthConnector")
@route("/api/admin/v1/upstream-oauth/connectors/{id}")
@delete
op DeleteUpstreamOAuthConnector(@path id: string): NoContent | IdMagic.Contract.AuthenticationRequiredResponse | AdminForbidden | ConnectorNotFound;

@doc("本人が連携できるコネクタと、自分の接続を一覧する。")
@TypeSpec.OpenAPI.operationId("ListMyUpstreamOAuthConnections")
@route("/api/account/v1/upstream-oauth/connections")
@get
op ListMyUpstreamOAuthConnections(): { @statusCode statusCode: 200; @body body: IdMagic.Contract.UpstreamOAuthMyConnectionList; } | IdMagic.Contract.AuthenticationRequiredResponse | AccountForbidden;

@doc("本人がブラウザーセッションで連携を開始し、上流の認可 URL を受け取る。")
@TypeSpec.OpenAPI.operationId("AuthorizeMyUpstreamOAuthConnection")
@route("/api/account/v1/upstream-oauth/connections/{connector_id}/authorize")
@post
op AuthorizeMyUpstreamOAuthConnection(@path connector_id: string, @body body: IdMagic.Contract.UpstreamOAuthAuthorizeRequest): { @statusCode statusCode: 200; @body body: IdMagic.Contract.UpstreamOAuthAuthorizeResponse; } | { @statusCode statusCode: 400; @header contentType: "application/problem+json"; @body body: IdMagic.Contract.InvalidRequestError | IdMagic.Contract.UpstreamOAuthInvalidScopeError; } | IdMagic.Contract.AuthenticationRequiredResponse | AccountForbidden | ConnectorNotFound;

@doc("本人がブラウザーセッションで接続を解除する。")
@TypeSpec.OpenAPI.operationId("UnlinkMyUpstreamOAuthConnection")
@route("/api/account/v1/upstream-oauth/connections/{connector_id}")
@delete
op UnlinkMyUpstreamOAuthConnection(@path connector_id: string): NoContent | IdMagic.Contract.AuthenticationRequiredResponse | AccountForbidden | { @statusCode statusCode: 404; @header contentType: "application/problem+json"; @body body: IdMagic.Contract.UpstreamOAuthConnectionNotFoundError; };

@doc("上流の認可サーバーからのコールバックを受け、結果をアカウントポータルの `result` へ載せて戻す。")
@useAuth(NoAuth)
@TypeSpec.OpenAPI.operationId("CompleteUpstreamOAuthConnection")
@route("/api/upstream-oauth/v1/callback/{connector_id}")
@get
op CompleteUpstreamOAuthConnection(@path connector_id: string, @query state?: string, @query code?: string, @query error?: string, @query iss?: string): { @statusCode statusCode: 302; @header location: string; };

@doc("上流の認可サーバーが読むクライアント ID の文書を返す（REQ-UPSTREAMOAUTH-022）。")
@useAuth(NoAuth)
@TypeSpec.OpenAPI.operationId("GetUpstreamOAuthClientMetadataDocument")
@route("/api/upstream-oauth/v1/clients/{connector_id}")
@get
op GetUpstreamOAuthClientMetadataDocument(@path connector_id: string): { @statusCode statusCode: 200; @body body: IdMagic.Contract.UpstreamOAuthClientMetadataDocument; } | ConnectorNotFound;

}

}
