// Package testing_contract は、利用者のリスクの保存の共有契約である。
// メモリと PostgreSQL のアダプターが同じ契約を満たす。
package testing_contract

import (
	"reflect"
	"sync"
	"testing"
	"time"

	userriskports "github.com/ambi/idmagic/idmagic/authentication/internal/userrisk/ports"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
)

// Fixture は一つのテナントと、そのテナントの二人の User を持つ。
type Fixture struct {
	Repository    userriskports.Repository
	TenantID      string
	OtherTenantID string
	UserID        string
	OtherUserID   string
	Now           time.Time
}

func Run(t *testing.T, newFixture func(*testing.T) Fixture) {
	t.Helper()
	for _, c := range []struct {
		name  string
		check func(*testing.T, Fixture)
	}{
		{"水準の最大と理由の和", runMergesRaises},
		{"並行する記録", runKeepsConcurrentReasons},
		{"解消", runClears},
		{"完全削除", runDeletesForUser},
	} {
		t.Run(c.name, func(t *testing.T) { c.check(t, newFixture(t)) })
	}
}

func (f Fixture) risk(userID string, level policydomain.SignInRiskLevel, at time.Time, reasons ...userriskports.Reason) userriskports.UserRisk {
	return userriskports.UserRisk{TenantID: f.TenantID, UserID: userID, Level: level, Reasons: reasons, UpdatedAt: at}
}

func raise(t *testing.T, f Fixture, risk userriskports.UserRisk) *userriskports.UserRisk {
	t.Helper()
	got, err := f.Repository.Raise(t.Context(), risk)
	if err != nil {
		t.Fatalf("Raise: %v", err)
	}
	return got
}

func assertStored(t *testing.T, f Fixture, userID string, want *userriskports.UserRisk) {
	t.Helper()
	got, err := f.Repository.Find(t.Context(), f.TenantID, userID)
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("stored = %+v, want %+v", got, want)
	}
}

func runMergesRaises(t *testing.T, f Fixture) {
	t.Helper()
	assertStored(t, f, f.UserID, nil)
	first := f.risk(f.UserID, policydomain.SignInRiskHigh, f.Now, userriskports.LeakedCredentials)
	if got := raise(t, f, first); !reflect.DeepEqual(got, &first) {
		t.Fatalf("first Raise = %+v, want %+v", got, first)
	}
	later := f.Now.Add(time.Minute)
	if got := raise(t, f, f.risk(f.UserID, policydomain.SignInRiskLow, later, userriskports.LeakedCredentials)); got != nil {
		t.Fatalf("repeated Raise = %+v, want nil without a change", got)
	}
	assertStored(t, f, f.UserID, &first)

	merged := f.risk(f.UserID, policydomain.SignInRiskHigh, later, userriskports.AdminConfirmedCompromised, userriskports.LeakedCredentials)
	if got := raise(t, f, f.risk(f.UserID, policydomain.SignInRiskLow, later, userriskports.AdminConfirmedCompromised)); !reflect.DeepEqual(got, &merged) {
		t.Fatalf("merged Raise = %+v, want %+v", got, merged)
	}
	assertStored(t, f, f.UserID, &merged)

	raise(t, f, f.risk(f.OtherUserID, policydomain.SignInRiskLow, f.Now, userriskports.LeakedCredentials))
	raised := f.risk(f.OtherUserID, policydomain.SignInRiskMedium, later, userriskports.LeakedCredentials)
	if got := raise(t, f, raised); !reflect.DeepEqual(got, &raised) {
		t.Fatalf("raised level = %+v, want %+v", got, raised)
	}
}

func runKeepsConcurrentReasons(t *testing.T, f Fixture) {
	t.Helper()
	reasons := []userriskports.Reason{userriskports.AdminConfirmedCompromised, userriskports.LeakedCredentials}
	var wait sync.WaitGroup
	for _, reason := range reasons {
		wait.Go(func() {
			if _, err := f.Repository.Raise(t.Context(), f.risk(f.UserID, policydomain.SignInRiskHigh, f.Now, reason)); err != nil {
				t.Errorf("Raise: %v", err)
			}
		})
	}
	wait.Wait()
	want := f.risk(f.UserID, policydomain.SignInRiskHigh, f.Now, reasons...)
	assertStored(t, f, f.UserID, &want)
}

func runClears(t *testing.T, f Fixture) {
	t.Helper()
	risk := f.risk(f.UserID, policydomain.SignInRiskHigh, f.Now, userriskports.LeakedCredentials)
	other := f.risk(f.OtherUserID, policydomain.SignInRiskHigh, f.Now, userriskports.LeakedCredentials)
	raise(t, f, risk)
	raise(t, f, other)

	if found, err := f.Repository.Find(t.Context(), f.OtherTenantID, f.UserID); err != nil || found != nil {
		t.Fatalf("Find from another tenant = %+v err=%v, want none", found, err)
	}
	if cleared, err := f.Repository.Clear(t.Context(), f.OtherTenantID, f.UserID); err != nil || cleared != nil {
		t.Fatalf("Clear from another tenant = %+v err=%v, want none", cleared, err)
	}
	assertStored(t, f, f.UserID, &risk)

	if cleared, err := f.Repository.Clear(t.Context(), f.TenantID, f.UserID); err != nil || !reflect.DeepEqual(cleared, &risk) {
		t.Fatalf("Clear = %+v err=%v, want %+v", cleared, err, risk)
	}
	assertStored(t, f, f.UserID, nil)
	assertStored(t, f, f.OtherUserID, &other)
	if cleared, err := f.Repository.Clear(t.Context(), f.TenantID, f.UserID); err != nil || cleared != nil {
		t.Fatalf("second Clear = %+v err=%v, want none", cleared, err)
	}
}

func runDeletesForUser(t *testing.T, f Fixture) {
	t.Helper()
	other := f.risk(f.OtherUserID, policydomain.SignInRiskHigh, f.Now, userriskports.LeakedCredentials)
	raise(t, f, f.risk(f.UserID, policydomain.SignInRiskHigh, f.Now, userriskports.LeakedCredentials))
	raise(t, f, other)
	if err := f.Repository.DeleteAllForSub(t.Context(), f.UserID); err != nil {
		t.Fatalf("DeleteAllForSub: %v", err)
	}
	assertStored(t, f, f.UserID, nil)
	assertStored(t, f, f.OtherUserID, &other)
}
