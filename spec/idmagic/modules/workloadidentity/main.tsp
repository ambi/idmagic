import "@typespec/http";
import "@typespec/openapi";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

@tag("Workload Identity")
namespace IdMagic.WorkloadIdentity {

namespace Operations {
model WagSettingsSuccess {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.WagSettings;
}

model WagProvidersSuccess {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.WagProviderListResponse;
}

model WagProviderSuccess {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.WagProviderResponse;
}

model WagProviderCreated {
  @statusCode statusCode: 201;
  @body body: IdMagic.Contract.WagProviderResponse;
}

model WagInvalidRequestResponse {
  @statusCode statusCode: 400;
  @header contentType: "application/problem+json";
  @body body: IdMagic.Contract.InvalidRequestError;
}

model WagProviderNotFoundResponse {
  @statusCode statusCode: 404;
  @header contentType: "application/problem+json";
  @body body: IdMagic.Contract.WagProviderNotFoundError;
}

alias WagAdminErrors = IdMagic.Contract.AuthenticationRequiredResponse | ListWorkloadTrustBundlesError403;
alias WagAdminWriteErrors = IdMagic.Contract.AuthenticationRequiredResponse | RegisterWorkloadTrustBundleError403;

@doc("管理者が WAG の受け入れ状態を参照する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:read"])
@TypeSpec.OpenAPI.operationId("GetWagSettings")
@route("/api/admin/v1/workload-identity/wag-settings")
@get
op GetWagSettings(): WagSettingsSuccess | WagAdminErrors;

@doc("管理者が WAG の受け入れ状態を変更する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:write"])
@TypeSpec.OpenAPI.operationId("PutWagSettings")
@route("/api/admin/v1/workload-identity/wag-settings")
@put
op PutWagSettings(@body body: IdMagic.Contract.WagSettings): WagSettingsSuccess | WagInvalidRequestResponse | WagAdminWriteErrors;

@doc("管理者がテナントの WAG 発行元を一覧する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:read"])
@TypeSpec.OpenAPI.operationId("ListWagProviders")
@route("/api/admin/v1/workload-identity/wag-providers")
@get
op ListWagProviders(): WagProvidersSuccess | WagAdminErrors;

@doc("管理者が WAG 発行元を登録する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:write"])
@TypeSpec.OpenAPI.operationId("CreateWagProvider")
@route("/api/admin/v1/workload-identity/wag-providers")
@post
op CreateWagProvider(@body body: IdMagic.Contract.WagProviderCreateRequest): WagProviderCreated | WagInvalidRequestResponse | WagAdminWriteErrors;

@doc("管理者が WAG 発行元の信頼登録を個別に参照する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:read"])
@TypeSpec.OpenAPI.operationId("GetWagProvider")
@route("/api/admin/v1/workload-identity/wag-providers/{provider_id}")
@get
op GetWagProvider(@path provider_id: string): WagProviderSuccess | WagProviderNotFoundResponse | WagAdminErrors;

@doc("管理者が WAG 発行元の名前、公開鍵または有効性を更新する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:write"])
@TypeSpec.OpenAPI.operationId("UpdateWagProvider")
@route("/api/admin/v1/workload-identity/wag-providers/{provider_id}")
@patch
op UpdateWagProvider(@path provider_id: string, @body body: IdMagic.Contract.WagProviderUpdateRequest): WagProviderSuccess | WagInvalidRequestResponse | WagProviderNotFoundResponse | WagAdminWriteErrors;

model WagAgentLinksSuccess {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.WagAgentLinkListResponse;
}

model WagAgentLinkSuccess {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.WagAgentLinkResponse;
}

model WagAgentLinkCreatedResponse {
  @statusCode statusCode: 201;
  @body body: IdMagic.Contract.WagAgentLinkResponse;
}

model WagAgentLinkDeletedResponse {
  @statusCode statusCode: 204;
}

model WagAgentLinkNotFoundResponse {
  @statusCode statusCode: 404;
  @header contentType: "application/problem+json";
  @body body: IdMagic.Contract.WagAgentLinkNotFoundError;
}

