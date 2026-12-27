package usecases

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/application"
	"github.com/jackc/pgx/v5"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	deviceports "github.com/ambi/idmagic/idmagic/oauth2/internal/device/ports"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

// interleavingStore は、デバイスコードによる最初の読み出しを返す直前に between を一度だけ実行し、
// ポーリングが記録を読んでから書くまでの間に別の操作を確定させる。
type interleavingStore struct {
	oauthports.DeviceCodeStore
	between func()
}

func (s *interleavingStore) FindByDeviceCodeHash(ctx context.Context, hash string) (*oauthdomain.DeviceAuthorization, error) {
	rec, err := s.DeviceCodeStore.FindByDeviceCodeHash(ctx, hash)
	if between := s.between; between != nil {
		s.between = nil
		between()
	}
	return rec, err
}

// interleavingGate は、関門の評価の間に during を一度だけ実行してから評価を委ねる。
type interleavingGate struct {
	deviceports.ApplicationGate
	during func()
}

func (g *interleavingGate) EvaluateApplicationAccess(ctx context.Context, tenantID string, protocol appdomain.ApplicationProtocolType, clientID, userID string, authn policydomain.SignInAuthentication, clientIP string) (appdomain.ApplicationAccessDecision, error) {
	if during := g.during; during != nil {
		g.during = nil
		during()
	}
	return g.ApplicationGate.EvaluateApplicationAccess(ctx, tenantID, protocol, clientID, userID, authn, clientIP)
}

// newApplicationModule は、クライアントを Application へ結ぶ本番の保存先を作る。
func newApplicationModule(t *testing.T) application.Module {
	t.Helper()
	unused := func(context.Context, pgx.Tx, string, string, string) error {
		return errors.New("デバイスフローのテストでは使わない")
	}
	return application.NewPostgresModule(pgstore.DB(t), application.ProtocolLinkers{
		OIDC: pgstore.LinkApplicationInTx, SAML: unused, WsFed: unused,
	})
}

func allowingGate(t *testing.T) deviceports.ApplicationGate {
	t.Helper()
	return newApplicationModule(t).Gate(nil, nil, nil, nil)
}

func approveAt(t *testing.T, f deviceFixture, auth *DeviceAuthorizationResponse, at time.Time) error {
	t.Helper()
	_, err := ApproveUserCode(testing_tenant.Default(context.Background()), f.verifyDeps, allowingGate(t), ApproveUserCodeInput{UserCode: auth.UserCode, Authn: &authdomain.AuthenticationContext{UserID: pgstore.ID("user")}}, at)
	return err
}

func denyAt(t *testing.T, f deviceFixture, auth *DeviceAuthorizationResponse, at time.Time) error {
	t.Helper()
	return DenyUserCode(testing_tenant.Default(context.Background()), f.verifyDeps, auth.UserCode, pgstore.ID("user"), at)
}

func pollAt(t *testing.T, f deviceFixture, auth *DeviceAuthorizationResponse, at time.Time) error {
	t.Helper()
	_, err := ExchangeDeviceCode(testing_tenant.Default(context.Background()), f.deps, ExchangeDeviceCodeInput{ClientID: "device-client", DeviceCode: auth.DeviceCode}, at)
	return err
}

func eventTypes(events []spec.DomainEvent, eventType string) int {
	n := 0
	for _, e := range events {
		if e.EventType() == eventType {
			n++
		}
	}
	return n
}

//spec:covers REQ-OAUTH2-027: ポーリングが記録を読んだ後に確定した承認、拒否、交換、別のポーリングを書き戻さず、応答は最新の状態に従い、トークンを一度だけ発行する。
func TestExchangeDeviceCodeDecidesOnTheLatestRecord(t *testing.T) {
	cases := []struct {
		name         string
		pollAfter    time.Duration
		between      func(t *testing.T, f deviceFixture, auth *DeviceAuthorizationResponse, at time.Time) error
		wantBetween  string
		wantError    string
		wantState    spec.DeviceCodeFlowState
		wantInterval int
		wantIssued   int
	}{
		{
			name: "approval", pollAfter: 5 * time.Second, between: approveAt,
			wantState: spec.DeviceFlowExchanged, wantInterval: 5, wantIssued: 1,
		},
		{
			name: "denial", pollAfter: 5 * time.Second, between: denyAt,
			wantError: "access_denied", wantState: spec.DeviceFlowDenied, wantInterval: 5,
		},
		{
			name: "exchange", pollAfter: 5 * time.Second,
			between: func(t *testing.T, f deviceFixture, auth *DeviceAuthorizationResponse, at time.Time) error {
				t.Helper()
				if err := approveAt(t, f, auth, at); err != nil {
					return err
				}
				return pollAt(t, f, auth, at)
			},
			wantError: "invalid_grant", wantState: spec.DeviceFlowExchanged, wantInterval: 5, wantIssued: 1,
		},
		{
			name: "another fast poll", pollAfter: time.Second, between: pollAt, wantBetween: "slow_down",
			wantError: "slow_down", wantState: spec.DeviceFlowIssued, wantInterval: 15,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := testing_tenant.Default(context.Background())
			f := newDeviceFixture(t)
			var events []spec.DomainEvent
			f.deps.Emit = func(e spec.DomainEvent) { events = append(events, e) }
			t0 := time.Now().UTC().Truncate(time.Microsecond)
			auth, err := RequestDeviceAuthorization(ctx, f.requestDeps, DeviceAuthorizationInput{ClientID: "device-client", Scope: "openid"}, t0)
			if err != nil {
				t.Fatal(err)
			}
			input := ExchangeDeviceCodeInput{ClientID: "device-client", DeviceCode: auth.DeviceCode}
			if _, err := ExchangeDeviceCode(ctx, f.deps, input, t0); oauthErrorCode(err) != "authorization_pending" {
				t.Fatalf("first poll: %v", err)
			}
			polled := t0.Add(tc.pollAfter)
			store := &interleavingStore{DeviceCodeStore: f.deps.DeviceCodeStore}
			store.between = func() {
				if err := tc.between(t, f, auth, polled); oauthErrorCode(err) != tc.wantBetween || (tc.wantBetween == "" && err != nil) {
					t.Fatalf("concurrent operation: %v, want %q", err, tc.wantBetween)
				}
			}
			f.deps.DeviceCodeStore = store

			out, err := ExchangeDeviceCode(ctx, f.deps, input, polled)
			if oauthErrorCode(err) != tc.wantError || (tc.wantError == "" && (err != nil || out == nil || out.AccessToken == "")) {
				t.Fatalf("poll = (%+v, %v), want %q", out, err, tc.wantError)
			}
			rec, _ := store.DeviceCodeStore.FindByDeviceCodeHash(ctx, oauthdomain.HashDeviceCode(auth.DeviceCode))
			if rec == nil || rec.State != tc.wantState || rec.IntervalSeconds != tc.wantInterval {
				t.Fatalf("record = %+v, want state %s and interval %d", rec, tc.wantState, tc.wantInterval)
			}
			if _, err := ExchangeDeviceCode(ctx, f.deps, input, polled.Add(time.Minute)); tc.wantIssued > 0 && oauthErrorCode(err) != "invalid_grant" {
				t.Fatalf("replay: %v", err)
			}
			if got := eventTypes(events, "AccessTokenIssued"); got != tc.wantIssued {
				t.Fatalf("AccessTokenIssued = %d, want %d", got, tc.wantIssued)
			}
		})
	}
}

