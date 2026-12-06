package handlers_http

// SCL interfaces: ListJobs / GetJob / CancelJob と、その制御面の双子
// ListSystemJobs / GetSystemJob / CancelSystemJob (モジュール: Jobs)。
// REQ-JOBS-012 / REQ-JOBS-013 / REQ-JOBS-014 / REQ-JOBS-015。

import (
	"errors"
	"strconv"
	"time"

	jobsdomain "github.com/ambi/idmagic/backend/jobs/domain"
	jobsusecases "github.com/ambi/idmagic/backend/jobs/internal/usecases"
	jobsports "github.com/ambi/idmagic/backend/jobs/ports"
	contract "github.com/ambi/idmagic/backend/shared/http/contract_http"
	"github.com/labstack/echo/v5"
)

// adminJobResponse は SCL AdminJobResponse の双子。
//
// params / result / dedup_key は載せない。いずれも投入したモジュールが意味を決める
// 不透明な値であり、Jobs はその中身を検証しない。検証していない値を管理画面へ流すと、
// 個人情報が混ざっていないことを Jobs の側から主張できないまま公開することになる
// (REQ-JOBS-014)。error は載せる。理由の分からない失敗の一覧に意味はないからである。
type adminJobResponse struct {
	ID             string               `json:"id"`
	TenantID       string               `json:"tenant_id"`
	Kind           string               `json:"kind"`
	Lane           string               `json:"lane"`
	Status         string               `json:"status"`
	Attempts       int                  `json:"attempts"`
	MaxAttempts    int                  `json:"max_attempts"`
	Error          *string              `json:"error,omitempty"`
	Progress       *adminJobProgressDTO `json:"progress,omitempty"`
	LeaseOwner     *string              `json:"lease_owner,omitempty"`
	LeaseExpiresAt *time.Time           `json:"lease_expires_at,omitempty"`
	RunAt          time.Time            `json:"run_at"`
	CreatedAt      time.Time            `json:"created_at"`
	UpdatedAt      time.Time            `json:"updated_at"`
}

