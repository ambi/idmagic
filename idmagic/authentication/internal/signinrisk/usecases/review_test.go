package usecases_test

import (
	"context"
	"errors"
	"testing"
	"unicode/utf8"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	signinriskports "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/ports"
	signinriskusecases "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/usecases"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
)

var mediumRisk = authdomain.SignInRisk{Level: policydomain.SignInRiskMedium, Signals: []string{authdomain.SignalUnfamiliarDevice}}

func onlyRecord(t *testing.T, repo signinriskports.Repository) signinriskports.RiskySignIn {
	t.Helper()
	rows, err := repo.ListPage(context.Background(), signinriskports.RiskySignInFilter{TenantID: tenantID}, nil, 10)
	if err != nil || len(rows) != 1 {
		t.Fatalf("records = %d, %v, want 1", len(rows), err)
	}
	return rows[0]
}

type failingRecord struct{ signinriskports.Repository }

func (failingRecord) Record(context.Context, signinriskports.RiskySignIn) error {
	return errors.New("store down")
}

//spec:covers REQ-AUTHENTICATION-047: none のサインインは記録せず、不正な UTF-8 の User-Agent でも記録し、記録の失敗でもイベントを残す。
func TestDetectedRecordsARiskySignIn(t *testing.T) {
	ctx := context.Background()
	repo := newRepository(t)
	deps := signinriskusecases.Deps{Repo: repo}
	deps.Detected(ctx, attempt("d", "203.0.113.1"), pgstore.ID("s1"), authdomain.SignInRisk{Level: policydomain.SignInRiskNone}, now)
	risky := attempt("d", "203.0.113.1")
	risky.UserAgent = "UA\xff"
	deps.Detected(ctx, risky, pgstore.ID("s2"), mediumRisk, now)
	if got := onlyRecord(t, repo); got.SessionID != pgstore.ID("s2") || got.State != signinriskports.Unreviewed || !utf8.ValidString(got.UserAgent) ||
		got.Hashes.Device == "" || got.Hashes.Network == "" {
		t.Fatalf("record = %+v", got)
	}

	var events []spec.DomainEvent
	failing := signinriskusecases.Deps{Repo: failingRecord{repo}, Emit: func(e spec.DomainEvent) { events = append(events, e) }}
	failing.Detected(ctx, risky, pgstore.ID("s3"), mediumRisk, now)
	if len(events) != 1 {
		t.Fatalf("events = %d, want the detection even when the record fails", len(events))
	}
}

//spec:covers REQ-AUTHENTICATION-050: 失効に失敗した侵害の確認は状態もイベントも変えず、やり直せる。確認済みなら失効もやり直さない。
func TestConfirmCompromisedCommitsOnlyAfterAccessHasEnded(t *testing.T) {
	ctx := context.Background()
	repo := newRepository(t)
	var events []spec.DomainEvent
	deps := signinriskusecases.Deps{Repo: repo, Emit: func(e spec.DomainEvent) { events = append(events, e) }}
	deps.Detected(ctx, attempt("d", "203.0.113.1"), pgstore.ID("s1"), mediumRisk, now)
	deps.RememberCompletion(ctx, attempt("d", "203.0.113.1"), now)
	id := onlyRecord(t, repo).ID
	events = nil

	failure := errors.New("revocation failed")
	calls := 0
	endAccess := func(result error) func(context.Context, signinriskports.RiskySignIn) error {
		return func(_ context.Context, signIn signinriskports.RiskySignIn) error {
			calls++
			if signIn.SessionID != pgstore.ID("s1") {
				t.Errorf("session = %q, want s1", signIn.SessionID)
			}
			return result
		}
	}
	if _, err := deps.ConfirmCompromised(ctx, tenantID, id, pgstore.ID("admin"), now, endAccess(failure)); !errors.Is(err, failure) {
		t.Fatalf("err = %v, want the revocation failure", err)
	}
	if got := onlyRecord(t, repo); got.State != signinriskports.Unreviewed || len(events) != 0 {
		t.Fatalf("after failure: %+v, %d events", got, len(events))
	}
	if risk, err := deps.Assess(ctx, attempt("d", "203.0.113.1"), now); err != nil || risk.Level != policydomain.SignInRiskNone {
		t.Fatalf("after failure the device must stay familiar: %+v, %v", risk, err)
	}
	for range 2 {
		got, err := deps.ConfirmCompromised(ctx, tenantID, id, pgstore.ID("admin"), now, endAccess(nil))
		if err != nil || got.State != signinriskports.ConfirmedCompromised {
			t.Fatalf("confirm = %+v, %v", got, err)
		}
	}
	if calls != 2 || len(events) != 1 {
		t.Fatalf("calls = %d, events = %d, want one retry and one event", calls, len(events))
	}
	if _, err := deps.ConfirmCompromised(ctx, pgstore.ID("tenant-b"), id, pgstore.ID("admin"), now, endAccess(nil)); !errors.Is(err, signinriskusecases.ErrRiskySignInNotFound) || calls != 2 {
		t.Fatalf("other tenant = %v, calls = %d, want not found without ending access", err, calls)
	}
}
