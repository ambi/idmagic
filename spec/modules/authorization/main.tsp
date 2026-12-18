import "@typespec/http";
import "@typespec/openapi";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

@tag("Authorization")
namespace IdMagic.Authorization {

namespace Operations {
model ListMcpAssignmentsHttpResponse {
  tuples: IdMagic.Contract.McpAssignment[];
  consistency: string;
}

model ListMcpAssignmentsSuccess_200 {
  @statusCode statusCode: 200;
  @body body: ListMcpAssignmentsHttpResponse;
}

union ListMcpAssignmentsError400Body {
  IdMagic.Contract.InvalidRequestError,
}

model ListMcpAssignmentsError400 {
  @statusCode statusCode: 400;
  @header contentType: "application/problem+json";
  @body body: ListMcpAssignmentsError400Body;
}

union ListMcpAssignmentsError403Body {
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.AccessDeniedError,
}

model ListMcpAssignmentsError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: ListMcpAssignmentsError403Body;
}

@doc("管理者がテナント内の接続先の利用割当を、接続先、段階や主体で絞り込み、双方向のキーセットページングで一覧する。続きは Link ヘッダーから得る。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["interactive_session"])
@TypeSpec.OpenAPI.operationId("ListMcpAssignments")
@route("/api/admin/v1/mcp-assignments")
@get
op ListMcpAssignments(
  @query resource_type?: "idmagic_mcp_operation",
  @query resource_id?: string,
  @query relation?: IdMagic.Contract.McpAssignmentStage,
  @query subject_type?: IdMagic.Contract.McpAssignmentSubject,
  @query subject_id?: string,
  @query cursor?: string,
  @query limit?: int32
): ListMcpAssignmentsSuccess_200 | ListMcpAssignmentsError400 | IdMagic.Contract.AuthenticationRequiredResponse | ListMcpAssignmentsError403;

model WriteMcpAssignmentsHttpResponse {
  written_count: int32;
  deleted_count: int32;
  consistency: string;
}

model WriteMcpAssignmentsSuccess_200 {
  @statusCode statusCode: 200;
  @body body: WriteMcpAssignmentsHttpResponse;
}

union WriteMcpAssignmentsError400Body {
  IdMagic.Contract.InvalidRequestError,
}

model WriteMcpAssignmentsError400 {
  @statusCode statusCode: 400;
  @header contentType: "application/problem+json";
  @body body: WriteMcpAssignmentsError400Body;
}

union WriteMcpAssignmentsError403Body {
  IdMagic.Contract.CsrfFailedError,
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.InvalidOriginError,
  IdMagic.Contract.AccessDeniedError,
}

model WriteMcpAssignmentsError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: WriteMcpAssignmentsError403Body;
}

union WriteMcpAssignmentsError422Body {
  IdMagic.Contract.RelationTupleInvalidError,
}

model WriteMcpAssignmentsError422 {
  @statusCode statusCode: 422;
  @header contentType: "application/problem+json";
  @body body: WriteMcpAssignmentsError422Body;
}

@doc("管理者が接続先への利用割当の追加と取消を一つのトランザクションで確定する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["interactive_session"])
@TypeSpec.OpenAPI.operationId("WriteMcpAssignments")
@route("/api/admin/v1/mcp-assignments")
@post
op WriteMcpAssignments(
  @body body: IdMagic.Contract.McpAssignmentWriteRequest
): WriteMcpAssignmentsSuccess_200 | WriteMcpAssignmentsError400 | IdMagic.Contract.AuthenticationRequiredResponse | WriteMcpAssignmentsError403 | WriteMcpAssignmentsError422;

model CheckMcpAssignmentHttpResponse {
  result: IdMagic.Contract.McpAssignmentCheckResult;
}

model CheckMcpAssignmentSuccess_200 {
  @statusCode statusCode: 200;
  @body body: CheckMcpAssignmentHttpResponse;
}

union CheckMcpAssignmentError400Body {
  IdMagic.Contract.InvalidRequestError,
}

model CheckMcpAssignmentError400 {
  @statusCode statusCode: 400;
  @header contentType: "application/problem+json";
  @body body: CheckMcpAssignmentError400Body;
}

union CheckMcpAssignmentError403Body {
  IdMagic.Contract.CsrfFailedError,
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.InvalidOriginError,
  IdMagic.Contract.AccessDeniedError,
}

model CheckMcpAssignmentError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: CheckMcpAssignmentError403Body;
}

@doc("接続先、主体、Agent の代行と利用段階を指定して、現在の割当がその段階を許すか確認する。許可と拒否はどちらも 200 で返す。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["interactive_session"])
@TypeSpec.OpenAPI.operationId("CheckMcpAssignment")
@route("/api/admin/v1/mcp-assignments/check")
@post
op CheckMcpAssignment(
  @body body: IdMagic.Contract.McpAssignmentCheckRequest
): CheckMcpAssignmentSuccess_200 | CheckMcpAssignmentError400 | IdMagic.Contract.AuthenticationRequiredResponse | CheckMcpAssignmentError403;
}

}
