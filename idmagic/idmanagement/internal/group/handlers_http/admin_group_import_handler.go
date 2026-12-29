package handlers_http

// Group CSV import の HTTP 境界。プレビューは CSV を 1 回だけ受け取り、適用は
// 成功済みプレビューの ID だけを受け取る。結果のエラー一覧は管理一覧と同じ
// 署名済みカーソル、`Link`、`Pagination-*` で返す。

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/group/usecases"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/labstack/echo/v5"
)

const groupImportErrorsQuery = "GetAdminGroupImport;errors"

func groupImportStartDeps(d Deps) groupusecases.GroupImportStartDeps {
	return groupusecases.GroupImportStartDeps{
		SchemaReader: groupusecases.TenantGroupCSVSchemaReader{Repository: d.GroupAttrSchemaRepo},
		Artifacts:    d.CSVArtifacts, Jobs: d.JobRepo, Enqueuer: d.JobEnqueuer,
		Policy: idmdomain.DefaultCSVTransferPolicy(),
	}
}

func HandleImportAdminGroups(d Deps, c *echo.Context) error {
	r := contract.ImportAdminGroups{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	return support.WithIdempotency(c, d.Deps, actor.ID, func(c *echo.Context) error {
		job, err := groupusecases.StartGroupImportPreview(c.Request().Context(), groupImportStartDeps(d), actor.ID, c.Request().Body, clock.Now())
		if body, ok := csvRejected(err); ok {
			return r.Status400(c, body)
		}
		if err != nil {
			return err
		}
		return r.Status202(c, contract.JSON(map[string]any{"id": job.ID, "status": job.Status, "mode": groupusecases.GroupImportModePreview}))
	})
}

func HandleApplyAdminGroupImport(d Deps, c *echo.Context) error {
	r := contract.ApplyAdminGroupImport{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}

	job, err := groupusecases.StartGroupImportApply(c.Request().Context(), groupImportStartDeps(d), actor.ID, c.Param("preview_job_id"), clock.Now())
	if body, ok := groupImportMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := groupImportConflict(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status202(c, contract.JSON(map[string]any{"id": job.ID, "status": job.Status, "mode": groupusecases.GroupImportModeApply}))
}

func HandleGetAdminGroupImport(d Deps, c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}

	tenantID := tenantports.TenantID(c.Request().Context())
	job, err := d.JobRepo.Get(c.Request().Context(), c.Param("job_id"))
	if errors.Is(err, jobsports.ErrJobNotFound) || job == nil || job.TenantID != tenantID ||
		(job.Kind != jobsdomain.KindGroupImportPreview && job.Kind != jobsdomain.KindGroupImportApply) {
		return support.WriteProblem(c, http.StatusNotFound, "group_import_not_found", "The import does not exist.")
	}
	if err != nil {
		return err
	}
	mode := groupusecases.GroupImportModePreview
	if job.Kind == jobsdomain.KindGroupImportApply {
		mode = groupusecases.GroupImportModeApply
	}
	var result groupusecases.GroupImportResult
	if len(job.Result) > 0 {
		if err := json.Unmarshal(job.Result, &result); err != nil {
			return err
		}
	}
	page, err := support.ParsePageRequest(c, d.PaginationCodec, tenantID, groupImportErrorsQuery+";job="+job.ID,
		groupusecases.GroupImportDefaultErrorLimit, groupusecases.GroupImportMaxErrorLimit)
	if err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", err.Error())
	}
	boundaryOrdinal, err := parseGroupImportErrorKeyset(page.AfterPrimary, page.AfterID, job.ID)
	if err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The pagination cursor is invalid.")
	}
	startOrdinal := 1
	switch {
	case page.Anchor == support.PageAnchorEnd:
		startOrdinal = max(1, result.ErrorTotal-page.Limit+1)
	case page.Direction == support.PageBackward:
		startOrdinal = max(1, boundaryOrdinal-page.Limit)
	case boundaryOrdinal > 0:
		startOrdinal = boundaryOrdinal + 1
	}
	errorsPage, err := groupusecases.ReadGroupImportErrorRange(c.Request().Context(), d.CSVArtifacts, tenantID, result, startOrdinal, page.Limit)
	if err != nil {
		return err
	}
	hasPrevious := len(errorsPage) > 0 && startOrdinal > 1
	hasNext := len(errorsPage) > 0 && startOrdinal+len(errorsPage) <= result.ErrorTotal
	metadata := support.CalculatePaginationMetadata(int64(result.ErrorTotal), page)
	support.SetPaginationHeaders(c, metadata)
	firstPrimary, firstID, lastPrimary, lastID := "", "", "", ""
	if len(errorsPage) > 0 {
		firstPrimary, firstID = strconv.Itoa(startOrdinal), job.ID
		lastPrimary, lastID = strconv.Itoa(startOrdinal+len(errorsPage)-1), job.ID
	}
	if err := support.SetPaginationLinks(c, d.PaginationCodec, d.Issuer, tenantID, groupImportErrorsQuery+";job="+job.ID, page,
		firstPrimary, firstID, lastPrimary, lastID, hasPrevious, hasNext, metadata.TotalPages); err != nil {
		return err
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{
		"id": job.ID, "status": job.Status, "mode": mode,
		"result": toGroupImportResultResponse(result), "errors": toGroupImportRowErrorResponses(errorsPage),
	})
}

func parseGroupImportErrorKeyset(primary, id, jobID string) (int, error) {
	if primary == "" && id == "" {
		return 0, nil
	}
	ordinal, err := strconv.Atoi(primary)
	if err != nil || ordinal < 1 || id != jobID {
		return 0, errors.New("invalid error ordinal cursor")
	}
	return ordinal, nil
}

// csvRejected は、CSV が転送の方針（大きさ、行数、列）に反していれば、その本文を返す。
func csvRejected(err error) (contract.Body, bool) {
	if csvErr, ok := errors.AsType[*idmdomain.CSVError](err); ok {
		return contract.Problem(string(csvErr.Code), "The CSV exceeds the configured transfer policy."), true
	}
	return contract.Body{}, false
}

// groupImportMissing は、適用するプレビューがなければ、その本文を返す。
func groupImportMissing(err error) (contract.Body, bool) {
	if errors.Is(err, groupusecases.ErrGroupImportNotFound) {
		return contract.Problem("group_import_not_found", "The preview does not exist."), true
	}
	return contract.Body{}, false
}

// groupImportConflict は、プレビューが成功していないか、プレビューの内容が改ざんされていれば、その本文を返す。
func groupImportConflict(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, groupusecases.ErrGroupImportPreviewNotReady):
		return contract.Problem("preview_not_ready", "The preview has not succeeded."), true
	case errors.Is(err, groupusecases.ErrGroupImportDigestMismatch):
		return contract.Problem("preview_digest_mismatch", "The preview payload integrity check failed."), true
	}
	return contract.Body{}, false
}
