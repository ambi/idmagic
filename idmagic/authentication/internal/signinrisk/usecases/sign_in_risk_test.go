package usecases_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	signinriskports "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/ports"
	signinriskusecases "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/usecases"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
)

var now = time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)

var (
	tenantID = pgstore.ID("tenant-a")
	aliceID  = pgstore.ID("alice")
)

func newRepository(t *testing.T) signinriskports.Repository {
	t.Helper()
	pgstore.SeedUsers(t, tenantID, aliceID)
	return pgstore.NewSignInRiskRepository(t)
}

func attempt(device, ip string) signinriskusecases.Attempt {
	return signinriskusecases.Attempt{TenantID: tenantID, UserID: aliceID, DeviceID: device, ClientIP: ip, UserAgent: "UA"}
}

//spec:covers REQ-AUTHENTICATION-046: 学習の対象の User は低にとどまり、完了したサインインの端末とネットワークは次から見慣れたものになり、別の端末と別のネットワークは medium になる。
func TestAssessLearnsFromCompletedSignIns(t *testing.T) {
	deps := signinriskusecases.Deps{Repo: newRepository(t)}
	ctx := context.Background()
	home := attempt("device-a", "203.0.113.10")

	first, err := deps.Assess(ctx, home, now)
	if err != nil || first.Level != policydomain.SignInRiskNone {
		t.Fatalf("first sign-in = (%+v, %v), want none while learning", first, err)
	}
	deps.RememberCompletion(ctx, home, now)

	sameNetwork, err := deps.Assess(ctx, attempt("device-a", "203.0.113.99"), now.Add(time.Hour))
	if err != nil || sameNetwork.Level != policydomain.SignInRiskNone {
		t.Fatalf("same /24 = (%+v, %v), want none", sameNetwork, err)
	}
	elsewhere, err := deps.Assess(ctx, attempt("", "198.51.100.7"), now.Add(time.Hour))
	if err != nil || elsewhere.Level != policydomain.SignInRiskMedium ||
		!slices.Equal(elsewhere.Signals, []string{authdomain.SignalUnfamiliarDevice, authdomain.SignalUnfamiliarNetwork}) {
		t.Fatalf("elsewhere = (%+v, %v), want medium with both signals", elsewhere, err)
	}
	stale, err := deps.Assess(ctx, attempt("device-a", "203.0.113.10"), now.Add(91*24*time.Hour))
	if err != nil || stale.Level != policydomain.SignInRiskNone || len(stale.Signals) != 0 {
		t.Fatalf("after retention = (%+v, %v), want learning again", stale, err)
	}
}

// サインインを完了しなかった試行は、端末とネットワークを見慣れたものにしない。
func TestAssessDoesNotLearnFromAssessmentAlone(t *testing.T) {
	deps := signinriskusecases.Deps{Repo: newRepository(t)}
	ctx := context.Background()
	deps.RememberCompletion(ctx, attempt("device-a", "203.0.113.10"), now)
	if _, err := deps.Assess(ctx, attempt("attacker", "198.51.100.7"), now); err != nil {
		t.Fatal(err)
	}
	again, err := deps.Assess(ctx, attempt("attacker", "198.51.100.7"), now)
	if err != nil || again.Level != policydomain.SignInRiskMedium {
		t.Fatalf("again = (%+v, %v), want still medium", again, err)
	}
}

type failingRepo struct {
	signinriskports.Repository
}

func (failingRepo) Familiarity(context.Context, string, string, signinriskports.PropertyHashes, time.Time) (signinriskports.Familiarity, error) {
	return signinriskports.Familiarity{}, errors.New("store down")
}

//spec:covers REQ-AUTHENTICATION-046: 見慣れた性質を読めない場合はエラーを返し、呼び出し元がログインを拒否する。
func TestAssessFailsWhenTheStoreIsUnavailable(t *testing.T) {
	deps := signinriskusecases.Deps{Repo: failingRepo{}}
	if _, err := deps.Assess(context.Background(), attempt("d", "203.0.113.1"), now); err == nil {
		t.Fatal("Assess must fail when familiar properties cannot be read")
	}
}

//spec:covers REQ-AUTHENTICATION-046: none 以外の水準だけを SignInRiskDetected として発行する。
func TestDetectedEmitsOnlyANonNoneRisk(t *testing.T) {
	var events []spec.DomainEvent
	deps := signinriskusecases.Deps{Emit: func(e spec.DomainEvent) { events = append(events, e) }}
	deps.Detected(context.Background(), attempt("d", "203.0.113.1"), pgstore.ID("s1"), authdomain.SignInRisk{Level: policydomain.SignInRiskNone}, now)
	deps.Detected(context.Background(), attempt("d", "203.0.113.1"), pgstore.ID("s2"), authdomain.SignInRisk{
		Level: policydomain.SignInRiskHigh, Signals: []string{authdomain.SignalIPFailureBurst},
	}, now)
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	detected, ok := events[0].(*authdomain.SignInRiskDetected)
	if !ok || detected.SessionID != pgstore.ID("s2") || detected.RiskLevel != "high" || detected.IP != "203.0.113.1" ||
		!slices.Equal(detected.RiskSignals, []string{"ip_failure_burst"}) {
		t.Fatalf("event = %+v", events[0])
	}
}
