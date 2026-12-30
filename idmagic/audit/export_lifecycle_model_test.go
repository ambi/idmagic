package audit

// 監査のエクスポートのライフサイクルを状態遷移表から予測し、生成、取消し、ダウンロード、期限の結果と比べる。

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	auditdomain "github.com/ambi/idmagic/idmagic/audit/domain"
	auditusecases "github.com/ambi/idmagic/idmagic/audit/internal/usecases"
	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	jobsports "github.com/ambi/idmagic/idmagic/jobs/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/testing_statematrix"
)

//spec:covers REQ-AUDIT-011: ExportLifecycle の表のすべてのセルと乱数の操作列で、生成、取消し、ダウンロード、期限到達の結果、状態、イベントが表の予測と一致すること。
func TestExportLifecycleFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "testdata/ExportLifecycle.statemachine.json", Seed: 11207,
		New: func(t *testing.T) testing_statematrix.Subject {
			t.Helper()
			return &exportSubject{exportFixture: newExportFixture(t, 1), scope: ExportScope{TenantID: tenantA, RequestedBy: "owner"}}
		},
	}.Check(t)
}

type exportSubject struct {
	*exportFixture
	scope ExportScope
	id    string
	// job は worker が取得したジョブである。取得の後に確定した変更を worker が知らない場合も起こす。
	job *jobsdomain.Job
}

func (s *exportSubject) Seed(t *testing.T, state string) {
	t.Helper()
	view, err := StartExport(t.Context(), s.deps, auditports.ExportParams{
		Query: auditports.AuditEventQuery{TenantID: tenantA}, RequestedBy: "owner", Format: "json", Policy: auditdomain.DefaultExportPolicy(),
	})
	if err != nil {
		t.Fatal(err)
	}
	s.id = view.ID
	switch state {
	case "queued":
	case "running":
		s.generate(t, false)
	case "succeeded", "expired":
		s.generate(t, false)
		s.generate(t, false)
		if state == "expired" {
			s.expire(t)
		}
	case "failed":
		s.generate(t, false)
		s.generate(t, true)
	case "canceled":
		if _, err := auditusecases.CancelExport(t.Context(), s.deps, s.scope, s.id); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
	}
}

// generate は worker の一手を進める。待機中なら取得し、取得済みなら生成して結果を報告する。
func (s *exportSubject) generate(t *testing.T, fail bool) {
	t.Helper()
	ctx := t.Context()
	claimed, err := s.deps.Jobs.ClaimBatch(ctx, "worker", jobsdomain.LaneBulk, 1, 10*365*24*time.Hour, s.now)
	if err != nil {
		t.Fatal(err)
	}
	if len(claimed) == 1 {
		s.job = claimed[0]
		s.events = append(s.events, &jobsdomain.JobStarted{At: s.now, JobID: s.id, TenantID: tenantA})
		return
	}
	if s.job == nil {
		return
	}
	deps := s.deps
	if fail {
		deps.Artifacts = &failingArtifacts{}
	}
	result, err := auditusecases.ExportHandler(deps)(ctx, s.job)
	switch {
	case errors.Is(err, jobsports.ErrJobLeaseLost):
	case err != nil:
		failed, err := s.deps.Jobs.Fail(ctx, s.id, "worker", jobsports.FailOutcome{NextStatus: jobsdomain.StatusFailed, Error: err.Error()}, s.now)
		if err != nil {
			t.Fatal(err)
		}
		s.events = append(s.events, &jobsdomain.JobFailed{At: s.now, JobID: failed.ID, TenantID: tenantA, Terminal: true})
	default:
		if _, err := s.deps.Jobs.Complete(ctx, s.id, "worker", result, s.now); err != nil {
			t.Fatal(err)
		}
		s.events = append(s.events, &jobsdomain.JobSucceeded{At: s.now, JobID: s.id, TenantID: tenantA})
	}
}

func (s *exportSubject) expire(t *testing.T) {
	t.Helper()
	s.now = s.now.Add(auditdomain.DefaultExportPolicy().TTL)
	if err := s.module.PurgeExpiredExports(t.Context(), s.deps.Jobs, s.now, s.deps.Emit); err != nil {
		t.Fatal(err)
	}
}

func (s *exportSubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	ctx := t.Context()
	s.events = nil
	var err error
	switch cell.Operation {
	case "状態の取得":
		_, err = GetExport(ctx, s.deps, s.scope, s.id)
	case "生成":
		switch cell.Outcome.Condition {
		case "", "生成成功", "生成失敗":
			s.generate(t, cell.Outcome.Condition == "生成失敗")
		default:
			t.Fatalf("表の条件 %q を作る方法をテストが知らない", cell.Outcome.Condition)
		}
	case "取消し":
		_, err = auditusecases.CancelExport(ctx, s.deps, s.scope, s.id)
	case "ダウンロード":
		var reader io.ReadCloser
		if reader, _, err = DownloadExport(ctx, s.deps, s.scope, s.id); err == nil {
			_ = reader.Close()
		}
	case "期限到達":
		s.expire(t)
	default:
		t.Fatalf("表の操作 %q を起こす方法をテストが知らない", cell.Operation)
	}
	refusal := ""
	switch {
	case err == nil:
	case errors.Is(err, jobsports.ErrJobAlreadyTerminal):
		refusal = "409 job_not_cancelable"
	case errors.Is(err, auditusecases.ErrExportUnavailable):
		refusal = "409 audit_export_unavailable"
	default:
		t.Fatal(err)
	}
	view, err := GetExport(ctx, s.deps, s.scope, s.id)
	if err != nil {
		t.Fatal(err)
	}
	return testing_statematrix.Observation{State: view.Status, Refusal: refusal, Events: s.exportEvents(t)}
}

// exportEvents は、ジョブの確定を監査のイベントへ写し、表の語彙の名前で返す。
func (s *exportSubject) exportEvents(t *testing.T) []string {
	t.Helper()
	var names []string
	collect := func(event spec.DomainEvent) {
		if name, ok := strings.CutPrefix(event.EventType(), "AuditExport"); ok {
			names = append(names, name)
		}
	}
	for _, event := range s.events {
		collect(event)
		if err := s.module.ObserveExportJob(t.Context(), s.deps.Jobs, event, collect); err != nil {
			t.Fatal(err)
		}
	}
	return names
}