//spec:covers REQ-OAUTH2-027: 承認が関門を評価する間に確定したポーリングの時刻を保ち、拒否が確定していれば invalid_request で拒否して Denied を保ち、DeviceAuthorizationApproved を発行しない。
func TestApproveUserCodeDecidesOnTheLatestRecord(t *testing.T) {
	t.Run("poll during approval", func(t *testing.T) {
		ctx := testing_tenant.Default(context.Background())
		f := newDeviceFixture(t)
		t0 := time.Now().UTC().Truncate(time.Microsecond)
		auth, err := RequestDeviceAuthorization(ctx, f.requestDeps, DeviceAuthorizationInput{ClientID: "device-client"}, t0)
		if err != nil {
			t.Fatal(err)
		}
		polled := t0.Add(time.Second)
		gate := &interleavingGate{ApplicationGate: allowingGate(t), during: func() {
			if err := pollAt(t, f, auth, polled); oauthErrorCode(err) != "authorization_pending" {
				t.Fatalf("concurrent poll: %v", err)
			}
		}}
		if _, err := ApproveUserCode(ctx, f.verifyDeps, gate, ApproveUserCodeInput{UserCode: auth.UserCode, Authn: &authdomain.AuthenticationContext{UserID: pgstore.ID("user")}}, polled); err != nil {
			t.Fatal(err)
		}
		rec, _ := f.deps.DeviceCodeStore.FindByDeviceCodeHash(ctx, oauthdomain.HashDeviceCode(auth.DeviceCode))
		if rec == nil || rec.State != spec.DeviceFlowApproved || rec.UserID == nil || rec.LastPolledAt == nil || !rec.LastPolledAt.Equal(polled) {
			t.Fatalf("record = %+v, want Approved with the poll at %v", rec, polled)
		}
	})
	t.Run("denial during approval", func(t *testing.T) {
		ctx := testing_tenant.Default(context.Background())
		f := newDeviceFixture(t)
		var events []spec.DomainEvent
		f.verifyDeps.Emit = func(e spec.DomainEvent) { events = append(events, e) }
		t0 := time.Now().UTC().Truncate(time.Microsecond)
		auth, err := RequestDeviceAuthorization(ctx, f.requestDeps, DeviceAuthorizationInput{ClientID: "device-client"}, t0)
		if err != nil {
			t.Fatal(err)
		}
		gate := &interleavingGate{ApplicationGate: allowingGate(t), during: func() {
			if err := denyAt(t, f, auth, t0); err != nil {
				t.Fatalf("concurrent deny: %v", err)
			}
		}}
		_, err = ApproveUserCode(ctx, f.verifyDeps, gate, ApproveUserCodeInput{UserCode: auth.UserCode, Authn: &authdomain.AuthenticationContext{UserID: pgstore.ID("user")}}, t0)
		if oauthErrorCode(err) != "invalid_request" {
			t.Fatalf("approve after denial: %v, want invalid_request", err)
		}
		rec, _ := f.deps.DeviceCodeStore.FindByDeviceCodeHash(ctx, oauthdomain.HashDeviceCode(auth.DeviceCode))
		if rec == nil || rec.State != spec.DeviceFlowDenied || rec.UserID != nil {
			t.Fatalf("record = %+v, want Denied without a user", rec)
		}
		if got := eventTypes(events, "DeviceAuthorizationApproved"); got != 0 {
			t.Fatalf("DeviceAuthorizationApproved = %d, want 0", got)
		}
		if err := pollAt(t, f, auth, t0); oauthErrorCode(err) != "access_denied" {
			t.Fatalf("exchange after denial: %v", err)
		}
	})
}
