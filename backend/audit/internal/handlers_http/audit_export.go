package handlers_http

import (
	"errors"
	"strconv"

	auditusecases "github.com/ambi/idmagic/backend/audit/internal/usecases"
	auditports "github.com/ambi/idmagic/backend/audit/ports"
	jobsports "github.com/ambi/idmagic/backend/jobs/ports"
	contract "github.com/ambi/idmagic/backend/shared/http/contract_http"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	"github.com/labstack/echo/v5"
)

// 監査イベントのエクスポートは、テナントの管理者の操作と、制御面の操作（system）が同じ本体を共有する。
// 入口の前提判定だけが異なるので、操作ごとの関数が前提判定を済ませてから、操作の型を本体へ渡す。
// 本体はその型を次のインターフェースで受け取り、両方の操作が同じ応答を宣言していることを
// コンパイラーに確かめさせる。

// exportUnavailable は、エクスポートの基盤がないときの 503 を宣言した操作の型が満たす。
type exportUnavailable interface {
	Status503(c *echo.Context, body contract.Body) error
}

// listExportResponses は、エクスポートを一覧する操作の型が満たす。
type listExportResponses interface {
	exportUnavailable
	Status200(c *echo.Context, body contract.Body) error
}

// getExportResponses は、エクスポートを指定する操作の型が満たす。
type getExportResponses interface {
	listExportResponses
	Status404(c *echo.Context, body contract.Body) error
}

// exportConflicts は、エクスポートの状態によって拒否する操作（取り消しとダウンロード）の型が満たす。
type exportConflicts interface {
	getExportResponses
	Status409(c *echo.Context, body contract.Body) error
}

// startExportResponses は、エクスポートを開始する操作の型が満たす。
type startExportResponses interface {
	exportUnavailable
	Status202(c *echo.Context, body contract.Body) error
	Status400(c *echo.Context, body contract.Body) error
	Status429(c *echo.Context, body contract.Body) error
}

var (
	problemExportUnavailable   = contract.Problem("temporarily_unavailable", "Audit export is unavailable.")
	problemAuditExportNotFound = contract.Problem("audit_export_not_found", "The audit export does not exist.")
)

// adminExportActor は、テナントの管理者によるエクスポートの操作の前提を確かめる。
// actor が nil のときは、拒否を書いたか、エラーを返している。
func (d Deps) adminExportActor(c *echo.Context, r exportUnavailable) (*support.Principal, auditusecases.ExportScope, error) {
	actor, err := d.RequireAdministrator(c)
	if err != nil {
		return nil, auditusecases.ExportScope{}, d.WriteAdminAccessError(c, err)
	}
	return d.exportScope(c, actor, false, r)
}

// systemExportActor は、制御面のエクスポートの操作の前提を確かめる。
func (d Deps) systemExportActor(c *echo.Context, r exportUnavailable) (*support.Principal, auditusecases.ExportScope, error) {
	actor, err := d.RequireControlPlaneUser(c)
	if err != nil {
		return nil, auditusecases.ExportScope{}, d.WriteControlPlaneAccessError(c, err)
	}
	return d.exportScope(c, actor, true, r)
}

func (d Deps) exportScope(c *echo.Context, actor *support.Principal, system bool, r exportUnavailable) (*support.Principal, auditusecases.ExportScope, error) {
	if d.Exports.Jobs == nil || d.Exports.Artifacts == nil {
		return nil, auditusecases.ExportScope{}, r.Status503(c, problemExportUnavailable)
	}
	return actor, auditusecases.ExportScope{TenantID: actor.TenantID, RequestedBy: actor.ID, System: system}, nil
}

func (d Deps) startExport(c *echo.Context, actor *support.Principal, scope auditusecases.ExportScope, r startExportResponses) error {
	auditRange := tenantAuditScope(actor.TenantID)
	if scope.System {
		auditRange = systemAuditScope()
	}
	query, noMatch, err := d.parseAuditEventQuery(c, actor, auditRange)
	if err != nil {
		return r.Status400(c, contract.Problem("invalid_request", err.Error()))
	}
	// 横断のレコード範囲と、ジョブと成果物の所属先を分ける。
	query.TenantID = scope.TenantID
	view, err := auditusecases.StartExport(c.Request().Context(), d.Exports, auditports.ExportParams{Query: query, NoMatch: noMatch, RequestedBy: actor.ID, Format: "json", Policy: d.ExportPolicy})
	if _, exceeded := errors.AsType[*tenancydomain.QuotaExceededError](err); exceeded {
		return r.Status429(c, contract.Problem("active_job_quota_exceeded", "The active job quota has been reached."))
	}
	if err != nil {
		return err
	}
	return r.Status202(c, contract.JSON(toExportResponse(view)))
}

