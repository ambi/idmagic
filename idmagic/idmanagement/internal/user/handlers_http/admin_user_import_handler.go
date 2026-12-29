package handlers_http

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/user/usecases"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/labstack/echo/v5"
)

const userImportErrorsQuery = "GetAdminUserImport;errors"

func userImportStartDeps(d Deps) userusecases.UserImportStartDeps {
	return userusecases.UserImportStartDeps{
		SchemaReader: userusecases.TenantUserCSVSchemaReader{Repository: d.AttrSchemaRepo},
		Artifacts:    d.CSVArtifacts, Jobs: d.JobRepo, Enqueuer: d.JobEnqueuer,
		Policy: idmdomain.DefaultCSVTransferPolicy(),
	}
}

func HandleImportAdminUsers(d Deps, c *echo.Context) error {
	r := contract.ImportAdminUsers{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	return support.WithIdempotency(c, d.Deps, actor.ID, func(c *echo.Context) error {
		job, err := userusecases.StartUserImportPreview(c.Request().Context(), userImportStartDeps(d), actor.ID, c.Request().Body, clock.Now())
		if body, ok := csvRejected(err); ok {
			return r.Status400(c, body)
		}
		if err != nil {
			return err
		}
		return r.Status202(c, contract.JSON(map[string]any{"id": job.ID, "status": job.Status, "mode": userusecases.UserImportModePreview}))
	})
}

func HandleApplyAdminUserImport(d Deps, c *echo.Context) error {
	r := contract.ApplyAdminUserImport{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}

	job, err := userusecases.StartUserImportApply(c.Request().Context(), userImportStartDeps(d), actor.ID, c.Param("preview_job_id"), clock.Now())
	if body, ok := userImportMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := userImportConflict(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status202(c, contract.JSON(map[string]any{"id": job.ID, "status": job.Status, "mode": userusecases.UserImportModeApply}))
}

func HandleGetAdminUserImport(d Deps, c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}

	tenantID := tenantports.TenantID(c.Request().Context())
	job, err := d.JobRepo.Get(c.Request().Context(), c.Param("job_id"))
	if errors.Is(err, jobsports.ErrJobNotFound) || job == nil || job.TenantID != tenantID || (job.Kind != jobsdomain.KindUserImportPreview && job.Kind != jobsdomain.KindUserImportApply) {
		return support.WriteProblem(c, http.StatusNotFound, "user_import_not_found", "The import does not exist.")
	}
	if err != nil {
		return err
	}
	mode := userusecases.UserImportModePreview
	if job.Kind == jobsdomain.KindUserImportApply {
		mode = userusecases.UserImportModeApply
	}
	var result userusecases.UserImportResult
	if len(job.Result) > 0 {
		if err := json.Unmarshal(job.Result, &result); err != nil {
			return err
		}
	}
	page, err := support.ParsePageRequest(c, d.PaginationCodec, tenantID, userImportErrorsQuery+";job="+job.ID,
		userusecases.UserImportDefaultErrorLimit, userusecases.UserImportMaxErrorLimit)
	if err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", err.Error())
	}
	boundaryOrdinal, err := parseUserImportErrorKeyset(page.AfterPrimary, page.AfterID, job.ID)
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
	errorsPage, err := userusecases.ReadUserImportErrorRange(c.Request().Context(), d.CSVArtifacts, tenantID, result, startOrdinal, page.Limit)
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
	if err := support.SetPaginationLinks(c, d.PaginationCodec, d.Issuer, tenantID, userImportErrorsQuery+";job="+job.ID, page,
		firstPrimary, firstID, lastPrimary, lastID, hasPrevious, hasNext, metadata.TotalPages); err != nil {
		return err
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{
		"id": job.ID, "status": job.Status, "mode": mode,
		"result": toUserImportResultResponse(result), "errors": toUserImportRowErrorResponses(errorsPage),
	})
}

func parseUserImportErrorKeyset(primary, id, jobID string) (int, error) {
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

// userImportMissing は、適用するプレビューがなければ、その本文を返す。
func userImportMissing(err error) (contract.Body, bool) {
	if errors.Is(err, userusecases.ErrUserImportNotFound) {
		return contract.Problem("user_import_not_found", "The preview does not exist."), true
	}
	return contract.Body{}, false
}

// userImportConflict は、プレビューが成功していないか、プレビューの内容が改ざんされていれば、その本文を返す。
func userImportConflict(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, userusecases.ErrUserImportPreviewNotReady):
		return contract.Problem("preview_not_ready", "The preview has not succeeded."), true
	case errors.Is(err, userusecases.ErrUserImportDigestMismatch):
		return contract.Problem("preview_digest_mismatch", "The preview payload integrity check failed."), true
	}
	return contract.Body{}, false
}