model WagAgentLinkConflictResponse {
  @statusCode statusCode: 409;
  @header contentType: "application/problem+json";
  @body body: IdMagic.Contract.WagAgentLinkConflictError;
}

model WagAgentLinkAgentNotFoundResponse {
  @statusCode statusCode: 422;
  @header contentType: "application/problem+json";
  @body body: IdMagic.Contract.WagAgentLinkAgentNotFoundError;
}

@doc("管理者が、WAG の外部主体と Agent の対応付けを一覧する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:read"])
@TypeSpec.OpenAPI.operationId("ListWagAgentLinks")
@route("/api/admin/v1/workload-identity/wag-agent-links")
@get
op ListWagAgentLinks(@query provider_id?: string, @query agent_id?: string): WagAgentLinksSuccess | WagAdminErrors;

@doc("管理者が、WAG の外部主体を登録済みの Agent に対応付ける。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:write"])
@TypeSpec.OpenAPI.operationId("CreateWagAgentLink")
@route("/api/admin/v1/workload-identity/wag-agent-links")
@post
op CreateWagAgentLink(@body body: IdMagic.Contract.WagAgentLinkCreateRequest): WagAgentLinkCreatedResponse | WagInvalidRequestResponse | WagProviderNotFoundResponse | WagAgentLinkConflictResponse | WagAgentLinkAgentNotFoundResponse | WagAdminWriteErrors;

@doc("管理者が、WAG の対応付けの対応先か有効性を更新する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:write"])
@TypeSpec.OpenAPI.operationId("UpdateWagAgentLink")
@route("/api/admin/v1/workload-identity/wag-agent-links/{link_id}")
@patch
op UpdateWagAgentLink(@path link_id: string, @body body: IdMagic.Contract.WagAgentLinkUpdateRequest): WagAgentLinkSuccess | WagInvalidRequestResponse | WagAgentLinkNotFoundResponse | WagAgentLinkAgentNotFoundResponse | WagAdminWriteErrors;

@doc("管理者が、WAG の対応付けを削除する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:write"])
@TypeSpec.OpenAPI.operationId("DeleteWagAgentLink")
@route("/api/admin/v1/workload-identity/wag-agent-links/{link_id}")
@delete
op DeleteWagAgentLink(@path link_id: string): WagAgentLinkDeletedResponse | WagAgentLinkNotFoundResponse | WagAdminWriteErrors;

model UpdateAgentWorkloadBindingSuccess_200 {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.AgentWorkloadBindingResponse;
}

@doc("管理者が関連付けのパターンと Agent を更新する。ID と状態は保つ。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:write"])
@TypeSpec.OpenAPI.operationId("UpdateAgentWorkloadBinding")
@route("/api/admin/v1/workload-identity/bindings/{binding_id}")
@patch
op UpdateAgentWorkloadBinding(
  @path binding_id: string,
  @body body: IdMagic.Contract.AgentWorkloadBindingUpdateRequest
): UpdateAgentWorkloadBindingSuccess_200 | CreateAgentWorkloadBindingError400 | IdMagic.Contract.AuthenticationRequiredResponse | CreateAgentWorkloadBindingError403 | CreateAgentWorkloadBindingError409 | CreateAgentWorkloadBindingError422 | AgentWorkloadBindingNotFoundResponse;

model PreviewAgentWorkloadBindingsSuccess_200 {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.AgentWorkloadBindingPreviewResponse;
}

@doc("主体の例の一致と、入力中のパターンの重なり候補を、保存せずに返す。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:read"])
@TypeSpec.OpenAPI.operationId("PreviewAgentWorkloadBindings")
@route("/api/admin/v1/workload-identity/trust-bundles/{trust_bundle_id}/bindings/preview")
@post
op PreviewAgentWorkloadBindings(
  @path trust_bundle_id: string,
  @body body: IdMagic.Contract.AgentWorkloadBindingPreviewRequest
): PreviewAgentWorkloadBindingsSuccess_200 | CreateAgentWorkloadBindingError400 | IdMagic.Contract.AuthenticationRequiredResponse | CreateAgentWorkloadBindingError403 | WorkloadTrustBundleNotFoundResponse;

