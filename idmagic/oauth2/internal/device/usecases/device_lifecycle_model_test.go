package usecases

// デバイスコードの状態遷移表から予測し、承認、拒否、交換、期限切れの結果と比べる。

import (
	"testing"
	"time"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	deviceports "github.com/ambi/idmagic/idmagic/oauth2/internal/device/ports"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/testing_statematrix"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

//spec:covers REQ-OAUTH2-027: DeviceCodeFlow の表のすべてのセルと乱数の操作列で、承認、拒否、交換、期限切れの結果と状態が表の予測と一致すること。
func TestDeviceCodeFlowFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "../../../testdata/DeviceCodeFlow.statemachine.json", Seed: 11210, Labels: true,
		Then: map[string]string{"同じ要求で続けて承認する": "承認", "同じ要求で続けて拒否する": "拒否"},
		New:  func(t *testing.T) testing_statematrix.Subject { t.Helper(); return newDeviceSubject(t) },
	}.Check(t)
}

type deviceSubject struct {
	deviceFixture
	gate deviceports.ApplicationGate
	auth *DeviceAuthorizationResponse
	now  time.Time
}

func newDeviceSubject(t *testing.T) *deviceSubject {
	t.Helper()
	s := &deviceSubject{deviceFixture: newDeviceFixture(t), gate: allowingGate(t), now: time.Now().UTC().Truncate(time.Second)}
	auth, err := RequestDeviceAuthorization(testing_tenant.Default(t.Context()), s.requestDeps, DeviceAuthorizationInput{ClientID: "device-client", Scope: "openid"}, s.now)
	if err != nil {
		t.Fatal(err)
	}
	s.auth = auth
	return s
}

// change は、保存した記録をテストの準備として書き換える。
func (s *deviceSubject) change(t *testing.T, change func(*oauthdomain.DeviceAuthorization)) {
	t.Helper()
	if _, err := s.deps.DeviceCodeStore.Update(testing_tenant.Default(t.Context()), oauthdomain.HashDeviceCode(s.auth.DeviceCode),
		func(latest *oauthdomain.DeviceAuthorization) (*oauthdomain.DeviceAuthorization, error) {
			change(latest)
			return latest, nil
		}); err != nil {
		t.Fatal(err)
	}
}

func (s *deviceSubject) approve(t *testing.T) error {
	t.Helper()
	_, err := ApproveUserCode(testing_tenant.Default(t.Context()), s.verifyDeps, s.gate, ApproveUserCodeInput{
		UserCode: s.auth.UserCode, Authn: &authdomain.AuthenticationContext{UserID: pgstore.ID("user")},
	}, s.now)
	return err
}

func (s *deviceSubject) deny(t *testing.T) error {
	t.Helper()
	return DenyUserCode(testing_tenant.Default(t.Context()), s.verifyDeps, s.auth.UserCode, pgstore.ID("user"), s.now)
}

func (s *deviceSubject) exchange(t *testing.T) error {
	t.Helper()
	_, err := ExchangeDeviceCode(testing_tenant.Default(t.Context()), s.deps, ExchangeDeviceCodeInput{ClientID: "device-client", DeviceCode: s.auth.DeviceCode}, s.now)
	return err
}

func (s *deviceSubject) Seed(t *testing.T, state string) {
	t.Helper()
	var err error
	switch state {
	case "Issued":
	case "UserCodeEntered":
		s.change(t, func(rec *oauthdomain.DeviceAuthorization) { rec.State = spec.DeviceFlowUserCodeEntered })
	case "Approved":
		err = s.approve(t)
	case "Denied":
		err = s.deny(t)
	case "Exchanged":
		if err = s.approve(t); err == nil {
			err = s.exchange(t)
		}
	case "Expired":
		s.expire()
	default:
		t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func (s *deviceSubject) expire() { s.now = s.now.Add(time.Duration(s.auth.ExpiresIn) * time.Second) }

func (s *deviceSubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	switch cell.Outcome.Condition {
	case "", "同じ要求で続けて承認する", "同じ要求で続けて拒否する":
	case "間隔を守った":
		s.change(t, func(rec *oauthdomain.DeviceAuthorization) { rec.LastPolledAt = nil })
	case "間隔より短い":
		s.change(t, func(rec *oauthdomain.DeviceAuthorization) { rec.LastPolledAt = &s.now })
	default:
		t.Fatalf("表の条件 %q を作る方法をテストが知らない", cell.Outcome.Condition)
	}
	before := s.state(t)
	var err error
	switch cell.Operation {
	case "承認":
		err = s.approve(t)
	case "拒否":
		err = s.deny(t)
	case "トークンの交換":
		err = s.exchange(t)
	case "有効期間の経過":
		// Denied と Exchanged は期限で変わらない。応答に使う理由を保ったまま時間だけが過ぎる場合は、期限の判定が先に
		// 答えを決めるので、表が述べる期限内の応答を続けて確かめられるよう、時刻を進めない。
		if before != "Denied" && before != "Exchanged" {
			s.expire()
		}
	default:
		t.Fatalf("表の操作 %q を起こす方法をテストが知らない", cell.Operation)
	}
	refusal := ""
	if err != nil {
		code := oauthErrorCode(err)
		if code == "" {
			t.Fatal(err)
		}
		refusal = "400 " + code
	}
	return testing_statematrix.Observation{State: s.state(t), Refusal: refusal}
}

// state は、期限切れを保存せずに判定する記録の状態を、表の名前で返す。
func (s *deviceSubject) state(t *testing.T) string {
	t.Helper()
	rec, err := s.deps.DeviceCodeStore.FindByDeviceCodeHash(testing_tenant.Default(t.Context()), oauthdomain.HashDeviceCode(s.auth.DeviceCode))
	if err != nil || rec == nil {
		t.Fatalf("FindByDeviceCodeHash = (%v, %v)", rec, err)
	}
	if oauthdomain.IsDeviceExpired(rec, s.now) {
		return "Expired"
	}
	return testing_statematrix.StateName(rec.State)
}
