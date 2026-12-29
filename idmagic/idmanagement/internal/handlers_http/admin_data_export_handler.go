// admin_data_export_handler.go: admin CSV data export endpoints.
// Export is exposed per resource type — /users/exports,
// /groups/exports, and /groups/{group_id}/members/exports — mirroring how
// Entra / Okta / Google surface CSV export (and symmetric with the per-type
// /users/imports). The internal job pipeline, CSV generation, storage, and
// download are shared (idmanagement/usecases), so these handlers are thin
// per-type wrappers that fix the target (and, for members, the group) and
// delegate. The cross-type "all exports / all jobs" listing is the jobs admin console.
package handlers_http

import (
	"errors"
	"time"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/group/usecases"
	idmusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/usecases"
	userusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/user/usecases"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	"github.com/labstack/echo/v5"
)

func exportUsecaseDeps(d Deps) idmusecases.DataExportDeps {
	exporter := userusecases.UserCSVExporter{
		Deps: userusecases.UserCSVExportDeps{
			UserRepo: d.UserRepo, SchemaReader: userusecases.TenantUserCSVSchemaReader{Repository: d.AttrSchemaRepo}, Artifacts: d.CSVArtifacts,
		},
		Policy: idmdomain.DefaultCSVTransferPolicy(),
	}
	membershipExporter := groupusecases.GroupMembershipCSVExporter{
		Deps: groupusecases.GroupMembershipCSVExportDeps{
			GroupRepo: d.GroupRepo, UserRepo: d.UserRepo, Artifacts: d.CSVArtifacts,
		},
		Policy: idmdomain.DefaultCSVTransferPolicy(),
	}
	return idmusecases.DataExportDeps{
		UserRepo: d.UserRepo, GroupRepo: d.GroupRepo, JobRepo: d.JobRepo,
		UserCSVExporter: exporter, GroupMembershipCSVExporter: membershipExporter, CSVArtifacts: d.CSVArtifacts,
		GroupCSVExporter: groupusecases.GroupCSVExporter{
			Deps: groupusecases.GroupCSVExportDeps{
				GroupRepo: d.GroupRepo, SchemaReader: groupusecases.TenantGroupCSVSchemaReader{Repository: d.GroupAttrSchemaRepo}, Artifacts: d.CSVArtifacts,
			},
			Policy: idmdomain.DefaultCSVTransferPolicy(),
		},
		Emit: d.LegacyEmit(), Enqueuer: d.JobEnqueuer, JobCanceler: d.JobCanceler,
	}
}

// scopeFor builds the read/download/cancel scope for target from the route. For
// group_membership the group is taken from the :group_id path parameter.
func scopeFor(c *echo.Context, target idmdomain.DataExportTargetKind) idmusecases.ExportScope {
	scope := idmusecases.ExportScope{Target: target}
	if target == idmdomain.ExportTargetGroupMembership {
		scope.GroupID = c.Param("group_id")
	}
	return scope
}

type dataExportResponse struct {
	ID               string   `json:"id"`
	Status           string   `json:"status"`
	Target           string   `json:"target"`
	Format           string   `json:"format"`
	RequestedColumns []string `json:"requested_columns"`
	Filename         string   `json:"filename,omitempty"`
	TotalRows        *int     `json:"total_rows,omitempty"`
	ByteSize         *int     `json:"byte_size,omitempty"`
	ErrorCode        string   `json:"error_code,omitempty"`
	RequestedBy      string   `json:"requested_by"`
	CreatedAt        string   `json:"created_at"`
	CompletedAt      string   `json:"completed_at,omitempty"`
	ExpiresAt        string   `json:"expires_at,omitempty"`
	Downloadable     bool     `json:"downloadable"`
}

func toDataExportResponse(v *idmusecases.DataExportView) dataExportResponse {
	resp := dataExportResponse{
		ID:               v.ID,
		Status:           string(v.Status),
		Target:           v.Target,
		Format:           v.Format,
		RequestedColumns: v.RequestedColumns,
		Filename:         v.Filename,
		TotalRows:        v.TotalRows,
		ByteSize:         v.ByteSize,
		ErrorCode:        v.ErrorCode,
		RequestedBy:      v.RequestedBy,
		CreatedAt:        v.CreatedAt.UTC().Format(time.RFC3339),
		Downloadable:     v.Downloadable,
	}
	if v.CompletedAt != nil {
		resp.CompletedAt = v.CompletedAt.UTC().Format(time.RFC3339)
	}
	if v.ExpiresAt != nil {
		resp.ExpiresAt = v.ExpiresAt.UTC().Format(time.RFC3339)
	}
	return resp
}

type startDataExportRequest struct {
	// Format は出力の形式で、省略は CSV である。CSV のほかの形式は受け付けない。
	Format  string            `json:"format,omitempty"`
	Columns []string          `json:"columns"`
	Filter  map[string]string `json:"filter,omitempty"`
}