model DiscoverWorkloadIssuerMetadataSuccess_200 {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.WorkloadIssuerMetadataResponse;
}

model DiscoverWorkloadIssuerMetadataError400 {
  @statusCode statusCode: 400;
  @header contentType: "application/problem+json";
  @body body: IdMagic.Contract.InvalidRequestError | IdMagic.Contract.WorkloadIssuerMetadataInvalidError;
}

@doc("発行者の Discovery 文書を読み、issuer と JWKS URI を検証して入力候補を返す。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:write"])
@TypeSpec.OpenAPI.operationId("DiscoverWorkloadIssuerMetadata")
@route("/api/admin/v1/workload-identity/issuer-metadata")
@post
op DiscoverWorkloadIssuerMetadata(
  @body body: IdMagic.Contract.WorkloadIssuerMetadataRequest
): DiscoverWorkloadIssuerMetadataSuccess_200 | DiscoverWorkloadIssuerMetadataError400 | IdMagic.Contract.AuthenticationRequiredResponse | CreateAgentWorkloadBindingError403;

model FindGitHubRepositorySuccess_200 {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.GitHubRepositoryResponse;
}

model FindGitHubRepositoryError400 {
  @statusCode statusCode: 400;
  @header contentType: "application/problem+json";
  @body body: IdMagic.Contract.InvalidRequestError | IdMagic.Contract.GitHubRepositoryUnavailableError;
}

@doc("GitHub の公開 API から、GitHub Actions の主体に使う所有者とリポジトリの ID を読む。何も保存しない。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:write"])
@TypeSpec.OpenAPI.operationId("FindGitHubRepository")
@route("/api/admin/v1/workload-identity/github-repository")
@post
op FindGitHubRepository(
  @body body: IdMagic.Contract.GitHubRepositoryRequest
): FindGitHubRepositorySuccess_200 | FindGitHubRepositoryError400 | IdMagic.Contract.AuthenticationRequiredResponse | CreateAgentWorkloadBindingError403;

model WorkloadTrustBundleNotFoundResponse {
  @statusCode statusCode: 404;
  @header contentType: "application/problem+json";
  @body body: IdMagic.Contract.WorkloadTrustBundleNotFoundError;
}

model AgentWorkloadBindingNotFoundResponse {
  @statusCode statusCode: 404;
  @header contentType: "application/problem+json";
  @body body: IdMagic.Contract.AgentWorkloadBindingNotFoundError;
}

model ListWorkloadTrustBundlesSuccess_200 {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.WorkloadTrustBundleListResponse;
}

union ListWorkloadTrustBundlesError403Body {
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.AccessDeniedError,
}

model ListWorkloadTrustBundlesError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: ListWorkloadTrustBundlesError403Body;
}

@doc("管理者が、自身のテナントの WorkloadTrustBundle を一覧する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:read"])
@TypeSpec.OpenAPI.operationId("ListWorkloadTrustBundles")
@route("/api/admin/v1/workload-identity/trust-bundles")
@get
op ListWorkloadTrustBundles(

): ListWorkloadTrustBundlesSuccess_200 | IdMagic.Contract.AuthenticationRequiredResponse | ListWorkloadTrustBundlesError403;

model GetWorkloadTrustBundleSuccess_200 {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.WorkloadTrustBundleResponse;
}

union GetWorkloadTrustBundleError403Body {
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.AccessDeniedError,
}

model GetWorkloadTrustBundleError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: GetWorkloadTrustBundleError403Body;
}

@doc("管理者が WorkloadTrustBundle を一つ読む。他のテナントのバンドルは存在しないものとして扱う。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:read"])
@TypeSpec.OpenAPI.operationId("GetWorkloadTrustBundle")
@route("/api/admin/v1/workload-identity/trust-bundles/{trust_bundle_id}")
@get
op GetWorkloadTrustBundle(
  @path trust_bundle_id: string
): GetWorkloadTrustBundleSuccess_200 | IdMagic.Contract.AuthenticationRequiredResponse | GetWorkloadTrustBundleError403 | WorkloadTrustBundleNotFoundResponse;

