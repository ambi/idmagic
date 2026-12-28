package usecases_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"

	negotiatedomain "github.com/ambi/idmagic/idmagic/authentication/internal/negotiate/domain"
	negotiateports "github.com/ambi/idmagic/idmagic/authentication/internal/negotiate/ports"
	negotiateusecases "github.com/ambi/idmagic/idmagic/authentication/internal/negotiate/usecases"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

type verifier struct {
	value negotiateports.Verified
	err   error
}

func (v verifier) Verify(context.Context, negotiatedomain.Config, []byte, string) (negotiateports.Verified, error) {
	return v.value, v.err
}

type users struct{ user *userdomain.User }

func (u users) FindBySub(context.Context, string) (*userdomain.User, error) { return u.user, nil }

type failedReplay struct{}

//spec:covers REQ-AUTHENTICATION-042: SID 対応は明示的な対応に次ぐ経路であり、realm と Connector とテナントを限定して Active User だけを受理する。
func TestDirectorySIDAuthentication(t *testing.T) {
	const sid = "S-1-5-21-1-2-3-1000"
	const connector = "00000000-0000-0000-0000-000000000123"
	for _, tc := range []struct {
		name, principal, realm, ticketSID, mappedID string
		status                                      idmdomain.UserStatus
		wantLookup, wantSuccess                     bool
	}{
		{"directory", "alice", "EXAMPLE.COM", sid, "id", idmdomain.UserStatusActive, true, true},
		{"manual", "manual", "EXAMPLE.COM", sid, "", idmdomain.UserStatusActive, false, true},
		{"missing PAC", "alice", "EXAMPLE.COM", "", "id", idmdomain.UserStatusActive, false, false},
		{"unknown SID", "alice", "EXAMPLE.COM", sid, "", idmdomain.UserStatusActive, true, false},
		{"other realm", "alice", "OTHER.COM", sid, "id", idmdomain.UserStatusActive, false, false},
		{"disabled", "alice", "EXAMPLE.COM", sid, "id", idmdomain.UserStatusDisabled, true, false},
		{"pending deletion", "alice", "EXAMPLE.COM", sid, "id", idmdomain.UserStatusPendingDeletion, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := negotiatedomain.Config{TenantID: pgstore.ID("tenant-a"), Realm: "EXAMPLE.COM", ServicePrincipal: "HTTP/sso.example.com", KeytabFile: "keytab", CertificateFile: "tls", DirectoryConnectorID: connector, Bindings: []negotiatedomain.Binding{{Principal: "manual", UserID: "id"}}}
			v := verifier{value: negotiateports.Verified{Principal: negotiatedomain.Principal{Realm: tc.realm, Name: tc.principal}, UserSID: tc.ticketSID, ReplayID: "authenticator"}}
			u := users{&userdomain.User{ID: "id", TenantID: pgstore.ID("tenant-a"), Lifecycle: userdomain.UserLifecycle{Status: tc.status}}}
			called := false
			lookup := func(_ context.Context, tenantID, connectorID, userSID string) (string, error) {
				called = true
				if tenantID != pgstore.ID("tenant-a") || connectorID != connector || userSID != sid {
					t.Fatalf("lookup scope %q %q %q", tenantID, connectorID, userSID)
				}
				return tc.mappedID, nil
			}
			s, err := negotiateusecases.New([]negotiatedomain.Config{config}, v, pgstore.NewFederationReplayStore(t), u, lookup)
			if err != nil {
				t.Fatal(err)
			}
			user, _, err := s.Authenticate(t.Context(), pgstore.ID("tenant-a"), []byte("ticket"), "", time.Now(), func(spec.DomainEvent) {})
			if called != tc.wantLookup || (err == nil && user != nil) != tc.wantSuccess {
				t.Fatalf("lookup=%v user=%+v err=%v", called, user, err)
			}
		})
	}
}

func (failedReplay) Reserve(context.Context, string, string, time.Time, time.Duration) (bool, error) {
	return false, errors.New("store unavailable")
}

