package usecases_test

// ログアウト通知の状態遷移表から予測し、配送の試行の結果と比べる。

import (
	"errors"
	"testing"

	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	logoutports "github.com/ambi/idmagic/idmagic/oauth2/logout/ports"
	"github.com/ambi/idmagic/idmagic/shared/testing_statematrix"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

//spec:covers REQ-OAUTH2-025: LogoutNotificationLifecycle の表のすべてのセルと乱数の操作列で、配送の後の状態が表の予測と一致すること。
func TestLogoutNotificationLifecycleFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "../../../testdata/LogoutNotificationLifecycle.statemachine.json", Seed: 11216, Labels: true,
		New: func(t *testing.T) testing_statematrix.Subject {
			t.Helper()
			s := &notificationSubject{store: pgstore.NewLogoutNotificationStore(t)}
			s.id, s.job = startNotification(t, s.store, nil)
			return s
		},
	}.Check(t)
}

type notificationSubject struct {
	store logoutports.LogoutNotificationStore
	id    string
	job   *jobsdomain.Job
	sent  int
}

var errUnreachableRP = errors.New("rp is unreachable")

// attempt は配送を一度試みる。応答のエラーは、ジョブに再試行させる失敗だけである。
func (s *notificationSubject) attempt(t *testing.T, attempts int, outcome error) {
	t.Helper()
	job := *s.job
	job.Attempts = attempts
	if _, err := deliver(s.store, &job, deliverFunc(func() error { s.sent++; return outcome })); err != nil && !errors.Is(err, errUnreachableRP) {
		t.Fatal(err)
	}
}

func (s *notificationSubject) Seed(t *testing.T, state string) {
	t.Helper()
	switch state {
	case "Pending":
	case "Delivered":
		s.attempt(t, 1, nil)
	case "Failed":
		s.attempt(t, s.job.MaxAttempts, errUnreachableRP)
	default:
		t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
	}
}

func (s *notificationSubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	if cell.Operation != "ログアウトトークンの配信" {
		t.Fatalf("表の操作 %q を起こす方法をテストが知らない", cell.Operation)
	}
	before := s.sent
	switch cell.Outcome.Condition {
	case "RP が 2xx を返した":
		s.attempt(t, 1, nil)
	case "一時的に失敗し、再試行が残る":
		s.attempt(t, 1, errUnreachableRP)
	case "`max_attempts` に達した":
		s.attempt(t, s.job.MaxAttempts, errUnreachableRP)
	case "":
		// 終端の通知は、状態を変えないだけでなく、RP へも送り直さない。
		s.attempt(t, 1, nil)
		if s.sent != before {
			t.Fatal("終端の通知を RP へ送り直した")
		}
	default:
		t.Fatalf("表の条件 %q を作る方法をテストが知らない", cell.Outcome.Condition)
	}
	stored, err := s.store.FindByID(t.Context(), tenancydomain.DefaultTenantID, s.id)
	if err != nil || stored == nil {
		t.Fatalf("FindByID = (%v, %v)", stored, err)
	}
	return testing_statematrix.Observation{State: string(stored.State)}
}