model RegisterWorkloadTrustBundleSuccess_201 {
  @statusCode statusCode: 201;
  @body body: IdMagic.Contract.WorkloadTrustBundleResponse;
}

union RegisterWorkloadTrustBundleError400Body {
  IdMagic.Contract.InvalidRequestError,
}

model RegisterWorkloadTrustBundleError400 {
  @statusCode statusCode: 400;
  @header contentType: "application/problem+json";
  @body body: RegisterWorkloadTrustBundleError400Body;
}

union RegisterWorkloadTrustBundleError403Body {
  IdMagic.Contract.CsrfFailedError,
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.InvalidOriginError,
  IdMagic.Contract.AccessDeniedError,
}

model RegisterWorkloadTrustBundleError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: RegisterWorkloadTrustBundleError403Body;
}

union RegisterWorkloadTrustBundleError409Body {
  IdMagic.Contract.WorkloadTrustBundleNameConflictError,
  IdMagic.Contract.WorkloadTrustBundleIssuerConflictError,
  IdMagic.Contract.WorkloadTrustBundleTrustDomainConflictError,
}

model RegisterWorkloadTrustBundleError409 {
  @statusCode statusCode: 409;
  @header contentType: "application/problem+json";
  @body body: RegisterWorkloadTrustBundleError409Body;
}

union RegisterWorkloadTrustBundleError422Body {
  IdMagic.Contract.WorkloadTrustBundleJwksRequiredError,
  IdMagic.Contract.WorkloadTrustBundleJwksSourceConflictError,
  IdMagic.Contract.WorkloadTrustBundleNameRequiredError,
  IdMagic.Contract.WorkloadTrustBundleIssuerRequiredError,
  IdMagic.Contract.WorkloadTrustBundleAudiencesRequiredError,
  IdMagic.Contract.WorkloadTrustBundleInvalidTtlError,
  IdMagic.Contract.WorkloadTrustBundleInvalidTrustDomainError,
  IdMagic.Contract.WorkloadTrustBundleInvalidIssuerError,
}

model RegisterWorkloadTrustBundleError422 {
  @statusCode statusCode: 422;
  @header contentType: "application/problem+json";
  @body body: RegisterWorkloadTrustBundleError422Body;
}

@doc("管理者が、自身のテナントに WorkloadTrustBundle を登録する。`name` と `issuer` はどちらもテナントの中で一意でなければならない。`spiffe` の信頼設定では、`trust_domain` が `spiffe` の信頼設定の間で一意でなければならない。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:write"])
@TypeSpec.OpenAPI.operationId("RegisterWorkloadTrustBundle")
@route("/api/admin/v1/workload-identity/trust-bundles")
@post
op RegisterWorkloadTrustBundle(
  @body body: IdMagic.Contract.WorkloadTrustBundleRegisterRequest
): RegisterWorkloadTrustBundleSuccess_201 | RegisterWorkloadTrustBundleError400 | IdMagic.Contract.AuthenticationRequiredResponse | RegisterWorkloadTrustBundleError403 | RegisterWorkloadTrustBundleError409 | RegisterWorkloadTrustBundleError422;

model UpdateWorkloadTrustBundleSuccess_200 {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.WorkloadTrustBundleResponse;
}

union UpdateWorkloadTrustBundleError400Body {
  IdMagic.Contract.InvalidRequestError,
}

model UpdateWorkloadTrustBundleError400 {
  @statusCode statusCode: 400;
  @header contentType: "application/problem+json";
  @body body: UpdateWorkloadTrustBundleError400Body;
}

union UpdateWorkloadTrustBundleError403Body {
  IdMagic.Contract.CsrfFailedError,
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.InvalidOriginError,
  IdMagic.Contract.AccessDeniedError,
}

model UpdateWorkloadTrustBundleError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: UpdateWorkloadTrustBundleError403Body;
}

union UpdateWorkloadTrustBundleError409Body {
  IdMagic.Contract.WorkloadTrustBundleNameConflictError,
  IdMagic.Contract.WorkloadTrustBundleIssuerConflictError,
}

