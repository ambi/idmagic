package handlers_http

// SCL interfaces: ListJobs / GetJob / CancelJob と、その制御面の双子
// ListSystemJobs / GetSystemJob / CancelSystemJob (モジュール: Jobs)。
// REQ-JOBS-012 / REQ-JOBS-013 / REQ-JOBS-014 / REQ-JOBS-015。

import (
	"errors"
	"time"

	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobsusecases "github.com/ambi/idmagic/idmagic/jobs/internal/usecases"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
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

// adminJobListResponse は SCL AdminJobListResponse の双子。ページの案内は本文ではなく
// Link ヘッダーが運ぶ (REQ-JOBS-012)。
type adminJobListResponse struct {
	Jobs []adminJobResponse `json:"jobs"`
}

func (d Deps) handleListJobs(c *echo.Context) error {
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	return d.listJobs(c, contract.ListJobs{}, actor.TenantID, jobsusecases.TenantScope{TenantID: actor.TenantID})
}

func (d Deps) handleListSystemJobs(c *echo.Context) error {
	actor, err := d.RequireControlPlaneUser(c)
	if err != nil {
		return d.WriteControlPlaneAccessError(c, err)
	}
	return d.listJobs(c, contract.ListSystemJobs{}, actor.TenantID, jobsusecases.TenantScope{AllTenants: true})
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

func (d Deps) listJobs(c *echo.Context, r listJobsResponses, actorTenantID string, scope jobsusecases.TenantScope) error {
	if d.Repo == nil {
		return r.Status200(c, contract.JSON(adminJobListResponse{Jobs: []adminJobResponse{}}))
	}
	in, err := parseListJobsQuery(c, scope)
	if err != nil {
		return r.Status400(c, contract.Problem("invalid_request", err.Error()))
	}
	queryHash := listJobsQueryHash(c, scope)
	page, err := support.ParsePageRequest(c, d.PaginationCodec, actorTenantID, queryHash,
		listJobsDefaultLimit, listJobsMaxLimit)
	if err != nil {
		return r.Status400(c, contract.Problem("invalid_request",
			"The cursor or limit is invalid, expired, or does not match this tenant and filter. Start again from the first page."))
	}
	in.Limit = page.Limit + 1
	in.Backward = page.Direction == support.PageBackward
	if page.AfterPrimary != "" {
		boundary, err := time.Parse(time.RFC3339Nano, page.AfterPrimary)
		if err != nil {
			return r.Status400(c, contract.Problem("invalid_request",
				"The cursor is invalid, expired, or does not match this tenant and filter. Start again from the first page."))
		}
		in.BoundaryCreatedAt = boundary
		in.BoundaryID = page.AfterID
	}
	jobs, err := jobsusecases.ListJobsForAdmin(c.Request().Context(), d.adminDeps(), in)
	if err != nil {
		return err
	}
	jobs, hasPrevious, hasNext := support.TrimPage(jobs, page)
	out := make([]adminJobResponse, len(jobs))
	for i, job := range jobs {
		out[i] = toAdminJobResponse(job)
	}
	var firstPrimary, firstID, lastPrimary, lastID string
	if len(jobs) > 0 {
		first := jobs[0]
		last := jobs[len(jobs)-1]
		firstPrimary, firstID = first.CreatedAt.UTC().Format(time.RFC3339Nano), first.ID
		lastPrimary, lastID = last.CreatedAt.UTC().Format(time.RFC3339Nano), last.ID
	}
	if err := support.SetPageLinks(c, d.PaginationCodec, d.Issuer, actorTenantID, queryHash,
		firstPrimary, firstID, lastPrimary, lastID, hasPrevious, hasNext, page.CurrentPage); err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(adminJobListResponse{Jobs: out}))
}

// ページの既定値と上限 (REQ-SYSTEM-024)。
const (
	listJobsDefaultLimit = 50
	listJobsMaxLimit     = 200
)

// listJobsQueryHash は、経路が決めたテナントの範囲と絞り込みを 1 つの指紋にする。
// cursor / limit はページ操作であり同一性ではないので外す。範囲を指紋へ含めるのは、
// テナント経路で発行したカーソルをシステム経路へ持ち込めないようにするためである。
func listJobsQueryHash(c *echo.Context, scope jobsusecases.TenantScope) string {
	scopeKey := "system"
	if !scope.AllTenants {
		scopeKey = "tenant:" + scope.TenantID
	}
	q := c.Request().URL.Query()
	q.Del("cursor")
	q.Del("limit")
	return scopeKey + "|" + q.Encode()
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
		c.Param("job_id"), scope, clock.Now())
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
	return in, nil
}
