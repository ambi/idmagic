package usecases

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	idmports "github.com/ambi/idmagic/idmagic/idmanagement/internal/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/logging"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// KindDataExport is the Jobs.JobKind for one admin CSV data export
// (docs/modules/identity-management/ interfaces.StartResourceCsvExport).
// It is a caller-owned kind registered on the bulk lane:
// exports are throughput-oriented background work, not latency sensitive.
const KindDataExport jobsdomain.JobKind = "data_export"

func init() {
	jobsdomain.RegisterKind(KindDataExport, jobsdomain.LaneBulk)
}

const (
	// DataExportTTL is how long a completed export stays downloadable. It
	// aligns with the Jobs default record retention: once the jobs
	// row is purged the export is gone, and between logical expiry and physical
	// purge the read model reports it expired and refuses download.
	DataExportTTL = 30 * 24 * time.Hour
)

var (
	// ErrInvalidExportFilter is returned when a filter key is not allowlisted
	// for the target or its value is invalid (fail-closed keeps
	// exports to defined filters, never arbitrary querying).
	ErrInvalidExportFilter = errors.New("data export: invalid filter")
	// ErrExportNotFound is returned when an export id does not exist in the
	// caller's tenant (or is not a data_export Job).
	ErrExportNotFound = errors.New("data export: not found")
	// ErrExportNotDownloadable is returned when download is attempted on an
	// export that is not succeeded, or whose file has expired.
	ErrExportNotDownloadable = errors.New("data export: not downloadable")
)

// DataExportParams is the data_export Job's params payload.
type DataExportParams struct {
	Target      string            `json:"target"`
	Columns     []string          `json:"columns"`
	Filter      map[string]string `json:"filter,omitempty"`
	ActorUserID string            `json:"actor_user_id"`
}