model UpdateWorkloadTrustBundleError409 {
  @statusCode statusCode: 409;
  @header contentType: "application/problem+json";
  @body body: UpdateWorkloadTrustBundleError409Body;
}

union UpdateWorkloadTrustBundleError422Body {
  IdMagic.Contract.WorkloadTrustBundleJwksSourceConflictError,
  IdMagic.Contract.WorkloadTrustBundleNameRequiredError,
  IdMagic.Contract.WorkloadTrustBundleAudiencesRequiredError,
  IdMagic.Contract.WorkloadTrustBundleInvalidTtlError,
}

model UpdateWorkloadTrustBundleError422 {
  @statusCode statusCode: 422;
  @header contentType: "application/problem+json";
  @body body: UpdateWorkloadTrustBundleError422Body;
}

@doc("管理者が、WorkloadTrustBundle の `name`、`jwks_uri`、`jwks`、`accepted_audiences`、`max_subject_token_ttl_seconds`、`include_subject_in_tokens` を更新する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:write"])
@TypeSpec.OpenAPI.operationId("UpdateWorkloadTrustBundle")
@route("/api/admin/v1/workload-identity/trust-bundles/{trust_bundle_id}")
@patch
op UpdateWorkloadTrustBundle(
  @path trust_bundle_id: string,
  @body body: IdMagic.Contract.WorkloadTrustBundleUpdateRequest
): UpdateWorkloadTrustBundleSuccess_200 | UpdateWorkloadTrustBundleError400 | IdMagic.Contract.AuthenticationRequiredResponse | UpdateWorkloadTrustBundleError403 | UpdateWorkloadTrustBundleError409 | UpdateWorkloadTrustBundleError422 | WorkloadTrustBundleNotFoundResponse;

model DisableWorkloadTrustBundleSuccess_204 {
  @statusCode statusCode: 204;
}

union DisableWorkloadTrustBundleError403Body {
  IdMagic.Contract.CsrfFailedError,
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.InvalidOriginError,
  IdMagic.Contract.AccessDeniedError,
}

model DisableWorkloadTrustBundleError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: DisableWorkloadTrustBundleError403Body;
}

@doc("管理者が WorkloadTrustBundle を無効にする。その下のすべてのバインディングは、フェイルクローズでトークン交換に使えなくなる。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:write"])
@TypeSpec.OpenAPI.operationId("DisableWorkloadTrustBundle")
@route("/api/admin/v1/workload-identity/trust-bundles/{trust_bundle_id}/disable")
@post
op DisableWorkloadTrustBundle(
  @path trust_bundle_id: string,): DisableWorkloadTrustBundleSuccess_204 | IdMagic.Contract.AuthenticationRequiredResponse | DisableWorkloadTrustBundleError403 | WorkloadTrustBundleNotFoundResponse;

model EnableWorkloadTrustBundleSuccess_204 {
  @statusCode statusCode: 204;
}

union EnableWorkloadTrustBundleError403Body {
  IdMagic.Contract.CsrfFailedError,
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.InvalidOriginError,
  IdMagic.Contract.AccessDeniedError,
}

model EnableWorkloadTrustBundleError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: EnableWorkloadTrustBundleError403Body;
}

@doc("管理者が、無効にした WorkloadTrustBundle を再び有効にする。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:write"])
@TypeSpec.OpenAPI.operationId("EnableWorkloadTrustBundle")
@route("/api/admin/v1/workload-identity/trust-bundles/{trust_bundle_id}/enable")
@post
op EnableWorkloadTrustBundle(
  @path trust_bundle_id: string,): EnableWorkloadTrustBundleSuccess_204 | IdMagic.Contract.AuthenticationRequiredResponse | EnableWorkloadTrustBundleError403 | WorkloadTrustBundleNotFoundResponse;

model DeleteWorkloadTrustBundleSuccess_204 {
  @statusCode statusCode: 204;
}

union DeleteWorkloadTrustBundleError403Body {
  IdMagic.Contract.CsrfFailedError,
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.InvalidOriginError,
  IdMagic.Contract.AccessDeniedError,
}