func (d Deps) listExports(c *echo.Context, scope auditusecases.ExportScope, r listExportResponses) error {
	views, err := auditusecases.ListExports(c.Request().Context(), d.Exports, scope)
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]any{"exports": toExportResponses(views)}))
}

func (d Deps) getExport(c *echo.Context, scope auditusecases.ExportScope, r getExportResponses) error {
	view, err := auditusecases.GetExport(c.Request().Context(), d.Exports, scope, c.Param("export_id"))
	switch {
	case errors.Is(err, auditusecases.ErrExportNotFound):
		return r.Status404(c, problemAuditExportNotFound)
	case err != nil:
		return err
	}
	return r.Status200(c, contract.JSON(toExportResponse(view)))
}

func (d Deps) cancelExport(c *echo.Context, scope auditusecases.ExportScope, r exportConflicts) error {
	view, err := auditusecases.CancelExport(c.Request().Context(), d.Exports, scope, c.Param("export_id"))
	switch {
	case errors.Is(err, auditusecases.ErrExportNotFound):
		return r.Status404(c, problemAuditExportNotFound)
	case errors.Is(err, jobsports.ErrJobAlreadyTerminal):
		return r.Status409(c, contract.Problem("job_not_cancelable", "The audit export is already terminal."))
	case err != nil:
		return err
	}
	return r.Status200(c, contract.JSON(toExportResponse(view)))
}

func (d Deps) downloadExport(c *echo.Context, scope auditusecases.ExportScope, r exportConflicts) error {
	reader, artifact, err := auditusecases.DownloadExport(c.Request().Context(), d.Exports, scope, c.Param("export_id"))
	switch {
	case errors.Is(err, auditusecases.ErrExportNotFound):
		return r.Status404(c, problemAuditExportNotFound)
	case errors.Is(err, auditusecases.ErrExportUnavailable):
		return r.Status409(c, contract.Problem("audit_export_unavailable", "The audit export is not downloadable."))
	case err != nil:
		return err
	}
	defer reader.Close() //nolint:errcheck // 読出しの失敗は Stream が返す。
	c.Response().Header().Set("Cache-Control", "no-store")
	c.Response().Header().Set("Content-Disposition", `attachment; filename="audit_events.json"`)
	c.Response().Header().Set("Content-Length", strconv.FormatInt(artifact.ByteSize, 10))
	return r.Status200(c, contract.Stream("application/json", reader))
}

func (d Deps) startAdminExport(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.StartAdminAuditExport{}
	actor, scope, err := d.adminExportActor(c, r)
	if err != nil || actor == nil {
		return err
	}
	return d.startExport(c, actor, scope, r)
}

func (d Deps) startSystemExport(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.StartSystemAuditExport{}
	actor, scope, err := d.systemExportActor(c, r)
	if err != nil || actor == nil {
		return err
	}
	return d.startExport(c, actor, scope, r)
}

func (d Deps) listAdminExports(c *echo.Context) error {
	r := contract.ListAdminAuditExports{}
	actor, scope, err := d.adminExportActor(c, r)
	if err != nil || actor == nil {
		return err
	}
	return d.listExports(c, scope, r)
}

func (d Deps) listSystemExports(c *echo.Context) error {
	r := contract.ListSystemAuditExports{}
	actor, scope, err := d.systemExportActor(c, r)
	if err != nil || actor == nil {
		return err
	}
	return d.listExports(c, scope, r)
}

func (d Deps) getAdminExport(c *echo.Context) error {
	r := contract.GetAdminAuditExport{}
	actor, scope, err := d.adminExportActor(c, r)
	if err != nil || actor == nil {
		return err
	}
	return d.getExport(c, scope, r)
}

func (d Deps) getSystemExport(c *echo.Context) error {
	r := contract.GetSystemAuditExport{}
	actor, scope, err := d.systemExportActor(c, r)
	if err != nil || actor == nil {
		return err
	}
	return d.getExport(c, scope, r)
}

func (d Deps) cancelAdminExport(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.CancelAdminAuditExport{}
	actor, scope, err := d.adminExportActor(c, r)
	if err != nil || actor == nil {
		return err
	}
	return d.cancelExport(c, scope, r)
}

func (d Deps) cancelSystemExport(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.CancelSystemAuditExport{}
	actor, scope, err := d.systemExportActor(c, r)
	if err != nil || actor == nil {
		return err
	}
	return d.cancelExport(c, scope, r)
}

func (d Deps) downloadAdminExport(c *echo.Context) error {
	r := contract.DownloadAdminAuditExport{}
	actor, scope, err := d.adminExportActor(c, r)
	if err != nil || actor == nil {
		return err
	}
	return d.downloadExport(c, scope, r)
}

func (d Deps) downloadSystemExport(c *echo.Context) error {
	r := contract.DownloadSystemAuditExport{}
	actor, scope, err := d.systemExportActor(c, r)
	if err != nil || actor == nil {
		return err
	}
	return d.downloadExport(c, scope, r)
}