//spec:covers REQ-AUTHENTICATION-042: 共有ストア障害を再送なしと誤認せず、User を成功として返さない。
func TestReplayStoreFailureFailsClosed(t *testing.T) {
	config := negotiatedomain.Config{TenantID: pgstore.ID("tenant-a"), Realm: "EXAMPLE.COM", ServicePrincipal: "HTTP/sso.example.com", KeytabFile: "keytab", CertificateFile: "tls", Bindings: []negotiatedomain.Binding{{Principal: "alice", UserID: "id"}}}
	v := verifier{value: negotiateports.Verified{Principal: negotiatedomain.Principal{Realm: "EXAMPLE.COM", Name: "alice"}, ReplayID: "authenticator"}}
	u := users{&userdomain.User{ID: "id", TenantID: pgstore.ID("tenant-a"), Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}}}
	s, err := negotiateusecases.New([]negotiatedomain.Config{config}, v, failedReplay{}, u)
	if err != nil {
		t.Fatal(err)
	}
	var events []string
	user, _, err := s.Authenticate(context.Background(), pgstore.ID("tenant-a"), []byte("ticket"), "", time.Now(), func(event spec.DomainEvent) { events = append(events, event.EventType()) })
	if user != nil || err == nil || len(events) != 1 || events[0] != "NegotiateAuthRejected" {
		t.Fatalf("user=%+v err=%v events=%v", user, err, events)
	}
}

//spec:covers REQ-AUTHENTICATION-042: 別プロセス相当の Service から共有ストアへ同じ authenticator を予約しても一度だけ受理する。
func TestSharedReplayReservationSurvivesServiceReconstruction(t *testing.T) {
	config := negotiatedomain.Config{TenantID: pgstore.ID("tenant-a"), Realm: "EXAMPLE.COM", ServicePrincipal: "HTTP/sso.example.com", KeytabFile: "keytab", CertificateFile: "tls", Bindings: []negotiatedomain.Binding{{Principal: "alice", UserID: "id"}}}
	v := verifier{value: negotiateports.Verified{Principal: negotiatedomain.Principal{Realm: "EXAMPLE.COM", Name: "alice"}, ReplayID: "authenticator"}}
	u := users{&userdomain.User{ID: "id", TenantID: pgstore.ID("tenant-a"), Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}}}
	replay := pgstore.NewFederationReplayStore(t)
	var events []string
	emit := func(event spec.DomainEvent) { events = append(events, event.EventType()) }
	first, err := negotiateusecases.New([]negotiatedomain.Config{config}, v, replay, u)
	if err != nil {
		t.Fatal(err)
	}
	accepted, _, err := first.Authenticate(context.Background(), pgstore.ID("tenant-a"), []byte("token"), "192.0.2.1", time.Now(), emit)
	if err != nil || accepted == nil {
		t.Fatalf("user=%+v err=%v", accepted, err)
	}
	second, err := negotiateusecases.New([]negotiatedomain.Config{config}, v, replay, u)
	if err != nil {
		t.Fatal(err)
	}
	if accepted, _, err := second.Authenticate(context.Background(), pgstore.ID("tenant-a"), []byte("token"), "192.0.2.1", time.Now(), emit); !errors.Is(err, negotiateusecases.ErrRejected) || accepted != nil {
		t.Fatalf("replay user=%+v err=%v", accepted, err)
	}
	if len(events) != 1 || events[0] != "NegotiateAuthRejected" {
		t.Fatalf("events=%v", events)
	}
}