// DataExportResult is metadata only. Every target writes its CSV to the shared
// immutable artifact store, so the job result never carries the file itself.
type DataExportResult struct {
	Filename    string `json:"filename"`
	TotalRows   int    `json:"total_rows"`
	ByteSize    int    `json:"byte_size"`
	ArtifactRef string `json:"artifact_ref,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
}

// DataExportView is the PII-free public projection of an export
// (spec models.DataExportJob). It never carries the CSV bytes.
type DataExportView struct {
	ID               string
	Status           idmdomain.DataExportStatus
	Target           string
	Format           string
	RequestedColumns []string
	Filename         string
	TotalRows        *int
	ByteSize         *int
	ErrorCode        string
	RequestedBy      string
	CreatedAt        time.Time
	CompletedAt      *time.Time
	ExpiresAt        *time.Time
	Downloadable     bool
}

// DataExportFile is the downloadable file (spec models.DataExportFile).
type DataExportFile struct {
	Filename    string
	ContentType string
	ByteSize    int
	Content     []byte
	Reader      io.ReadCloser
}

// DataExportDeps are the dependencies for the data export usecases.
type DataExportDeps struct {
	UserRepo                   userports.UserRepository
	GroupRepo                  groupports.GroupRepository
	JobRepo                    jobsports.JobRepository
	UserCSVExporter            UserCSVExporter
	GroupCSVExporter           GroupCSVExporter
	GroupMembershipCSVExporter GroupMembershipCSVExporter
	CSVArtifacts               idmports.CSVArtifactStore
	Emit                       func(spec.DomainEvent) error
	// Enqueuer はエクスポートのジョブを投入する。
	Enqueuer jobsports.Enqueuer
	// JobCanceler はエクスポートのジョブを取り消し、active_jobs を減らし、JobCanceled を発行する。
	JobCanceler jobsports.Canceler
	// Now returns the current time; defaults to clock.Now() when nil.
	Now func() time.Time
}

type UserCSVExporter interface {
	ValidateUserCSVColumns(ctx context.Context, columns []string) error
	ExportUserCSV(ctx context.Context, columns []string, status string, now time.Time) (idmports.CSVArtifact, int, error)
}

// GroupCSVExporter は Group 側の同じ契約。列の検証も生成も Group の方言が持ち、
// data export は種別ごとの実装を選ぶだけにする。
type GroupCSVExporter interface {
	ValidateGroupCSVColumns(ctx context.Context, columns []string) error
	ExportGroupCSV(ctx context.Context, columns []string, now time.Time) (idmports.CSVArtifact, int, error)
}

// GroupMembershipCSVExporter はメンバーシップ側の同じ契約。対象 Group はフィルター
// ではなく引数で受け取る。メンバーシップのエクスポートは常に 1 つの Group に
// 閉じており、絞り込みではなく対象そのものだからである。
type GroupMembershipCSVExporter interface {
	ValidateGroupMembershipCSVColumns(ctx context.Context, columns []string) error
	ExportGroupMembershipCSV(ctx context.Context, groupID string, columns []string, now time.Time) (idmports.CSVArtifact, int, error)
}

func (d DataExportDeps) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return clock.Now()
}

// StartDataExport validates the request and enqueues a data_export Job
// (StartResourceCsvExport). Columns must be a subset of the target's allowlist
// and filters must be allowlisted per target; both are fail-closed. It emits
// DataExportRequested and returns the queued export's view.
func StartDataExport(ctx context.Context, deps DataExportDeps, actorUserID, target string, columns []string, filter map[string]string, now time.Time) (*DataExportView, error) {
	kind := idmdomain.DataExportTargetKind(target)
	switch {
	case kind == idmdomain.ExportTargetUser && deps.UserCSVExporter != nil:
		if err := deps.UserCSVExporter.ValidateUserCSVColumns(ctx, columns); err != nil {
			if csvErr, ok := errors.AsType[*idmdomain.CSVError](err); ok {
				return nil, fmt.Errorf("%w: %s", idmdomain.ErrInvalidExportColumns, csvErr.Code)
			}
			return nil, err
		}
	case kind == idmdomain.ExportTargetGroup && deps.GroupCSVExporter != nil:
		if err := deps.GroupCSVExporter.ValidateGroupCSVColumns(ctx, columns); err != nil {
			if csvErr, ok := errors.AsType[*idmdomain.CSVError](err); ok {
				return nil, fmt.Errorf("%w: %s", idmdomain.ErrInvalidExportColumns, csvErr.Code)
			}
			return nil, err
		}
	case kind == idmdomain.ExportTargetGroupMembership && deps.GroupMembershipCSVExporter != nil:
		if err := deps.GroupMembershipCSVExporter.ValidateGroupMembershipCSVColumns(ctx, columns); err != nil {
			if csvErr, ok := errors.AsType[*idmdomain.CSVError](err); ok {
				return nil, fmt.Errorf("%w: %s", idmdomain.ErrInvalidExportColumns, csvErr.Code)
			}
			return nil, err
		}
	default:
		if err := idmdomain.ValidateExportColumns(kind, columns); err != nil {
			return nil, err
		}
	}
	if err := validateExportFilter(kind, filter); err != nil {
		return nil, err
	}
	tenantID := tenantports.TenantID(ctx)
	params, err := json.Marshal(DataExportParams{Target: target, Columns: columns, Filter: filter, ActorUserID: actorUserID})
	if err != nil {
		return nil, err
	}
	// 同じデータの生成を繰り返しても失敗は解消しないので、通常の開始は一試行にする。
	// 取り消しと競合した試行は、生成が終わっても結果イベントを発行しない。
	job, err := deps.Enqueuer.Enqueue(ctx, jobsports.EnqueueInput{
		TenantID: tenantID, Kind: KindDataExport, Params: params, MaxAttempts: 1,
	}, now)
	if err != nil {
		return nil, err
	}
	if err := adminEmitExport(deps.Emit, &idmdomain.DataExportRequested{At: now, TenantID: tenantID, ActorUserID: actorUserID, ExportID: job.ID, Target: target, RequestedColumns: columns}); err != nil {
		return nil, err
	}
	return exportViewFromJob(job, now), nil
}

// DataExportHandler は開始を発行し、CSV の生成結果または安定したエラーコードを返す。
// 結果のイベントは Jobs が保存を確定した後に DataExportSettlementHandler が発行する。
func DataExportHandler(deps DataExportDeps) func(context.Context, *jobsdomain.Job) (json.RawMessage, error) {
	return func(ctx context.Context, job *jobsdomain.Job) (json.RawMessage, error) {
		var p DataExportParams
		if err := json.Unmarshal(job.Params, &p); err != nil {
			return nil, err
		}
		ctx = tenantports.WithTenantID(ctx, job.TenantID)
		now := deps.now()
		_ = adminEmitExport(deps.Emit, &idmdomain.DataExportStarted{At: now, TenantID: job.TenantID, ExportID: job.ID, Target: p.Target})

		result, err := generateExport(ctx, deps, p)
		if err != nil {
			code := exportErrorCode(err)
			logging.Error(ctx, "data export failed", "error", err, "export_id", job.ID, "target", p.Target, "error_code", code)
			return nil, fmt.Errorf("%s", code)
		}
		raw, err := json.Marshal(result)
		if err != nil {
			return nil, err
		}
		return raw, nil
	}
}

// DataExportSettlementHandler は保存済みのジョブから結果イベントを作る。
// 再試行の queued は試行の失敗であり、エクスポートの最終失敗としては記録しない。
func DataExportSettlementHandler(deps DataExportDeps) jobsports.SettlementHandler {
	return func(ctx context.Context, job *jobsdomain.Job) {
		if job.Status != jobsdomain.StatusSucceeded && job.Status != jobsdomain.StatusFailed {
			return
		}
		var p DataExportParams
		if err := json.Unmarshal(job.Params, &p); err != nil {
			logging.Error(ctx, "エクスポートの確定通知のパラメーターを読めない", "error", err, "export_id", job.ID)
			return
		}
		if job.Status == jobsdomain.StatusFailed {
			code := "export_failed"
			if job.Error != nil && *job.Error == "csv_transfer_limit_exceeded" {
				code = *job.Error
			}
			_ = adminEmitExport(deps.Emit, &idmdomain.DataExportFailed{At: job.UpdatedAt, TenantID: job.TenantID, ExportID: job.ID, Target: p.Target, ErrorCode: code})
			return
		}
		var result DataExportResult
		if err := json.Unmarshal(job.Result, &result); err != nil {
			logging.Error(ctx, "エクスポートの確定通知の生成結果を読めない", "error", err, "export_id", job.ID)
			return
		}
		_ = adminEmitExport(deps.Emit, &idmdomain.DataExportSucceeded{At: job.UpdatedAt, TenantID: job.TenantID, ExportID: job.ID, Target: p.Target, TotalRows: result.TotalRows, ByteSize: result.ByteSize})
	}
}

// ExportScope narrows read/download/cancel to one export target (and, for
// group_membership, one group). It is how the per-type HTTP endpoints
// (/users/exports, /groups/exports, /groups/{id}/members/exports) keep each
// collection isolated: a group export id must not resolve under /users/exports,
// and a member export id must not resolve under a different group.
type ExportScope struct {
	Target  idmdomain.DataExportTargetKind
	GroupID string // required and matched only when Target is group_membership
}

func (s ExportScope) matches(p DataExportParams) bool {
	if p.Target != string(s.Target) {
		return false
	}
	if s.Target == idmdomain.ExportTargetGroupMembership && p.Filter["group_id"] != s.GroupID {
		return false
	}
	return true
}

// ListDataExports returns the tenant's data exports within scope, newest first.
func ListDataExports(ctx context.Context, deps DataExportDeps, scope ExportScope) ([]*DataExportView, error) {
	const limit = 200
	filter := jobsports.AdminJobFilter{
		TenantID: tenantports.TenantID(ctx),
		Kinds:    []jobsdomain.JobKind{KindDataExport},
		Limit:    limit,
	}
	now := deps.now()
	views := make([]*DataExportView, 0, limit)
	for {
		jobs, err := deps.JobRepo.ListForAdmin(ctx, filter)
		if err != nil {
			return nil, err
		}
		for _, job := range jobs {
			var params DataExportParams
			if err := json.Unmarshal(job.Params, &params); err != nil || !scope.matches(params) {
				continue
			}
			views = append(views, exportViewFromJob(job, now))
			if len(views) == limit {
				return views, nil
			}
		}
		if len(jobs) < filter.Limit {
			return views, nil
		}
		last := jobs[len(jobs)-1]
		filter.BeforeCreatedAt, filter.BeforeID = last.CreatedAt, last.ID
	}
}

// GetDataExport returns one export's view, scoped to tenant and target.
func GetDataExport(ctx context.Context, deps DataExportDeps, scope ExportScope, exportID string) (*DataExportView, error) {
	job, err := loadScopedExport(ctx, deps, scope, exportID)
	if err != nil {
		return nil, err
	}
	return exportViewFromJob(job, deps.now()), nil
}

// DownloadDataExport returns the export file for a succeeded, non-expired
// export and emits DataExportDownloaded. Other states are rejected with
// ErrExportNotDownloadable (DownloadDataExportFile).
func DownloadDataExport(ctx context.Context, deps DataExportDeps, scope ExportScope, actorUserID, exportID string) (*DataExportFile, error) {
	job, err := loadScopedExport(ctx, deps, scope, exportID)
	if err != nil {
		return nil, err
	}
	now := deps.now()
	view := exportViewFromJob(job, now)
	if !view.Downloadable {
		return nil, ErrExportNotDownloadable
	}
	var result DataExportResult
	if err := json.Unmarshal(job.Result, &result); err != nil {
		return nil, err
	}
	if deps.CSVArtifacts == nil {
		return nil, ErrExportNotDownloadable
	}
	contentReader, artifact, err := deps.CSVArtifacts.OpenCSVArtifact(ctx, job.TenantID, result.ArtifactRef)
	if err != nil {
		return nil, ErrExportNotDownloadable
	}
	if artifact.SHA256 != result.SHA256 || artifact.ByteSize != int64(result.ByteSize) {
		_ = contentReader.Close()
		return nil, ErrExportNotDownloadable
	}
	var p DataExportParams
	_ = json.Unmarshal(job.Params, &p)
	if err := adminEmitExport(deps.Emit, &idmdomain.DataExportDownloaded{At: now, TenantID: job.TenantID, ActorUserID: actorUserID, ExportID: job.ID, Target: p.Target}); err != nil {
		return nil, err
	}
	return &DataExportFile{Filename: result.Filename, ContentType: "text/csv; charset=utf-8", ByteSize: result.ByteSize, Reader: contentReader}, nil
}

// CancelDataExport cancels a non-terminal export through the Jobs canceler,
// which releases its active_jobs slot and emits JobCanceled, then emits
// DataExportCanceled (CancelDataExport).
func CancelDataExport(ctx context.Context, deps DataExportDeps, scope ExportScope, actorUserID, exportID string) (*DataExportView, error) {
	job, err := loadScopedExport(ctx, deps, scope, exportID)
	if err != nil {
		return nil, err
	}
	if deps.JobCanceler == nil {
		return nil, errors.New("idmanagement: data export cancellation requires a job canceler")
	}
	now := deps.now()
	canceled, err := deps.JobCanceler.Cancel(ctx, job.ID, now)
	if err != nil {
		return nil, err
	}
	if err := adminEmitExport(deps.Emit, &idmdomain.DataExportCanceled{At: now, TenantID: job.TenantID, ActorUserID: actorUserID, ExportID: job.ID}); err != nil {
		return nil, err
	}
	return exportViewFromJob(canceled, now), nil
}

// loadScopedExport fetches a data_export Job and enforces tenant ownership and
// scope (target, and group for member exports). All mismatches collapse to
// ErrExportNotFound so one collection never leaks another's export ids.
func loadScopedExport(ctx context.Context, deps DataExportDeps, scope ExportScope, exportID string) (*jobsdomain.Job, error) {
	job, err := deps.JobRepo.Get(ctx, exportID)
	if errors.Is(err, jobsports.ErrJobNotFound) {
		return nil, ErrExportNotFound
	}
	if err != nil {
		return nil, err
	}
	if job.TenantID != tenantports.TenantID(ctx) || job.Kind != KindDataExport {
		return nil, ErrExportNotFound
	}
	var p DataExportParams
	if err := json.Unmarshal(job.Params, &p); err != nil || !scope.matches(p) {
		return nil, ErrExportNotFound
	}
	return job, nil
}

func exportViewFromJob(job *jobsdomain.Job, now time.Time) *DataExportView {
	var p DataExportParams
	_ = json.Unmarshal(job.Params, &p)
	// 保持期限は完了の時刻から数える。完了していないエクスポートには期限がない。
	completedAt := job.UpdatedAt
	expiresAt := completedAt.Add(DataExportTTL)
	status := mapExportStatus(job.Status, expiresAt, now)
	view := &DataExportView{
		ID:               job.ID,
		Status:           status,
		Target:           p.Target,
		Format:           "csv",
		RequestedColumns: p.Columns,
		RequestedBy:      p.ActorUserID,
		CreatedAt:        job.CreatedAt,
	}
	if job.Status == jobsdomain.StatusSucceeded {
		view.ExpiresAt = &expiresAt
	}
	if job.Status == jobsdomain.StatusFailed && job.Error != nil {
		view.ErrorCode = *job.Error
	}
	if job.Status == jobsdomain.StatusSucceeded && len(job.Result) > 0 {
		var result DataExportResult
		if err := json.Unmarshal(job.Result, &result); err == nil {
			totalRows := result.TotalRows
			byteSize := result.ByteSize
			view.Filename = result.Filename
			view.TotalRows = &totalRows
			view.ByteSize = &byteSize
			view.CompletedAt = &completedAt
			view.Downloadable = status == idmdomain.ExportStatusSucceeded && result.ArtifactRef != ""
		}
	}
	return view
}

func mapExportStatus(s jobsdomain.JobStatus, expiresAt, now time.Time) idmdomain.DataExportStatus {
	switch s {
	case jobsdomain.StatusQueued:
		return idmdomain.ExportStatusQueued
	case jobsdomain.StatusRunning:
		return idmdomain.ExportStatusRunning
	case jobsdomain.StatusSucceeded:
		if !now.Before(expiresAt) {
			return idmdomain.ExportStatusExpired
		}
		return idmdomain.ExportStatusSucceeded
	case jobsdomain.StatusFailed:
		return idmdomain.ExportStatusFailed
	case jobsdomain.StatusCanceled:
		return idmdomain.ExportStatusCanceled
	}
	return idmdomain.ExportStatusFailed
}

// generateExport builds the CSV for the requested target and filter. Every
// target writes through its own dialect's exporter into the shared immutable
// artifact store, so an export is always something import can read back.
func generateExport(ctx context.Context, deps DataExportDeps, p DataExportParams) (*DataExportResult, error) {
	var (
		artifact  idmports.CSVArtifact
		totalRows int
		err       error
	)
	switch idmdomain.DataExportTargetKind(p.Target) {
	case idmdomain.ExportTargetUser:
		if deps.UserCSVExporter == nil {
			return nil, errors.New("user CSV exporter is unavailable")
		}
		artifact, totalRows, err = deps.UserCSVExporter.ExportUserCSV(ctx, p.Columns, p.Filter["status"], deps.now())
	case idmdomain.ExportTargetGroup:
		if deps.GroupCSVExporter == nil {
			return nil, errors.New("group CSV exporter is unavailable")
		}
		artifact, totalRows, err = deps.GroupCSVExporter.ExportGroupCSV(ctx, p.Columns, deps.now())
	case idmdomain.ExportTargetGroupMembership:
		if deps.GroupMembershipCSVExporter == nil {
			return nil, errors.New("group membership CSV exporter is unavailable")
		}
		artifact, totalRows, err = deps.GroupMembershipCSVExporter.ExportGroupMembershipCSV(
			ctx, strings.TrimSpace(p.Filter["group_id"]), p.Columns, deps.now())
	default:
		return nil, idmdomain.ErrInvalidExportTarget
	}
	if err != nil {
		return nil, err
	}
	return &DataExportResult{
		Filename:  fmt.Sprintf("%s-export-%s.csv", p.Target, deps.now().Format("20060102-150405")),
		TotalRows: totalRows, ByteSize: int(artifact.ByteSize), ArtifactRef: artifact.Ref, SHA256: artifact.SHA256,
	}, nil
}

// validateExportFilter fails closed on any filter key not allowlisted for the
// target, or an invalid value (exports use defined filters only).
// group_membership requires group_id: a member export is always scoped to one
// group (the /groups/{group_id}/members/exports path), matching how Entra /
// Okta / Google expose member CSV export per-group.
func validateExportFilter(kind idmdomain.DataExportTargetKind, filter map[string]string) error {
	if kind == idmdomain.ExportTargetGroupMembership && strings.TrimSpace(filter["group_id"]) == "" {
		return fmt.Errorf("%w: group_id is required for a group membership export", ErrInvalidExportFilter)
	}
	if len(filter) == 0 {
		return nil
	}
	allowed := map[string]struct{}{}
	switch kind {
	case idmdomain.ExportTargetUser:
		allowed["status"] = struct{}{}
	case idmdomain.ExportTargetGroupMembership:
		allowed["group_id"] = struct{}{}
	case idmdomain.ExportTargetGroup:
		// no filters
	default:
		return fmt.Errorf("%w: unknown target", ErrInvalidExportFilter)
	}
	for key, val := range filter {
		if _, ok := allowed[key]; !ok {
			return fmt.Errorf("%w: %q is not allowlisted for target %q", ErrInvalidExportFilter, key, kind)
		}
		if key == "status" {
			if !idmdomain.UserStatus(strings.ToLower(strings.TrimSpace(val))).Valid() {
				return fmt.Errorf("%w: invalid status %q", ErrInvalidExportFilter, val)
			}
		}
	}
	return nil
}

// exportErrorCode は転送ポリシーの超過だけを固有のコードにする。どの上限も 1 個の
// 成果物に対するものなので、管理者は列を絞るか対象を分けて作り直せる。それ以外の
// 失敗は理由を外へ出さない。
func exportErrorCode(err error) string {
	if csvErr, ok := errors.AsType[*idmdomain.CSVError](err); ok && csvErr.Code.ExceedsTransferPolicy() {
		return "csv_transfer_limit_exceeded"
	}
	return "export_failed"
}

// adminEmitExport emits a domain event when a sink is configured.
func adminEmitExport(sink func(spec.DomainEvent) error, event spec.DomainEvent) error {
	if sink == nil {
		return nil
	}
	return sink(event)
}
