package sourcing_test

// 取り込みの実行の状態遷移表から予測し、開始、バッチ、完了、承認、破棄の結果と比べる。

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/ambi/idmagic/idmagic/shared/testing_statematrix"
	directoryports "github.com/ambi/idmagic/idmagic/sourcing/directory/ports"
)

//spec:covers REQ-SOURCING-015, REQ-SOURCING-018, REQ-SOURCING-020, REQ-SOURCING-021: IngestionRunLifecycle の表のすべてのセルと乱数の操作列で、応答と状態が表の予測と一致すること。
func TestIngestionRunLifecycleFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "testdata/IngestionRunLifecycle.statemachine.json", Seed: 11223, Labels: true,
		New: func(t *testing.T) testing_statematrix.Subject { t.Helper(); return newRunSubject(t) },
	}.Check(t)
}

// runSubject は、完了すると二人の User の無効化が候補になる、完全再同期の実行である。
type runSubject struct {
	*ingestion
	ad *connector
	id string
	// interrupted の間は候補の無効化が失敗し、承認が途中で止まる。
	interrupted bool
}

const recordedBatch = "recorded"

func newRunSubject(t *testing.T) *runSubject {
	t.Helper()
	s := &runSubject{}
	s.ingestion = newIngestion(t, func(inner directoryports.UserLifecycle) directoryports.UserLifecycle {
		return interceptedLifecycle{UserLifecycle: inner, disable: func(ctx context.Context, tenantID, userID string, disabled bool, now time.Time) (bool, error) {
			if s.interrupted {
				return false, errors.New("injected lifecycle failure")
			}
			return inner.SetUserDisabled(ctx, tenantID, userID, disabled, now)
		}}
	})
	s.ad = s.enrolled()
	seed := s.startRun(s.ad, "incremental")
	s.apply(s.ad, seed, "seed", person("a", "missing-a"), person("b", "missing-b"))
	expectStatus(t, s.complete(s.ad, seed, 2), http.StatusOK, "")
	s.id = s.startRun(s.ad, "full")
	s.apply(s.ad, s.id, recordedBatch, person("c", "seen-c"))
	return s
}

func (s *runSubject) read(t *testing.T) runJSON {
	t.Helper()
	rec := s.do(request{method: http.MethodGet, path: s.path(""), admin: "admin"})
	expectStatus(t, rec, http.StatusOK, "")
	return decodeBody[runJSON](t, rec)
}

func (s *runSubject) path(action string) string {
	return "/api/admin/v1/directory-connectors/" + s.ad.id + "/ingestion-runs/" + s.id + action
}

func (s *runSubject) decide(action string) *httptest.ResponseRecorder {
	return s.do(request{method: http.MethodPost, path: s.path(action), admin: "admin"})
}

func (s *runSubject) start() *httptest.ResponseRecorder {
	return s.do(request{method: http.MethodPost, path: "/directory-connector/v1/ingestion-runs", body: map[string]any{"mode": "full"}, connector: s.ad})
}

// finish は、候補の数のしきい値を count にしてから、記録した項目数で完了を報告する。
func (s *runSubject) finish(t *testing.T, count int) *httptest.ResponseRecorder {
	t.Helper()
	expectStatus(t, s.do(request{
		method: http.MethodPut, path: "/api/admin/v1/directory-connectors/" + s.ad.id + "/deletion-thresholds", admin: "admin",
		body: map[string]any{"accidental_deletion_count_threshold": count, "accidental_deletion_percent_threshold": 100},
	}), http.StatusOK, "")
	return s.complete(s.ad, s.id, s.read(t).Counts.Items)
}

// interrupt は、候補の無効化が失敗して途中で止まる承認を起こす。
func (s *runSubject) interrupt(t *testing.T) {
	t.Helper()
	s.interrupted = true
	defer func() { s.interrupted = false }()
	expectStatus(t, s.decide("/approve"), http.StatusInternalServerError, "")
}

func (s *runSubject) Seed(t *testing.T, state string) {
	t.Helper()
	switch state {
	case "Running":
	case "AwaitingApproval", "Applying", "Discarded":
		expectStatus(t, s.finish(t, 1), http.StatusOK, "")
		switch state {
		case "Applying":
			s.interrupt(t)
		case "Discarded":
			expectStatus(t, s.decide("/discard"), http.StatusOK, "")
		}
	case "Completed":
		expectStatus(t, s.finish(t, 2), http.StatusOK, "")
	case "Superseded":
		expectStatus(t, s.start(), http.StatusCreated, "")
	default:
		t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
	}
}

func (s *runSubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	var rec *httptest.ResponseRecorder
	switch cell.Operation + "/" + cell.Outcome.Condition {
	case "Connector による取り込みの実行の開始/":
		rec = s.start()
	case "Connector による User か Group のバッチの送信/", "Connector による User か Group のバッチの送信/新しいバッチ":
		rec = s.sendBatch(s.ad, s.id, uuid.NewV4().String(), person("c", "seen-c"))
	case "Connector による User か Group のバッチの送信/記録済みの同一バッチ":
		rec = s.sendBatch(s.ad, s.id, recordedBatch, person("c", "seen-c"))
	case "Connector による取り込みの実行の完了/", "Connector による取り込みの実行の完了/項目数一致、増分かしきい値以内":
		rec = s.finish(t, 2)
	case "Connector による取り込みの実行の完了/項目数一致、しきい値超過":
		rec = s.finish(t, 1)
	case "Connector による取り込みの実行の完了/項目数不一致":
		rec = s.complete(s.ad, s.id, s.read(t).Counts.Items+1)
	case "管理者による保留した無効化の承認/":
		// 承認を待つ実行は、同じ要求の中で Applying を経て Completed まで進む。適用を途中で止めて Applying を観測する。
		if cell.Outcome.Kind == testing_statematrix.Transition {
			s.interrupt(t)
			return testing_statematrix.Observation{State: testing_statematrix.StateName(s.read(t).Status)}
		}
		rec = s.decide("/approve")
	case "管理者による保留した無効化の承認/全候補を処理":
		rec = s.decide("/approve")
	case "管理者による保留した無効化の承認/未完了なら再開":
		s.interrupt(t)
		return testing_statematrix.Observation{State: testing_statematrix.StateName(s.read(t).Status)}
	case "管理者による保留した無効化の破棄/":
		rec = s.decide("/discard")
	default:
		t.Fatalf("表の %s を起こす方法をテストが知らない", cell)
	}
	refusal := ""
	if rec.Code >= http.StatusBadRequest {
		problem, _ := decodeBody[map[string]any](t, rec)["type"].(string)
		refusal = strconv.Itoa(rec.Code) + " " + strings.TrimPrefix(problem, "urn:idmagic:error:")
	}
	return testing_statematrix.Observation{State: testing_statematrix.StateName(s.read(t).Status), Refusal: refusal}
}
