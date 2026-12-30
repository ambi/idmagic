package usecases_test

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	trusteddeviceusecases "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/usecases"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"

	webauthnpg "github.com/ambi/idmagic/idmagic/authentication/internal/webauthn/db_postgres"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	webauthnusecases "github.com/ambi/idmagic/idmagic/authentication/internal/webauthn/usecases"
	totpdomain "github.com/ambi/idmagic/idmagic/authentication/totp/domain"
	webauthndomain "github.com/ambi/idmagic/idmagic/authentication/webauthn/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

var aliceID = pgstore.ID("user-alice")

func newWebAuthnDeps(t *testing.T, rp *webauthnusecases.RelyingParty) (webauthnusecases.WebAuthnDeps, userports.UserRepository, *[]spec.DomainEvent) {
	t.Helper()
	db := pgstore.DB(t)
	userRepo := idmanagement.NewPostgresModule(db).UserRepo
	now := time.Date(2026, 7, 8, 12, 0, 0, 0, time.UTC)
	if err := testing_put.User(testing_tenant.Default(t.Context()), userRepo, &userdomain.User{
		ID: aliceID, TenantID: pgstore.DefaultTenant, PreferredUsername: "alice", PasswordHash: "unused",
		MfaEnrolled: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	var events []spec.DomainEvent
	deps := webauthnusecases.WebAuthnDeps{
		TrustedDevices: trusteddeviceusecases.UserDeviceRevoker{Repo: pgstore.NewTrustedDeviceRepository(t)},
		RP:             rp,
		UserRepo:       userRepo,
		CredentialRepo: pgstore.NewWebAuthnCredentialRepository(t),
		MfaFactorRepo:  pgstore.NewMfaFactorRepository(t),
		SessionStore:   &webauthnpg.WebAuthnSessionStore{Pool: db},
		Emit:           func(e spec.DomainEvent) { events = append(events, e) },
	}
	return deps, userRepo, &events
}

func seedCredential(t *testing.T, deps webauthnusecases.WebAuthnDeps, credentialID string) {
	t.Helper()
	ctx := testing_tenant.Default(context.Background())
	err := deps.CredentialRepo.Create(ctx, &webauthndomain.WebAuthnCredential{
		CredentialID: base64.RawURLEncoding.EncodeToString([]byte(credentialID)),
		UserID:       aliceID,
		PublicKey:    base64.RawURLEncoding.EncodeToString([]byte("cose-key")),
		Transports:   []string{"internal"},
		CreatedAt:    time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestWebAuthnUseCasesRequireConfiguration(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, _, _ := newWebAuthnDeps(t, nil) // RP=nil → 未設定
	now := time.Now()

	if _, err := webauthnusecases.StartWebAuthnRegistration(ctx, deps, aliceID); !errors.Is(err, webauthnusecases.ErrWebAuthnNotConfigured) {
		t.Fatalf("start err=%v, want ErrWebAuthnNotConfigured", err)
	}
	if err := webauthnusecases.FinishWebAuthnRegistration(ctx, deps, aliceID, []byte("{}"), nil, now); !errors.Is(err, webauthnusecases.ErrWebAuthnNotConfigured) {
		t.Fatalf("finish err=%v, want ErrWebAuthnNotConfigured", err)
	}
	if _, err := webauthnusecases.BeginWebAuthnAssertion(ctx, deps, "session-1", aliceID); !errors.Is(err, webauthnusecases.ErrWebAuthnNotConfigured) {
		t.Fatalf("begin err=%v, want ErrWebAuthnNotConfigured", err)
	}
}

func TestRemoveWebAuthnCredentialKeepsMfaWhenTotpRemains(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, userRepo, events := newWebAuthnDeps(t, nil)
	seedCredential(t, deps, "cred-1")
	secret := "JBSWY3DPEHPK3PXP"
	if err := deps.MfaFactorRepo.Create(ctx, &totpdomain.MfaFactor{
		UserID: aliceID, Type: spec.MfaFactorTOTP, Secret: &secret, CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	credID := base64.RawURLEncoding.EncodeToString([]byte("cred-1"))
	if err := webauthnusecases.RemoveWebAuthnCredential(ctx, deps, aliceID, credID, time.Now()); err != nil {
		t.Fatal(err)
	}
	stored, _ := userRepo.FindBySub(ctx, aliceID)
	if !stored.MfaEnrolled {
		t.Fatal("MfaEnrolled cleared despite remaining TOTP factor")
	}
	last := (*events)[len(*events)-1]
	if last.EventType() != "WebAuthnCredentialRemoved" {
		t.Fatalf("last event=%s, want WebAuthnCredentialRemoved", last.EventType())
	}
}

func TestRemoveLastWebAuthnCredentialClearsMfa(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, userRepo, _ := newWebAuthnDeps(t, nil)
	seedCredential(t, deps, "cred-only")

	credID := base64.RawURLEncoding.EncodeToString([]byte("cred-only"))
	if err := webauthnusecases.RemoveWebAuthnCredential(ctx, deps, aliceID, credID, time.Now()); err != nil {
		t.Fatal(err)
	}
	stored, _ := userRepo.FindBySub(ctx, aliceID)
	if stored.MfaEnrolled {
		t.Fatal("MfaEnrolled not cleared after removing last second factor")
	}
}

func TestRemoveUnknownWebAuthnCredential(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, _, _ := newWebAuthnDeps(t, nil)
	seedCredential(t, deps, "existing")
	err := webauthnusecases.RemoveWebAuthnCredential(ctx, deps, aliceID, "nonexistent", time.Now())
	if !errors.Is(err, webauthnusecases.ErrWebAuthnCredentialNotFound) {
		t.Fatalf("err=%v, want ErrWebAuthnCredentialNotFound", err)
	}
	remaining, err := deps.CredentialRepo.ListBySub(ctx, aliceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 1 {
		t.Fatalf("unknown removal changed credentials: %#v", remaining)
	}
}

func TestStartWebAuthnRegistrationIssuesChallenge(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	rp, err := webauthnusecases.NewRelyingParty(webauthnusecases.WebAuthnConfig{
		RPID: "localhost", RPDisplayName: "idmagic", RPOrigins: []string{"http://localhost"},
	})
	if err != nil {
		t.Fatal(err)
	}
	deps, _, _ := newWebAuthnDeps(t, rp)

	creation, err := webauthnusecases.StartWebAuthnRegistration(ctx, deps, aliceID)
	if err != nil {
		t.Fatal(err)
	}
	if creation == nil || creation.Response.Challenge.String() == "" {
		t.Fatal("registration challenge not issued")
	}
	// challenge はサーバー側に保存済み。壊れた attestation body は検証エラーになる
	// (未設定 / challenge 欠落ではないことを確認する)。
	err = webauthnusecases.FinishWebAuthnRegistration(ctx, deps, aliceID, []byte("not-json"), nil, time.Now())
	if !errors.Is(err, webauthnusecases.ErrWebAuthnVerification) {
		t.Fatalf("finish with broken body err=%v, want ErrWebAuthnVerification", err)
	}
}

func TestBeginWebAuthnAssertionRequiresCredential(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	rp, err := webauthnusecases.NewRelyingParty(webauthnusecases.WebAuthnConfig{
		RPID: "localhost", RPOrigins: []string{"http://localhost"},
	})
	if err != nil {
		t.Fatal(err)
	}
	deps, _, _ := newWebAuthnDeps(t, rp)
	if _, err := webauthnusecases.BeginWebAuthnAssertion(ctx, deps, "session-1", aliceID); !errors.Is(err, webauthnusecases.ErrWebAuthnNoCredential) {
		t.Fatalf("err=%v, want ErrWebAuthnNoCredential", err)
	}
}