// handleStartExport is the shared body of the per-type start handlers. For
// group_membership the group is fixed from the path (the request body's filter
// cannot widen the scope).
func handleStartExport(d Deps, c *echo.Context, target idmdomain.DataExportTargetKind, r startExportResponses) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	return support.WithIdempotency(c, d.Deps, actor.ID, func(c *echo.Context) error {
		if d.JobRepo == nil {
			return r.Status503(c, problemJobsUnavailable)
		}
		var in startDataExportRequest
		if err := support.DecodeJSON(c.Request(), &in); err != nil {
			return r.Status400(c, contract.Problem("invalid_request", "The export request is invalid."))
		}
		if in.Format != "" && in.Format != "csv" {
			return r.Status400(c, contract.Problem("invalid_request", "The export format must be csv."))
		}
		filter := in.Filter
		if target == idmdomain.ExportTargetGroupMembership {
			filter = map[string]string{"group_id": c.Param("group_id")}
		}
		view, err := idmusecases.StartDataExport(c.Request().Context(), exportUsecaseDeps(d), actor.ID, string(target), in.Columns, filter, clock.Now())
		switch {
		case errors.Is(err, idmdomain.ErrInvalidExportColumns):
			return r.Status422(c, contract.Problem("invalid_columns", "The selected columns are not allowed for this target."))
		case errors.Is(err, idmusecases.ErrInvalidExportFilter):
			return r.Status422(c, contract.Problem("invalid_filter", "The export filter is not allowed."))
		case activeJobQuotaExceeded(err):
			return r.Status429(c, contract.Problem("active_job_quota_exceeded", "The active job quota has been exceeded."))
		case err != nil:
			// ほかの資源のクォータは、共通のエラーハンドラーが 422 quota_exceeded と指標の記録にする。
			return err
		}
		return r.Status202(c, contract.JSON(toDataExportResponse(view)))
	})
}

func handleListExports(d Deps, c *echo.Context, target idmdomain.DataExportTargetKind, r listExportResponses) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	if d.JobRepo == nil {
		return r.Status503(c, problemJobsUnavailable)
	}
	views, err := idmusecases.ListDataExports(c.Request().Context(), exportUsecaseDeps(d), scopeFor(c, target))
	if err != nil {
		return err
	}
	out := make([]dataExportResponse, len(views))
	for i, v := range views {
		out[i] = toDataExportResponse(v)
	}
	return r.Status200(c, contract.JSON(map[string]any{"exports": out}))
}

func handleGetExport(d Deps, c *echo.Context, target idmdomain.DataExportTargetKind, r getExportResponses) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	if d.JobRepo == nil {
		return r.Status503(c, problemJobsUnavailable)
	}
	view, err := idmusecases.GetDataExport(c.Request().Context(), exportUsecaseDeps(d), scopeFor(c, target), c.Param("export_id"))
	switch {
	case errors.Is(err, idmusecases.ErrExportNotFound):
		return r.Status404(c, problemDataExportNotFound)
	case err != nil:
		return err
	}
	return r.Status200(c, contract.JSON(toDataExportResponse(view)))
}

func handleDownloadExport(d Deps, c *echo.Context, target idmdomain.DataExportTargetKind, r exportConflicts) error {
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	if d.JobRepo == nil {
		return r.Status503(c, problemJobsUnavailable)
	}
	file, err := idmusecases.DownloadDataExport(c.Request().Context(), exportUsecaseDeps(d), scopeFor(c, target), actor.ID, c.Param("export_id"))
	switch {
	case errors.Is(err, idmusecases.ErrExportNotFound):
		return r.Status404(c, problemDataExportNotFound)
	case errors.Is(err, idmusecases.ErrExportNotDownloadable):
		return r.Status409(c, contract.Problem("data_export_not_downloadable", "The export is not available for download."))
	case err != nil:
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	c.Response().Header().Set(echo.HeaderContentDisposition, "attachment; filename=\""+file.Filename+"\"")
	if file.Reader != nil {
		defer func() { _ = file.Reader.Close() }()
		return r.Status200(c, contract.Stream(file.ContentType, file.Reader))
	}
	return r.Status200(c, contract.Blob(file.ContentType, file.Content))
}

func handleCancelExport(d Deps, c *echo.Context, target idmdomain.DataExportTargetKind, r exportConflicts) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	if d.JobRepo == nil {
		return r.Status503(c, problemJobsUnavailable)
	}
	view, err := idmusecases.CancelDataExport(c.Request().Context(), exportUsecaseDeps(d), scopeFor(c, target), actor.ID, c.Param("export_id"))
	switch {
	case errors.Is(err, idmusecases.ErrExportNotFound):
		return r.Status404(c, problemDataExportNotFound)
	case errors.Is(err, jobsports.ErrJobAlreadyTerminal):
		return r.Status409(c, contract.Problem("data_export_not_cancelable", "The export has already finished."))
	case err != nil:
		return err
	}
	return r.Status200(c, contract.JSON(toDataExportResponse(view)))
}

// Per-type user export handlers.
func HandleStartUserExport(d Deps, c *echo.Context) error {
	return handleStartExport(d, c, idmdomain.ExportTargetUser, contract.StartUserCsvExport{})
}