model DeleteWorkloadTrustBundleError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: DeleteWorkloadTrustBundleError403Body;
}

@doc("管理者が WorkloadTrustBundle を削除する。その下の AgentWorkloadBinding も一緒に削除する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:write"])
@TypeSpec.OpenAPI.operationId("DeleteWorkloadTrustBundle")
@route("/api/admin/v1/workload-identity/trust-bundles/{trust_bundle_id}")
@delete
op DeleteWorkloadTrustBundle(
  @path trust_bundle_id: string
): DeleteWorkloadTrustBundleSuccess_204 | IdMagic.Contract.AuthenticationRequiredResponse | DeleteWorkloadTrustBundleError403 | WorkloadTrustBundleNotFoundResponse;

model RefreshWorkloadTrustBundleJWKSSuccess_200 {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.WorkloadTrustBundleRefreshResponse;
}

union RefreshWorkloadTrustBundleJWKSError403Body {
  IdMagic.Contract.CsrfFailedError,
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.InvalidOriginError,
  IdMagic.Contract.AccessDeniedError,
}

model RefreshWorkloadTrustBundleJWKSError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: RefreshWorkloadTrustBundleJWKSError403Body;
}

@doc("管理者が、WorkloadTrustBundle の JWKS に到達できることをその場で確かめ、設定の誤りが問題になる前に見つけられるようにする。成功すると `jwks_cached_at` を更新する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:write"])
@TypeSpec.OpenAPI.operationId("RefreshWorkloadTrustBundleJWKS")
@route("/api/admin/v1/workload-identity/trust-bundles/{trust_bundle_id}/refresh")
@post
op RefreshWorkloadTrustBundleJWKS(
  @path trust_bundle_id: string,): RefreshWorkloadTrustBundleJWKSSuccess_200 | IdMagic.Contract.AuthenticationRequiredResponse | RefreshWorkloadTrustBundleJWKSError403 | WorkloadTrustBundleNotFoundResponse;

model ListAgentWorkloadBindingsSuccess_200 {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.AgentWorkloadBindingListResponse;
}

union ListAgentWorkloadBindingsError403Body {
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.AccessDeniedError,
}

model ListAgentWorkloadBindingsError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: ListAgentWorkloadBindingsError403Body;
}

@doc("管理者が、WorkloadTrustBundle の下の AgentWorkloadBinding を一覧する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:read"])
@TypeSpec.OpenAPI.operationId("ListAgentWorkloadBindings")
@route("/api/admin/v1/workload-identity/trust-bundles/{trust_bundle_id}/bindings")
@get
op ListAgentWorkloadBindings(
  @path trust_bundle_id: string
): ListAgentWorkloadBindingsSuccess_200 | IdMagic.Contract.AuthenticationRequiredResponse | ListAgentWorkloadBindingsError403 | WorkloadTrustBundleNotFoundResponse;

model CreateAgentWorkloadBindingSuccess_201 {
  @statusCode statusCode: 201;
  @body body: IdMagic.Contract.AgentWorkloadBindingResponse;
}

union CreateAgentWorkloadBindingError400Body {
  IdMagic.Contract.InvalidRequestError,
}

model CreateAgentWorkloadBindingError400 {
  @statusCode statusCode: 400;
  @header contentType: "application/problem+json";
  @body body: CreateAgentWorkloadBindingError400Body;
}

union CreateAgentWorkloadBindingError403Body {
  IdMagic.Contract.CsrfFailedError,
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.InvalidOriginError,
  IdMagic.Contract.AccessDeniedError,
}

model CreateAgentWorkloadBindingError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: CreateAgentWorkloadBindingError403Body;
}

model CreateAgentWorkloadBindingError409 {
  @statusCode statusCode: 409;
  @header contentType: "application/problem+json";
  @body body: IdMagic.Contract.AgentWorkloadBindingPatternConflictError;
}

union CreateAgentWorkloadBindingError422Body {
  IdMagic.Contract.AgentWorkloadBindingAgentNotFoundError,
  IdMagic.Contract.AgentWorkloadBindingPatternRequiredError,
}