// adminJobProgressDTO は SCL JobProgress の双子。ハンドラーが進捗を報告しない限り不在。
type adminJobProgressDTO struct {
	Percent   *int      `json:"percent,omitempty"`
	Message   *string   `json:"message,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toAdminJobResponse(job *jobsdomain.Job) adminJobResponse {
	out := adminJobResponse{
		ID: job.ID, TenantID: job.TenantID, Kind: string(job.Kind), Lane: string(job.Lane),
		Status: string(job.Status), Attempts: job.Attempts, MaxAttempts: job.MaxAttempts,
		Error: job.Error, LeaseOwner: job.LeaseOwner, LeaseExpiresAt: job.LeaseExpiresAt,
		RunAt: job.RunAt, CreatedAt: job.CreatedAt, UpdatedAt: job.UpdatedAt,
	}
	if job.Progress != nil {
		out.Progress = &adminJobProgressDTO{
			Percent: job.Progress.Percent, Message: job.Progress.Message, UpdatedAt: job.Progress.UpdatedAt,
		}
	}
	return out
}

type adminJobListResponse struct {
	Jobs       []adminJobResponse `json:"jobs"`
	NextCursor string             `json:"next_cursor,omitempty"`
}

func (d Deps) handleListJobs(c *echo.Context) error {
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	return d.listJobs(c, contract.ListJobs{}, jobsusecases.TenantScope{TenantID: actor.TenantID})
}

func (d Deps) handleListSystemJobs(c *echo.Context) error {
	if _, err := d.RequireControlPlaneUser(c); err != nil {
		return d.WriteControlPlaneAccessError(c, err)
	}
	return d.listJobs(c, contract.ListSystemJobs{}, jobsusecases.TenantScope{AllTenants: true})
}

// テナントの経路と制御面の経路は、同じ応答を宣言した別々の操作である。次の型は両方の操作の型が満たす。
type (
	listJobsResponses interface {
		Status200(c *echo.Context, body contract.Body) error
		Status400(c *echo.Context, body contract.Body) error
	}
	getJobResponses interface {
		Status200(c *echo.Context, body contract.Body) error
		Status404(c *echo.Context, body contract.Body) error
	}
	cancelJobResponses interface {
		getJobResponses
		Status409(c *echo.Context, body contract.Body) error
	}
)

func (d Deps) listJobs(c *echo.Context, r listJobsResponses, scope jobsusecases.TenantScope) error {
	if d.Repo == nil {
		return r.Status200(c, contract.JSON(adminJobListResponse{Jobs: []adminJobResponse{}}))
	}
	in, err := parseListJobsQuery(c, scope)
	if err != nil {
		return r.Status400(c, contract.Problem("invalid_request", err.Error()))
	}
	page, err := jobsusecases.ListJobsForAdmin(c.Request().Context(), d.adminDeps(), in)
	if errors.Is(err, jobsusecases.ErrJobCursorMismatch) {
		return r.Status400(c, contract.Problem("invalid_request",
			"The cursor was issued for a different tenant or filter. Start again from the first page."))
	}
	if err != nil {
		return err
	}
	out := make([]adminJobResponse, len(page.Jobs))
	for i, job := range page.Jobs {
		out[i] = toAdminJobResponse(job)
	}
	return r.Status200(c, contract.JSON(adminJobListResponse{Jobs: out, NextCursor: page.NextCursor}))
}

func (d Deps) handleGetJob(c *echo.Context) error {
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	return d.getJob(c, contract.GetJob{}, jobsusecases.TenantScope{TenantID: actor.TenantID})
}

func (d Deps) handleGetSystemJob(c *echo.Context) error {
	if _, err := d.RequireControlPlaneUser(c); err != nil {
		return d.WriteControlPlaneAccessError(c, err)
	}
	return d.getJob(c, contract.GetSystemJob{}, jobsusecases.TenantScope{AllTenants: true})
}

func (d Deps) getJob(c *echo.Context, r getJobResponses, scope jobsusecases.TenantScope) error {
	if d.Repo == nil {
		return r.Status404(c, problemJobNotFound)
	}
	job, err := jobsusecases.GetJobForAdmin(c.Request().Context(), d.adminDeps(), c.Param("job_id"), scope)
	if errors.Is(err, jobsports.ErrJobNotFound) {
		return r.Status404(c, problemJobNotFound)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toAdminJobResponse(job)))
}

func (d Deps) handleCancelJob(c *echo.Context) error {
	// 状態を変えるブラウザー経路なので、セッションに加えて CSRF と Origin を検証する。
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	return d.cancelJob(c, contract.CancelJob{}, jobsusecases.TenantScope{TenantID: actor.TenantID})
}

func (d Deps) handleCancelSystemJob(c *echo.Context) error {
	// システム経路でも同じ順で検証する。制御面の取消しは影響範囲が他テナントへ及ぶので、
	// ブラウザー経路の証明を省く理由はいっそう無い。
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireControlPlaneChange(c); err != nil {
		return d.WriteControlPlaneAccessError(c, err)
	}
	return d.cancelJob(c, contract.CancelSystemJob{}, jobsusecases.TenantScope{AllTenants: true})
}

func (d Deps) cancelJob(c *echo.Context, r cancelJobResponses, scope jobsusecases.TenantScope) error {
	if d.Repo == nil {
		return r.Status404(c, problemJobNotFound)
	}
	job, err := jobsusecases.CancelJobForAdmin(c.Request().Context(), d.adminDeps(),
		c.Param("job_id"), scope, time.Now().UTC())
	switch {
	case errors.Is(err, jobsports.ErrJobNotFound):
		return r.Status404(c, problemJobNotFound)
	case errors.Is(err, jobsports.ErrJobAlreadyTerminal):
		// 成功として黙認しない。止めるよう頼んだ運用者にとって、すでに終わっていたのか
		// 止まったのかは別の事実である。
		return r.Status409(c, contract.Problem("job_not_cancelable",
			"The job has already reached a terminal state and cannot be canceled."))
	case err != nil:
		return err
	}
	return r.Status200(c, contract.JSON(toAdminJobResponse(job)))
}

func (d Deps) adminDeps() jobsusecases.AdminJobDeps {
	return jobsusecases.AdminJobDeps{Repo: d.Repo, Canceler: d.Canceler}
}

// problemJobNotFound は「他テナントの Job」と「存在しない Job」を同じ応答にする。
// 区別できる応答を返すと、id を総当たりするだけで他テナントに Job があることが分かる。
var problemJobNotFound = contract.Problem("job_not_found", "The job does not exist.")

// parseListJobsQuery は query string を一覧の入力へ変換する。テナントの範囲は呼んだ経路が
// 決めて引数で渡り、クエリが動かせるのは絞り込みだけである。未知の状態・種別・レーンは
// 無視せず拒否する。黙って無視すると、運用者は絞り込んだつもりの一覧を絞り込みなしで読む。
func parseListJobsQuery(c *echo.Context, scope jobsusecases.TenantScope) (jobsusecases.ListJobsInput, error) {
	in := jobsusecases.ListJobsInput{Scope: scope}
	query := c.Request().URL.Query()
	for _, raw := range query["status"] {
		status := jobsdomain.JobStatus(raw)
		if !status.Valid() {
			return jobsusecases.ListJobsInput{}, errors.New("status is invalid")
		}
		in.Statuses = append(in.Statuses, status)
	}
	for _, raw := range query["kind"] {
		kind := jobsdomain.JobKind(raw)
		if !kind.Valid() {
			return jobsusecases.ListJobsInput{}, errors.New("kind is invalid")
		}
		in.Kinds = append(in.Kinds, kind)
	}
	if raw := c.QueryParam("lane"); raw != "" {
		lane := jobsdomain.ExecutionLane(raw)
		if !lane.Valid() {
			return jobsusecases.ListJobsInput{}, errors.New("lane is invalid")
		}
		in.Lane = lane
	}
	if raw := c.QueryParam("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 0 {
			return jobsusecases.ListJobsInput{}, errors.New("limit must be a non-negative integer")
		}
		in.Limit = limit
	}
	in.Cursor = c.QueryParam("cursor")
	return in, nil
}
