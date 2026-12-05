import "@typespec/http";
import "@typespec/openapi";

namespace IdMagic.Audit.Operations {
model AuditExportAccepted { @statusCode statusCode: 202; @body body: IdMagic.Contract.AuditExport; }
model AuditExportOK { @statusCode statusCode: 200; @body body: IdMagic.Contract.AuditExport; }
model AuditExportsOK { @statusCode statusCode: 200; @body body: { exports: IdMagic.Contract.AuditExport[] }; }
model AuditExportFileOK { @statusCode statusCode: 200; @body body: IdMagic.Contract.AdminAuditEventListResponse; }
model AuditExportMissing { @statusCode statusCode: 404; @header contentType: "application/problem+json"; @body body: IdMagic.Contract.AuditExportNotFoundError; }
model AuditExportConflict { @statusCode statusCode: 409; @header contentType: "application/problem+json"; @body body: IdMagic.Contract.AuditExportUnavailableError | IdMagic.Contract.JobNotCancelableError; }
model AuditExportQuota { @statusCode statusCode: 429; @header contentType: "application/problem+json"; @body body: IdMagic.Contract.ActiveJobQuotaExceededError; }
model AuditExportTemporarilyUnavailable { @statusCode statusCode: 503; @header contentType: "application/problem+json"; @body body: IdMagic.Contract.AuditExportTemporarilyUnavailableError; }
model AuditExportMutationForbidden { @statusCode statusCode: 403; @header contentType: "application/problem+json"; @body body: IdMagic.Contract.AccessDeniedError | IdMagic.Contract.InsufficientScopeError | IdMagic.Contract.CsrfFailedError | IdMagic.Contract.InvalidOriginError; }
model SystemAuditExportForbidden { @statusCode statusCode: 403; @header contentType: "application/problem+json"; @body body: IdMagic.Contract.InsufficientScopeError | IdMagic.Contract.AccessDeniedError | IdMagic.Contract.StepUpRequiredError; }
model SystemAuditExportMutationForbidden { @statusCode statusCode: 403; @header contentType: "application/problem+json"; @body body: IdMagic.Contract.AccessDeniedError | IdMagic.Contract.InsufficientScopeError | IdMagic.Contract.CsrfFailedError | IdMagic.Contract.InvalidOriginError | IdMagic.Contract.StepUpRequiredError; }
model AuditExportLegacyBusy { @statusCode statusCode: 429; @header contentType: "application/problem+json"; @body body: IdMagic.Contract.AuditExportBusyError; }
model AuditExportLegacyLimit { @statusCode statusCode: 422; @header contentType: "application/problem+json"; @body body: IdMagic.Contract.AuditExportLimitExceededError; }

@doc("条件を固定した監査エクスポートを bulk レーンへ投入する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["audit:read"])
@TypeSpec.OpenAPI.operationId("StartAdminAuditExport")
@route("/api/admin/v1/audit-events/exports")
@post
op StartAdminAuditExport(...IdMagic.Contract.AuditEventQuery): AuditExportAccepted | ExportAdminAuditEventsError400 | AuditExportQuota | IdMagic.Contract.AuthenticationRequiredResponse | AuditExportMutationForbidden | AuditExportTemporarilyUnavailable | IdMagic.Contract.InternalServerErrorResponse;

@doc("現在の要求者と経路の範囲に属する直近 20 件を返す。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["audit:read"])
@TypeSpec.OpenAPI.operationId("ListAdminAuditExports")
@route("/api/admin/v1/audit-events/exports")
@get
op ListAdminAuditExports(): AuditExportsOK | IdMagic.Contract.AuthenticationRequiredResponse | ExportAdminAuditEventsError403 | AuditExportTemporarilyUnavailable | IdMagic.Contract.InternalServerErrorResponse;

@doc("要求者の監査エクスポートの状態を返す。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["audit:read"])
@TypeSpec.OpenAPI.operationId("GetAdminAuditExport")
@route("/api/admin/v1/audit-events/exports/{export_id}")
@get
op GetAdminAuditExport(@path export_id: string): AuditExportOK | AuditExportMissing | IdMagic.Contract.AuthenticationRequiredResponse | ExportAdminAuditEventsError403 | AuditExportTemporarilyUnavailable | IdMagic.Contract.InternalServerErrorResponse;

@doc("要求者の未完了エクスポートを取り消す。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["audit:read"])
@TypeSpec.OpenAPI.operationId("CancelAdminAuditExport")
@route("/api/admin/v1/audit-events/exports/{export_id}/cancel")
@post
op CancelAdminAuditExport(@path export_id: string): AuditExportOK | AuditExportMissing | AuditExportConflict | IdMagic.Contract.AuthenticationRequiredResponse | AuditExportMutationForbidden | AuditExportTemporarilyUnavailable | IdMagic.Contract.InternalServerErrorResponse;

@doc("成功かつ期限内の成果物だけを attachment の JSON で返す。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["audit:read"])
@TypeSpec.OpenAPI.operationId("DownloadAdminAuditExport")
@route("/api/admin/v1/audit-events/exports/{export_id}/download")
@get
op DownloadAdminAuditExport(@path export_id: string): AuditExportFileOK | AuditExportMissing | AuditExportConflict | IdMagic.Contract.AuthenticationRequiredResponse | ExportAdminAuditEventsError403 | AuditExportTemporarilyUnavailable | IdMagic.Contract.InternalServerErrorResponse;

@doc("条件を固定した監査エクスポートを bulk レーンへ投入する。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["audit:read"])
@TypeSpec.OpenAPI.operationId("StartSystemAuditExport")
@route("/api/admin/v1/system/audit-events/exports")
@post
op StartSystemAuditExport(...IdMagic.Contract.AuditEventQuery): AuditExportAccepted | ExportAdminAuditEventsError400 | AuditExportQuota | IdMagic.Contract.StepUpAuthenticationRequiredResponse | SystemAuditExportMutationForbidden | AuditExportTemporarilyUnavailable | IdMagic.Contract.InternalServerErrorResponse;

@doc("現在の要求者と経路の範囲に属する直近 20 件を返す。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["audit:read"])
@TypeSpec.OpenAPI.operationId("ListSystemAuditExports")
@route("/api/admin/v1/system/audit-events/exports")
@get
op ListSystemAuditExports(): AuditExportsOK | IdMagic.Contract.StepUpAuthenticationRequiredResponse | SystemAuditExportForbidden | AuditExportTemporarilyUnavailable | IdMagic.Contract.InternalServerErrorResponse;

@doc("要求者の監査エクスポートの状態を返す。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["audit:read"])
@TypeSpec.OpenAPI.operationId("GetSystemAuditExport")
@route("/api/admin/v1/system/audit-events/exports/{export_id}")
@get
op GetSystemAuditExport(@path export_id: string): AuditExportOK | AuditExportMissing | IdMagic.Contract.StepUpAuthenticationRequiredResponse | SystemAuditExportForbidden | AuditExportTemporarilyUnavailable | IdMagic.Contract.InternalServerErrorResponse;

@doc("要求者の未完了エクスポートを取り消す。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["audit:read"])
@TypeSpec.OpenAPI.operationId("CancelSystemAuditExport")
@route("/api/admin/v1/system/audit-events/exports/{export_id}/cancel")
@post
op CancelSystemAuditExport(@path export_id: string): AuditExportOK | AuditExportMissing | AuditExportConflict | IdMagic.Contract.StepUpAuthenticationRequiredResponse | SystemAuditExportMutationForbidden | AuditExportTemporarilyUnavailable | IdMagic.Contract.InternalServerErrorResponse;

@doc("成功かつ期限内の成果物だけを attachment の JSON で返す。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["audit:read"])
@TypeSpec.OpenAPI.operationId("DownloadSystemAuditExport")
@route("/api/admin/v1/system/audit-events/exports/{export_id}/download")
@get
op DownloadSystemAuditExport(@path export_id: string): AuditExportFileOK | AuditExportMissing | AuditExportConflict | IdMagic.Contract.StepUpAuthenticationRequiredResponse | SystemAuditExportForbidden | AuditExportTemporarilyUnavailable | IdMagic.Contract.InternalServerErrorResponse;
}


using TypeSpec.Http;
using TypeSpec.OpenAPI;

@tag("Audit")
namespace IdMagic.Audit {

namespace Operations {
model ListAdminAuditEventsSuccess_200 {
  ...IdMagic.Contract.PaginationHeaders;
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.AdminAuditEventListResponse;
}

union ListAdminAuditEventsError400Body {
  IdMagic.Contract.InvalidRequestError,
}

model ListAdminAuditEventsError400 {
  @statusCode statusCode: 400;
  @header contentType: "application/problem+json";
  @body body: ListAdminAuditEventsError400Body;
}

union ListAdminAuditEventsError403Body {
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.AccessDeniedError,
}

model ListAdminAuditEventsError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: ListAdminAuditEventsError403Body;
}

@doc("管理者が、自身のテナントの監査の DomainEvent を、新しい順に双方向のキーセットページングで読む。SOC とコンプライアンスの業務のためのもので、時間の範囲（`after` / `before`）、ページの大きさ（`limit`）、続きの取得（`cursor`。Link レスポンスヘッダーの `rel=\"prev\"` と `rel=\"next\"` のリンクからたどる）、`type`、`user_id`、`username`（操作した主体）による絞り込みを提供する。認証のイベント（ログインの成功と失敗、MFA、セッション、集約）も同じストアにあるので、`category`（authentication / success / fail / aggregated / user / group / client / consent / token / tenant / key）でセキュリティまたは運用の調査のための検索を絞り込める。さらに、`q` は生のテキストに部分一致し、`filter` はレジストリのフィールドと演算子の許可リストに対する構造化された式を受け付ける。`filter` に使えるのは AuditEventSearchAttribute のレジストリが許可するフィールドだけで、任意の SQL や JSONPath は拒否する。`user_id` と `filter` の `actor.id` は操作した主体を指し、`username` は検索時に操作した主体のログイン名をユーザー ID へ解決する。ハッシュ化はせず、該当するユーザーが存在しなければ何にも一致しない。`filter` の `actor.username` は認証の失敗に限った平文の一致で、存在しなかったアカウント名も追跡できるようにする。`filter` の `target.id` は別の概念で、管理操作の対象のユーザーを指す（AuditActorVsTarget）。範囲は経路が決める呼び出し元自身のテナントであり、検索は tenant_id の入力も範囲を広げる入力もとらないので、閉じ込めは構造的である。ここでは制御面の資格情報でもこれは解除されず、テナントを横断する検索は ListSystemAuditEvents だけである。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["audit:read"])
@TypeSpec.OpenAPI.operationId("ListAdminAuditEvents")
@route("/api/admin/v1/audit-events")
@get
op ListAdminAuditEvents(
  ...IdMagic.Contract.AuditEventQuery
): ListAdminAuditEventsSuccess_200 | ListAdminAuditEventsError400 | IdMagic.Contract.AuthenticationRequiredResponse | ListAdminAuditEventsError403 | IdMagic.Contract.InternalServerErrorResponse;

model ExportAdminAuditEventsSuccess_200 {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.AdminAuditEventListResponse;
}

union ExportAdminAuditEventsError400Body {
  IdMagic.Contract.InvalidRequestError,
}

model ExportAdminAuditEventsError400 {
  @statusCode statusCode: 400;
  @header contentType: "application/problem+json";
  @body body: ExportAdminAuditEventsError400Body;
}

union ExportAdminAuditEventsError403Body {
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.AccessDeniedError,
}

model ExportAdminAuditEventsError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: ExportAdminAuditEventsError403Body;
}

@doc("管理者が、自身のテナントの監査イベントを、認証のイベントも含めて、時間の範囲と絞り込み条件でエクスポートする。SIEM へのストリーミングは別の work item が扱い、このインターフェースは一回のダウンロードを返す。絞り込み条件は ListAdminAuditEvents と同じ AuditEventQuery（q / filter / category / type / 時間の範囲）で、`filter` に使えるのはレジストリの許可リストにあるフィールドだけである。範囲は ListAdminAuditEvents とまったく同じで、制御面の資格情報であっても、経路が決める呼び出し元自身のテナントである。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["audit:read"])
@TypeSpec.OpenAPI.operationId("ExportAdminAuditEvents")
#deprecated "StartAdminAuditExport と成果物のダウンロードへ移行する。"
@TypeSpec.OpenAPI.extension("x-deprecated-since", "2026-10-25")
@TypeSpec.OpenAPI.extension("x-sunset-at", "2027-10-25")
@route("/api/admin/v1/audit-events/export")
@get
op ExportAdminAuditEvents(
  ...IdMagic.Contract.AuditEventQuery
): ExportAdminAuditEventsSuccess_200 | ExportAdminAuditEventsError400 | IdMagic.Contract.AuthenticationRequiredResponse | ExportAdminAuditEventsError403 | AuditExportLegacyBusy | AuditExportLegacyLimit | IdMagic.Contract.InternalServerErrorResponse;

model GetAdminAuditEventSearchOptionsSuccess_200 {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.AuditEventSearchOptionsResponse;
}

union GetAdminAuditEventSearchOptionsError403Body {
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.AccessDeniedError,
}

model GetAdminAuditEventSearchOptionsError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: GetAdminAuditEventSearchOptionsError403Body;
}

@doc("管理者が、監査の検索フォームの `event.type` と `outcome` のフィールドを選択肢の一覧にするための値を読む。値は AuditSearchRegistry や auditEventCategoryTypes と同じ Go の唯一の情報源から得るので、UI に直接書いた許可リストがサーバーの受け付けるものと食い違うことはない。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["audit:read"])
@TypeSpec.OpenAPI.operationId("GetAdminAuditEventSearchOptions")
@route("/api/admin/v1/audit-events/search-options")
@get
op GetAdminAuditEventSearchOptions(

): GetAdminAuditEventSearchOptionsSuccess_200 | IdMagic.Contract.AuthenticationRequiredResponse | GetAdminAuditEventSearchOptionsError403;

model GetAdminAuditEventSuccess_200 {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.AdminAuditEventResponse;
}

union GetAdminAuditEventError403Body {
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.AccessDeniedError,
}

model GetAdminAuditEventError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: GetAdminAuditEventError403Body;
}

union GetAdminAuditEventError404Body {
  IdMagic.Contract.AuditEventNotFoundError,
}

model GetAdminAuditEventError404 {
  @statusCode statusCode: 404;
  @header contentType: "application/problem+json";
  @body body: GetAdminAuditEventError404Body;
}

@doc("管理者が、自身のテナントの監査イベントを id で一つ読む。他のテナントのイベントは存在しないものとして扱うので、id だけでは呼び出し元が見られないテナントについて何も明かさず、制御面の資格情報でもそれは変わらない。他のテナントに届く読み取りは GetSystemAuditEvent だけである。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["audit:read"])
@TypeSpec.OpenAPI.operationId("GetAdminAuditEvent")
@route("/api/admin/v1/audit-events/{id}")
@get
op GetAdminAuditEvent(
  @path id: string
): GetAdminAuditEventSuccess_200 | IdMagic.Contract.AuthenticationRequiredResponse | GetAdminAuditEventError403 | GetAdminAuditEventError404 | IdMagic.Contract.InternalServerErrorResponse;

model ListSystemAuditEventsSuccess_200 {
  ...IdMagic.Contract.PaginationHeaders;
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.AdminAuditEventListResponse;
}

union ListSystemAuditEventsError400Body {
  IdMagic.Contract.InvalidRequestError,
}

model ListSystemAuditEventsError400 {
  @statusCode statusCode: 400;
  @header contentType: "application/problem+json";
  @body body: ListSystemAuditEventsError400Body;
}

union ListSystemAuditEventsError403Body {
  IdMagic.Contract.StepUpRequiredError,
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.AccessDeniedError,
}

model ListSystemAuditEventsError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: ListSystemAuditEventsError403Body;
}

@doc("制御面の運用者が、すべてのテナントの監査の DomainEvent を、ListAdminAuditEvents と同じ双方向のキーセットページング、時間の範囲、ページの大きさ、絞り込みの文法で、新しい順に検索する。範囲は入力ではなく経路が決めるすべてのテナントなので、テナント向けの経路にパラメーターを足してテナント横断の検索に至ることはない。呼び出し元は、制御面テナントに所属し、有効ロールに `system_admin` を含み、制御面テナントの経路から呼び出す有効なユーザーでなければならない。そうした呼び出し元に自身の `admin` ロールは不要で、三つの条件のどれかを満たさない呼び出し元は、イベントを読む前に AccessDeniedError で拒否する。範囲はカーソルが結び付く対象の一部なので、ListAdminAuditEvents が発行したカーソルは、ここでは続きとして扱わず拒否する。検索フォームの選択肢の一覧は GetAdminAuditEventSearchOptions から得る。これはどのテナントの記録でもなく語彙を返す（REQ-AUDIT-007）。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["audit:read"])
@TypeSpec.OpenAPI.operationId("ListSystemAuditEvents")
@route("/api/admin/v1/system/audit-events")
@get
op ListSystemAuditEvents(
  ...IdMagic.Contract.AuditEventQuery
): ListSystemAuditEventsSuccess_200 | ListSystemAuditEventsError400 | IdMagic.Contract.StepUpAuthenticationRequiredResponse | ListSystemAuditEventsError403 | IdMagic.Contract.InternalServerErrorResponse;

model ExportSystemAuditEventsSuccess_200 {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.AdminAuditEventListResponse;
}

union ExportSystemAuditEventsError400Body {
  IdMagic.Contract.InvalidRequestError,
}

model ExportSystemAuditEventsError400 {
  @statusCode statusCode: 400;
  @header contentType: "application/problem+json";
  @body body: ExportSystemAuditEventsError400Body;
}

union ExportSystemAuditEventsError403Body {
  IdMagic.Contract.StepUpRequiredError,
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.AccessDeniedError,
}

model ExportSystemAuditEventsError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: ExportSystemAuditEventsError403Body;
}

@doc("制御面の運用者が、ListSystemAuditEvents と同じ時間の範囲と絞り込み条件で、すべてのテナントの監査イベントをエクスポートする。検索で見つけたものが、そのままダウンロードの内容になる。SIEM へのストリーミングは別の work item が扱い、このインターフェースは一回のダウンロードを返す。呼び出し元は、ListSystemAuditEvents が定める制御面の三つの条件を満たさなければならない（REQ-AUDIT-007）。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["audit:read"])
@TypeSpec.OpenAPI.operationId("ExportSystemAuditEvents")
#deprecated "StartSystemAuditExport と成果物のダウンロードへ移行する。"
@TypeSpec.OpenAPI.extension("x-deprecated-since", "2026-10-25")
@TypeSpec.OpenAPI.extension("x-sunset-at", "2027-10-25")
@route("/api/admin/v1/system/audit-events/export")
@get
op ExportSystemAuditEvents(
  ...IdMagic.Contract.AuditEventQuery
): ExportSystemAuditEventsSuccess_200 | ExportSystemAuditEventsError400 | IdMagic.Contract.StepUpAuthenticationRequiredResponse | ExportSystemAuditEventsError403 | AuditExportLegacyBusy | AuditExportLegacyLimit | IdMagic.Contract.InternalServerErrorResponse;

model GetSystemAuditEventSuccess_200 {
  @statusCode statusCode: 200;
  @body body: IdMagic.Contract.AdminAuditEventResponse;
}

union GetSystemAuditEventError403Body {
  IdMagic.Contract.StepUpRequiredError,
  IdMagic.Contract.InsufficientScopeError,
  IdMagic.Contract.AccessDeniedError,
}

model GetSystemAuditEventError403 {
  @statusCode statusCode: 403;
  @header contentType: "application/problem+json";
  @body body: GetSystemAuditEventError403Body;
}

union GetSystemAuditEventError404Body {
  IdMagic.Contract.AuditEventNotFoundError,
}

model GetSystemAuditEventError404 {
  @statusCode statusCode: 404;
  @header contentType: "application/problem+json";
  @body body: GetSystemAuditEventError404Body;
}

@doc("制御面の運用者が、任意のテナントの監査イベントを id で一つ読む。呼び出し元は、ListSystemAuditEvents が定める制御面の三つの条件を満たさなければならない。一つでも満たさない呼び出し元には、イベントが存在するかを伝えず、AccessDeniedError で拒否する（REQ-AUDIT-007）。")
@TypeSpec.OpenAPI.extension("x-api-token-scopes", #["audit:read"])
@TypeSpec.OpenAPI.operationId("GetSystemAuditEvent")
@route("/api/admin/v1/system/audit-events/{id}")
@get
op GetSystemAuditEvent(
  @path id: string
): GetSystemAuditEventSuccess_200 | IdMagic.Contract.StepUpAuthenticationRequiredResponse | GetSystemAuditEventError403 | GetSystemAuditEventError404 | IdMagic.Contract.InternalServerErrorResponse;
}

}
