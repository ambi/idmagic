import "@typespec/http";
import "@typespec/openapi";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

@tag("Signing Keys")
namespace IdMagic.SigningKeys {

namespace Operations {
model GetJwksSuccess_200 {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.JWKS;
}

@doc("解決したテナントの JWKS（RFC 7517）を返す公開インターフェース。レルムの接頭辞のないリクエストは、デフォルトのテナントへ解決する。")
@useAuth(NoAuth)
@TypeSpec.OpenAPI.operationId("GetJwks")
@route("/jwks")
@get
op GetJwks(

): GetJwksSuccess_200;

model ListTenantJwksSuccess_200 {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.JWKS;
}

@doc("指定したテナントの JWKS（RFC 7517）。そのテナントの active と verifying（retired だが期限切れでない）の鍵だけを含むので、テナント B の kid がテナント A の JWKS に現れることはない。Relying Party は、自身のテナントが発行したトークンの署名をこの URL で検証する。認証は不要である。")
@useAuth(NoAuth)
@TypeSpec.OpenAPI.operationId("ListTenantJwks")
@route("/realms/{tenant_id}/jwks")
@get
op ListTenantJwks(
  @path tenant_id: string
): ListTenantJwksSuccess_200;

model ListAdminKeysSuccess_200 {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.AdminKeyListResponse;
}

union ListAdminKeysError403Body {
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.AccessDeniedError,
}

model ListAdminKeysError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: ListAdminKeysError403Body;
}

@doc("テナントの管理者が、自身のテナントの JWKS にある署名鍵（active と verifying）のメタデータを読む。対象は `context.tenant_id` に固定されるので、テナントを横断した読み取りは構造上起こらない。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["signing-keys:read"])
@TypeSpec.OpenAPI.operationId("ListAdminKeys")
@route("/api/admin/v1/keys")
@get
op ListAdminKeys(
  @query usage?: IdMagic.Contract.KeyUsage,
  @query scope_id?: string
): ListAdminKeysSuccess_200 | RotateTenantSigningKeyError400 | IdMagic.Contract.AuthenticationRequiredResponse | ListAdminKeysError403;

model GetAdminKeySuccess_200 {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.AdminKeyResponse;
}

union GetAdminKeyError403Body {
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.AccessDeniedError,
}

model GetAdminKeyError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: GetAdminKeyError403Body;
}

union GetAdminKeyError404Body {
  IdMagic.Contract.SigningKeyNotFoundError,
}

model GetAdminKeyError404 {
  @statusCode statusCode: 404;
  @header contentType: "application/problem+json";
  @body body: GetAdminKeyError404Body;
}

@doc("テナントの管理者が、自身のテナントの署名鍵を kid で一つ読む。他のテナントの kid も、存在しない kid も InvalidRequestError になる。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["signing-keys:read"])
@TypeSpec.OpenAPI.operationId("GetAdminKey")
@route("/api/admin/v1/keys/{kid}")
@get
op GetAdminKey(
  @path kid: string,
  @query usage?: IdMagic.Contract.KeyUsage,
  @query scope_id?: string
): GetAdminKeySuccess_200 | RotateTenantSigningKeyError400 | IdMagic.Contract.AuthenticationRequiredResponse | GetAdminKeyError403 | GetAdminKeyError404;

model RotateTenantSigningKeySuccess_200 {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.AdminRotateKeyResponse;
}

union RotateTenantSigningKeyError400Body {
  IdMagic.Contract.InvalidRequestError,
}

model RotateTenantSigningKeyError400 {
  @statusCode statusCode: 400;
  @header contentType: "application/problem+json";
  @body body: RotateTenantSigningKeyError400Body;
}

union RotateTenantSigningKeyError403Body {
  IdMagic.Contract.CsrfFailedError,
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.InvalidOriginError,
  IdMagic.Contract.AccessDeniedError,
}

model RotateTenantSigningKeyError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: RotateTenantSigningKeyError403Body;
}

union RotateTenantSigningKeyError503Body {
  IdMagic.Contract.KeyStoreUnavailableError,
}

model RotateTenantSigningKeyError503 {
  @statusCode statusCode: 503;
  @header contentType: "application/problem+json";
  @body body: RotateTenantSigningKeyError503Body;
}

@doc("action で即時のローテーション、XML 鍵の準備、確認付きの切り替えを選ぶ。共有 XML 鍵では即時切り替えを拒否し、省略時は prepare を選ぶ。準備では旧鍵を有効に保ち、確認付きの切り替えで旧鍵の 7 日の猶予を開始する。準備済みでない kid と確認のない activate は 400 invalid_request で拒否する。Active の鍵を持たない用途とスコープの組は 404 key_not_found で拒否し、鍵を作らない。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["signing-keys:write"])
@TypeSpec.OpenAPI.operationId("RotateTenantSigningKey")
@route("/api/admin/v1/keys/rotate")
@post
op RotateTenantSigningKey(
  @body body?: IdMagic.Contract.AdminRotateKeyRequest
): RotateTenantSigningKeySuccess_200 | IdMagic.Contract.AuthenticationRequiredResponse | RotateTenantSigningKeyError400 | RotateTenantSigningKeyError403 | GetAdminKeyError404 | RotateTenantSigningKeyError503;

model DisableTenantKeySuccess_200 {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.AdminKeyResponse;
}

union DisableTenantKeyError400Body {
  IdMagic.Contract.InvalidRequestError,
}

model DisableTenantKeyError400 {
  @statusCode statusCode: 400;
  @header contentType: "application/problem+json";
  @body body: DisableTenantKeyError400Body;
}

union DisableTenantKeyError403Body {
  IdMagic.Contract.CsrfFailedError,
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.InvalidOriginError,
  IdMagic.Contract.AccessDeniedError,
}

model DisableTenantKeyError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: DisableTenantKeyError403Body;
}

union DisableTenantKeyError404Body {
  IdMagic.Contract.SigningKeyNotFoundError,
}

model DisableTenantKeyError404 {
  @statusCode statusCode: 404;
  @header contentType: "application/problem+json";
  @body body: DisableTenantKeyError404Body;
}

union DisableTenantKeyError503Body {
  IdMagic.Contract.KeyStoreUnavailableError,
}

model DisableTenantKeyError503 {
  @statusCode statusCode: 503;
  @header contentType: "application/problem+json";
  @body body: DisableTenantKeyError503Body;
}

@doc("テナントの管理者が、有効でない署名鍵を kid で一つ Archived にし、鍵素材を保持して公開から除き、SigningKeyDisabled を発行する。アーカイブ済みの鍵への再要求は 200 と鍵を返し、状態もイベントも増やさない。現在の署名鍵の無効化は拒否する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["signing-keys:write"])
@TypeSpec.OpenAPI.operationId("DisableTenantKey")
@route("/api/admin/v1/keys/{kid}/disable")
@post
op DisableTenantKey(
  @path kid: string,
  @query usage?: IdMagic.Contract.KeyUsage,
  @query scope_id?: string): DisableTenantKeySuccess_200 | DisableTenantKeyError400 | IdMagic.Contract.AuthenticationRequiredResponse | DisableTenantKeyError403 | DisableTenantKeyError404 | DisableTenantKeyError503;

model ListTenantKeyHealthHttpResponse {
  tenants: IdMagic.Contract.TenantSigningKey[];
}

model ListTenantKeyHealthSuccess_200 {
  @statusCode statusCode: 200;
  @body body: ListTenantKeyHealthHttpResponse;
}

union ListTenantKeyHealthError403Body {
  IdMagic.Contract.StepUpRequiredError,
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.AccessDeniedError,
}

model ListTenantKeyHealthError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: ListTenantKeyHealthError403Body;
}

@doc("制御面の呼び出し元が、テナントを横断して署名鍵の健全性（プロバイダー、有効な kid、鍵の数、プロバイダーへの到達性）を一覧する。呼び出し元は、制御面テナントに所属し、有効ロールに `system_admin` を含み、制御面テナントの経路から呼び出す有効なユーザーでなければならない。他のテナントの `system_admin` は AccessDeniedError で拒否され、他のテナントの識別子も状態も観測しない。秘密鍵は返さない。フェイルクローズの条件を判断し、ローテーションから漏れたテナントを見つけるために使う（REQ-SIGNINGKEYS-008、REQ-SIGNINGKEYS-009）。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["signing-keys:read"])
@TypeSpec.OpenAPI.operationId("ListTenantKeyHealth")
@route("/api/admin/v1/keys/health")
@get
op ListTenantKeyHealth(

): ListTenantKeyHealthSuccess_200 | IdMagic.Contract.StepUpAuthenticationRequiredResponse | ListTenantKeyHealthError403;
}

}
