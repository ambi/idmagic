package usecases

// 同意の状態遷移表から予測し、認可での同意、撤回、期限切れの結果と比べる。

import (
	"testing"
	"time"

	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/testing_statematrix"
)

//spec:covers REQ-OAUTH2-032: ConsentLifecycle の表のすべてのセルと乱数の操作列で、同意、撤回、期限切れの後の状態が表の予測と一致すること。
func TestConsentLifecycleFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "../../../testdata/ConsentLifecycle.statemachine.json", Seed: 11214, Labels: true,
		New: func(t *testing.T) testing_statematrix.Subject {
			t.Helper()
			deps, _, _ := seededConsentQuota(t)
			return &consentSubject{deps: deps, now: time.Date(2025, 7, 5, 12, 0, 0, 0, time.UTC)}
		},
	}.Check(t)
}

type consentSubject struct {
	deps ConsentDeps
	now  time.Time
}

func (s *consentSubject) grant(t *testing.T) {
	t.Helper()
	if _, err := GrantConsent(tenantContext(quotaTenantID), s.deps, quotaTenantID, ConsentGrant{
		UserID: pgstore.ID("user-1"), ClientID: "client-1", Scopes: []string{"openid"},
	}, s.now); err != nil {
		t.Fatal(err)
	}
}

func (s *consentSubject) revoke(t *testing.T) {
	t.Helper()
	if err := RevokeConsent(tenantContext(quotaTenantID), s.deps, pgstore.ID("user-1"), pgstore.ID("user-1"), "client-1", s.now); err != nil {
		t.Fatal(err)
	}
}

func (s *consentSubject) Seed(t *testing.T, state string) {
	t.Helper()
	s.grant(t)
	switch state {
	case "Granted":
	case "Revoked":
		s.revoke(t)
	case "Expired":
		s.now = s.now.Add(ConsentLifetime)
	default:
		t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
	}
}

func (s *consentSubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	if cell.Outcome.Condition != "" {
		t.Fatalf("表の条件 %q を作る方法をテストが知らない", cell.Outcome.Condition)
	}
	switch cell.Operation {
	case "認可での同意":
		s.grant(t)
	case "同意の撤回":
		s.revoke(t)
	case "有効期間の経過":
		s.now = s.now.Add(ConsentLifetime)
	default:
		t.Fatalf("表の操作 %q を起こす方法をテストが知らない", cell.Operation)
	}
	consent, err := GetConsent(tenantContext(quotaTenantID), s.deps, pgstore.ID("user-1"), "client-1")
	if err != nil {
		t.Fatal(err)
	}
	return testing_statematrix.Observation{State: testing_statematrix.StateName(consent.StateAt(s.now))}
}