func HandleListUserExports(d Deps, c *echo.Context) error {
	return handleListExports(d, c, idmdomain.ExportTargetUser, contract.ListUserExports{})
}

func HandleGetUserExport(d Deps, c *echo.Context) error {
	return handleGetExport(d, c, idmdomain.ExportTargetUser, contract.GetUserExport{})
}

func HandleDownloadUserExportFile(d Deps, c *echo.Context) error {
	return handleDownloadExport(d, c, idmdomain.ExportTargetUser, contract.DownloadUserExportFile{})
}

func HandleCancelUserExport(d Deps, c *echo.Context) error {
	return handleCancelExport(d, c, idmdomain.ExportTargetUser, contract.CancelUserExport{})
}

// Per-type group export handlers.
func HandleStartGroupExport(d Deps, c *echo.Context) error {
	return handleStartExport(d, c, idmdomain.ExportTargetGroup, contract.StartGroupCsvExport{})
}

func HandleListGroupExports(d Deps, c *echo.Context) error {
	return handleListExports(d, c, idmdomain.ExportTargetGroup, contract.ListGroupExports{})
}

func HandleGetGroupExport(d Deps, c *echo.Context) error {
	return handleGetExport(d, c, idmdomain.ExportTargetGroup, contract.GetGroupExport{})
}

func HandleDownloadGroupExportFile(d Deps, c *echo.Context) error {
	return handleDownloadExport(d, c, idmdomain.ExportTargetGroup, contract.DownloadGroupExportFile{})
}

func HandleCancelGroupExport(d Deps, c *echo.Context) error {
	return handleCancelExport(d, c, idmdomain.ExportTargetGroup, contract.CancelGroupExport{})
}

// Per-group member export handlers (nested under a specific group).
func HandleStartGroupMemberExport(d Deps, c *echo.Context) error {
	return handleStartExport(d, c, idmdomain.ExportTargetGroupMembership, contract.StartGroupMemberCsvExport{})
}

func HandleListGroupMemberExports(d Deps, c *echo.Context) error {
	return handleListExports(d, c, idmdomain.ExportTargetGroupMembership, contract.ListGroupMemberExports{})
}

func HandleGetGroupMemberExport(d Deps, c *echo.Context) error {
	return handleGetExport(d, c, idmdomain.ExportTargetGroupMembership, contract.GetGroupMemberExport{})
}

func HandleDownloadGroupMemberExportFile(d Deps, c *echo.Context) error {
	return handleDownloadExport(d, c, idmdomain.ExportTargetGroupMembership, contract.DownloadGroupMemberExportFile{})
}

func HandleCancelGroupMemberExport(d Deps, c *echo.Context) error {
	return handleCancelExport(d, c, idmdomain.ExportTargetGroupMembership, contract.CancelGroupMemberExport{})
}

var (
	problemDataExportNotFound = contract.Problem("data_export_not_found", "The export does not exist.")
	problemJobsUnavailable    = contract.Problem("jobs_unavailable", "The job service is unavailable.")
)

// 対象ごとの操作（ユーザー、グループ、グループのメンバー）は同じ本体を共有する。
// 本体は操作の型を次のインターフェースで受け取り、どの対象の操作も同じ応答を宣言していることを
// コンパイラーに確かめさせる。

// listExportResponses は、エクスポートを一覧する操作の型が満たす。
type listExportResponses interface {
	Status200(c *echo.Context, body contract.Body) error
	Status503(c *echo.Context, body contract.Body) error
}

// getExportResponses は、エクスポートを指定する操作の型が満たす。
type getExportResponses interface {
	listExportResponses
	Status404(c *echo.Context, body contract.Body) error
}

// exportConflicts は、エクスポートの状態によって拒否する操作（ダウンロードと取り消し）の型が満たす。
type exportConflicts interface {
	getExportResponses
	Status409(c *echo.Context, body contract.Body) error
}

// startExportResponses は、エクスポートを開始する操作の型が満たす。
type startExportResponses interface {
	Status202(c *echo.Context, body contract.Body) error
	Status400(c *echo.Context, body contract.Body) error
	Status422(c *echo.Context, body contract.Body) error
	Status429(c *echo.Context, body contract.Body) error
	Status503(c *echo.Context, body contract.Body) error
}

// activeJobQuotaExceeded は、実行中のジョブ数の上限による拒否かを判定する。
// 実行中ジョブ数の上限とテナント資源クォータは別の概念である。前者は待てば通る
// 一時的な状態 (RFC 6585 の 429)、後者は解析できた内容の業務規則違反 (422) で、
// 再試行すべきかの判断が逆になる。code を共有すると、その判断が code だけでは
// できない。資源で分け、上限に固有の code を与える。
func activeJobQuotaExceeded(err error) bool {
	qErr, ok := errors.AsType[*tenancydomain.QuotaExceededError](err)
	return ok && qErr.Resource == tenancydomain.ResourceActiveJobs
}