//spec:covers REQ-AUTHENTICATION-042: 検証失敗、未登録の名前、別 realm、無効と別テナントの User を拒否し、成功として返さない。
func TestRefusedPrincipalNeverResolvesAUser(t *testing.T) {
	for _, tc := range []struct {
		name, principal, realm, tenant string
		status                         idmdomain.UserStatus
		verifyErr                      error
	}{
		{"unmapped", "bob", "EXAMPLE.COM", pgstore.ID("tenant-a"), idmdomain.UserStatusActive, nil},
		{"wrong-realm", "alice", "OTHER.COM", pgstore.ID("tenant-a"), idmdomain.UserStatusActive, nil},
		{"disabled", "alice", "EXAMPLE.COM", pgstore.ID("tenant-a"), idmdomain.UserStatusDisabled, nil},
		{"cross-tenant", "alice", "EXAMPLE.COM", "other", idmdomain.UserStatusActive, nil},
		{"bad-ticket", "alice", "EXAMPLE.COM", pgstore.ID("tenant-a"), idmdomain.UserStatusActive, errors.New("invalid ticket")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := negotiatedomain.Config{TenantID: pgstore.ID("tenant-a"), Realm: "EXAMPLE.COM", ServicePrincipal: "HTTP/sso.example.com", KeytabFile: "keytab", CertificateFile: "tls", Bindings: []negotiatedomain.Binding{{Principal: "alice", UserID: "id"}}}
			v := verifier{value: negotiateports.Verified{Principal: negotiatedomain.Principal{Realm: tc.realm, Name: tc.principal}, ReplayID: "authenticator"}, err: tc.verifyErr}
			u := users{&userdomain.User{ID: "id", TenantID: tc.tenant, Lifecycle: userdomain.UserLifecycle{Status: tc.status}}}
			s, err := negotiateusecases.New([]negotiatedomain.Config{config}, v, pgstore.NewFederationReplayStore(t), u)
			if err != nil {
				t.Fatal(err)
			}
			var events []string
			user, _, err := s.Authenticate(context.Background(), pgstore.ID("tenant-a"), []byte("ticket"), "192.0.2.1", time.Now(), func(event spec.DomainEvent) { events = append(events, event.EventType()) })
			if user != nil || !errors.Is(err, negotiateusecases.ErrRejected) || len(events) != 1 || events[0] != "NegotiateAuthRejected" {
				t.Fatalf("user=%+v err=%v events=%v", user, err, events)
			}
		})
	}
}

//spec:covers REQ-AUTHENTICATION-042: AES でないチケットの拒否を、一般のチケットの失敗と区別した reason の encryption で監査に残す。
func TestAuthenticateReportsUnsupportedEncryption(t *testing.T) {
	config := negotiatedomain.Config{TenantID: pgstore.ID("tenant-a"), Realm: "EXAMPLE.COM", ServicePrincipal: "HTTP/sso.example.com", KeytabFile: "keytab", CertificateFile: "tls", Bindings: []negotiatedomain.Binding{{Principal: "alice", UserID: "id"}}}
	u := users{&userdomain.User{ID: "id", TenantID: pgstore.ID("tenant-a"), Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}}}
	for _, tc := range []struct {
		name   string
		err    error
		reason string
	}{
		{"rc4", fmt.Errorf("etype 23: %w", negotiateports.ErrUnsupportedEncryption), "encryption"},
		{"other", errors.New("negotiate: AP_REQ validation failed"), "ticket"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := negotiateusecases.New([]negotiatedomain.Config{config}, verifier{err: tc.err}, pgstore.NewFederationReplayStore(t), u)
			if err != nil {
				t.Fatal(err)
			}
			var events []spec.DomainEvent
			user, _, err := s.Authenticate(context.Background(), pgstore.ID("tenant-a"), []byte("ticket"), "", time.Now(), func(event spec.DomainEvent) { events = append(events, event) })
			if user != nil || !errors.Is(err, negotiateusecases.ErrRejected) || len(events) != 1 {
				t.Fatalf("user=%+v err=%v events=%v", user, err, events)
			}
			rejected, ok := events[0].(*negotiateusecases.Rejected)
			if !ok || rejected.Reason != tc.reason {
				t.Fatalf("event=%+v, want reason %s", events[0], tc.reason)
			}
		})
	}
}