model CreateAgentWorkloadBindingError422 {
  @statusCode statusCode: 422;
  @header contentType: "application/problem+json";
  @body body: CreateAgentWorkloadBindingError422Body;
}

@doc("管理者が、WorkloadTrustBundle の下に AgentWorkloadBinding を作成する。`agent_id` は同じテナントに存在する Agent を指さなければならない（WorkloadIdentityReferencesStayTenantLocal）。一つの `trust_bundle_id` の中で、`subject_pattern` が完全に重複するものは拒否する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:write"])
@TypeSpec.OpenAPI.operationId("CreateAgentWorkloadBinding")
@route("/api/admin/v1/workload-identity/trust-bundles/{trust_bundle_id}/bindings")
@post
op CreateAgentWorkloadBinding(
  @path trust_bundle_id: string,
  @body body: IdMagic.Contract.AgentWorkloadBindingCreateRequest
): CreateAgentWorkloadBindingSuccess_201 | CreateAgentWorkloadBindingError400 | IdMagic.Contract.AuthenticationRequiredResponse | CreateAgentWorkloadBindingError403 | CreateAgentWorkloadBindingError409 | CreateAgentWorkloadBindingError422 | WorkloadTrustBundleNotFoundResponse;

model DisableAgentWorkloadBindingSuccess_204 {
  @statusCode statusCode: 204;
}

union DisableAgentWorkloadBindingError403Body {
  IdMagic.Contract.CsrfFailedError,
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.InvalidOriginError,
  IdMagic.Contract.AccessDeniedError,
}

model DisableAgentWorkloadBindingError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: DisableAgentWorkloadBindingError403Body;
}

@doc("管理者が AgentWorkloadBinding を無効にする。以降はトークン交換に使えない。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:write"])
@TypeSpec.OpenAPI.operationId("DisableAgentWorkloadBinding")
@route("/api/admin/v1/workload-identity/bindings/{binding_id}/disable")
@post
op DisableAgentWorkloadBinding(
  @path binding_id: string,): DisableAgentWorkloadBindingSuccess_204 | IdMagic.Contract.AuthenticationRequiredResponse | DisableAgentWorkloadBindingError403 | AgentWorkloadBindingNotFoundResponse;

model EnableAgentWorkloadBindingSuccess_204 {
  @statusCode statusCode: 204;
}

union EnableAgentWorkloadBindingError403Body {
  IdMagic.Contract.CsrfFailedError,
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.InvalidOriginError,
  IdMagic.Contract.AccessDeniedError,
}

model EnableAgentWorkloadBindingError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: EnableAgentWorkloadBindingError403Body;
}

@doc("管理者が、無効にした AgentWorkloadBinding を再び有効にする。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:write"])
@TypeSpec.OpenAPI.operationId("EnableAgentWorkloadBinding")
@route("/api/admin/v1/workload-identity/bindings/{binding_id}/enable")
@post
op EnableAgentWorkloadBinding(
  @path binding_id: string,): EnableAgentWorkloadBindingSuccess_204 | IdMagic.Contract.AuthenticationRequiredResponse | EnableAgentWorkloadBindingError403 | AgentWorkloadBindingNotFoundResponse;

model DeleteAgentWorkloadBindingSuccess_204 {
  @statusCode statusCode: 204;
}

union DeleteAgentWorkloadBindingError403Body {
  IdMagic.Contract.CsrfFailedError,
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.InvalidOriginError,
  IdMagic.Contract.AccessDeniedError,
}

model DeleteAgentWorkloadBindingError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: DeleteAgentWorkloadBindingError403Body;
}

@doc("管理者が AgentWorkloadBinding を削除する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["workload-identity:write"])
@TypeSpec.OpenAPI.operationId("DeleteAgentWorkloadBinding")
@route("/api/admin/v1/workload-identity/bindings/{binding_id}")
@delete
op DeleteAgentWorkloadBinding(
  @path binding_id: string
): DeleteAgentWorkloadBindingSuccess_204 | IdMagic.Contract.AuthenticationRequiredResponse | DeleteAgentWorkloadBindingError403 | AgentWorkloadBindingNotFoundResponse;
}

}
