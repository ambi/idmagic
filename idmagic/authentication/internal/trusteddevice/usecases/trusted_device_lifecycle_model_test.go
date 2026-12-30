package usecases

// 信頼済みデバイスの状態遷移表から予測し、ログイン、失効、資格情報の変更の結果と比べる。

import (
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/testing_statematrix"
)

//spec:covers REQ-AUTHENTICATION-026, REQ-AUTHENTICATION-028: TrustedDeviceLifecycle の表のすべてのセルと乱数の操作列で、結果、状態、イベントが表の予測と一致すること。
func TestTrustedDeviceLifecycleFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "../../../testdata/TrustedDeviceLifecycle.statemachine.json", Seed: 11220,
		New: func(t *testing.T) testing_statematrix.Subject { t.Helper(); return newTrustedDeviceSubject(t) },
	}.Check(t)
}

type trustedDeviceSubject struct {
	deps       Deps
	events     *[]spec.DomainEvent
	now        time.Time
	id, cookie string
}

func newTrustedDeviceSubject(t *testing.T) *trustedDeviceSubject {
	t.Helper()
	deps, events := testDeps(t)
	s := &trustedDeviceSubject{deps: deps, events: events, now: time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)}
	s.cookie = issue(t, deps, "otp", s.now)
	devices, err := deps.Repo.ListActiveByUser(t.Context(), testTenant, testUser, s.now)
	if err != nil || len(devices) != 1 {
		t.Fatalf("ListActiveByUser = (%v, %v)", devices, err)
	}
	s.id = devices[0].ID
	return s
}

func (s *trustedDeviceSubject) revoke(t *testing.T) {
	t.Helper()
	if err := RevokeOne(t.Context(), s.deps, testTenant, testUser, s.id, spec.TrustedDeviceSelfRevoke, s.now); err != nil {
		t.Fatal(err)
	}
}

func (s *trustedDeviceSubject) Seed(t *testing.T, state string) {
	t.Helper()
	switch state {
	case "Active":
	case "Revoked":
		s.revoke(t)
	default:
		t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
	}
}

func (s *trustedDeviceSubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	*s.events = nil
	refusal := ""
	switch cell.Operation {
	case "記憶した端末でのログイン":
		at := s.now
		switch cell.Outcome.Condition {
		case "", "期限内":
		case "期限切れ":
			at = at.Add(testMaxAge)
		default:
			t.Fatalf("表の条件 %q を作る方法をテストが知らない", cell.Outcome.Condition)
		}
		result, err := Evaluate(t.Context(), s.deps, testTenant, testUser, s.cookie, testMaxAge, at)
		if err != nil {
			t.Fatal(err)
		}
		if result.Trusted {
			s.cookie = result.RotatedCookie
		} else {
			refusal = "第二要素を求める"
		}
	case "信頼済みデバイスの失効":
		s.revoke(t)
	case "資格情報の変更":
		if err := RevokeOnCredentialChange(t.Context(), UserDeviceRevoker{Repo: s.deps.Repo}, EmitWithoutError(s.deps.Emit), testTenant, testUser, spec.TrustedDevicePasswordChange, s.now); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatalf("表の操作 %q を起こす方法をテストが知らない", cell.Operation)
	}
	device, err := s.deps.Repo.FindByID(t.Context(), testTenant, testUser, s.id)
	if err != nil || device == nil {
		t.Fatalf("FindByID = (%v, %v)", device, err)
	}
	observed := testing_statematrix.Observation{State: "Active", Refusal: refusal}
	if device.RevokedAt != nil {
		observed.State = "Revoked"
	}
	for _, event := range *s.events {
		observed.Events = append(observed.Events, event.EventType())
	}
	return observed
}
