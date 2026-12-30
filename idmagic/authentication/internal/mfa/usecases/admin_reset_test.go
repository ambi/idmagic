package usecases_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"

	trusteddeviceusecases "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/usecases"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"

	mfausecases "github.com/ambi/idmagic/idmagic/authentication/internal/mfa/usecases"
	recoverydomain "github.com/ambi/idmagic/idmagic/authentication/recovery/domain"
	totpdomain "github.com/ambi/idmagic/idmagic/authentication/totp/domain"
	webauthndomain "github.com/ambi/idmagic/idmagic/authentication/webauthn/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

func newAuthenticatorResetDeps(t *testing.T) (mfausecases.AuthenticatorResetDeps, userports.UserRepository, *[]spec.DomainEvent) {
	t.Helper()
	ctx := testing_tenant.Default(context.Background())
	userRepo := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	now := time.Date(2026, 7, 20, 9, 0, 0, 0, time.UTC)
	if err := testing_put.User(ctx, userRepo, &userdomain.User{
		ID: pgstore.ID("user-alice"), TenantID: pgstore.DefaultTenant, PreferredUsername: "alice", PasswordHash: "unused",
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	pgstore.SeedUsers(t, pgstore.DefaultTenant, pgstore.ID("admin-1"))
	var events []spec.DomainEvent
	deps := mfausecases.AuthenticatorResetDeps{
		TrustedDevices:         trusteddeviceusecases.UserDeviceRevoker{Repo: pgstore.NewTrustedDeviceRepository(t)},
		UserRepo:               userRepo,
		MfaFactorRepo:          pgstore.NewMfaFactorRepository(t),
		WebAuthnCredentialRepo: pgstore.NewWebAuthnCredentialRepository(t),
		BypassRepo:             pgstore.NewMfaEnrollmentBypassRepository(t),
		Emit:                   func(e spec.DomainEvent) { events = append(events, e) },
		RecoveryCodeRepo:       pgstore.NewRecoveryCodeRepository(t),
	}
	return deps, userRepo, &events
}

func eventTypes(events []spec.DomainEvent) []string {
	types := make([]string, len(events))
	for i, e := range events {
		types[i] = e.EventType()
	}
	return types
}

func containsEventType(events []spec.DomainEvent, eventType string) bool {
	for _, e := range events {
		if e.EventType() == eventType {
			return true
		}
	}
	return false
}

// TestResetUserAuthenticatorsFullResetForcesReenrollment は scenario
// "管理者は認証器を全リセットしたユーザーに次回ログインで再登録を強制できる"
// (docs/modules/authentication/) を固定する。
func TestResetUserAuthenticatorsFullResetForcesReenrollment(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, userRepo, events := newAuthenticatorResetDeps(t)
	now := time.Date(2026, 7, 20, 9, 0, 0, 0, time.UTC)
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	if err := deps.MfaFactorRepo.Create(ctx, &totpdomain.MfaFactor{
		UserID: pgstore.ID("user-alice"), Type: spec.MfaFactorTOTP, Secret: &secret, CreatedAt: now,
	}); err != nil {
		t.Fatalf("seed totp factor: %v", err)
	}
	if err := deps.RecoveryCodeRepo.ReplaceAll(ctx, pgstore.ID("user-alice"), []*recoverydomain.RecoveryCode{
		{UserID: pgstore.ID("user-alice"), CodeHash: "hash-1", GeneratedAt: now},
	}); err != nil {
		t.Fatalf("seed recovery code: %v", err)
	}
	if err := testing_put.User(ctx, userRepo, &userdomain.User{
		ID: pgstore.ID("user-alice"), TenantID: pgstore.DefaultTenant, PreferredUsername: "alice", PasswordHash: "unused",
		MfaEnrolled: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	result, err := mfausecases.ResetUserAuthenticators(
		ctx, deps, pgstore.ID("admin-1"), pgstore.ID("user-alice"),
		[]spec.AuthenticatorResetTarget{spec.AuthenticatorResetTotp, spec.AuthenticatorResetRecoveryCode},
		now,
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.MfaEnrolled {
		t.Fatal("MfaEnrolled should become false once TOTP and WebAuthn are both gone")
	}
	if !result.ReenrollmentRequired || result.Bypass == nil {
		t.Fatalf("expected reenrollment to be required with an issued bypass, got %#v", result)
	}
	if factor, _ := deps.MfaFactorRepo.Find(ctx, pgstore.ID("user-alice"), spec.MfaFactorTOTP); factor != nil {
		t.Fatal("TOTP factor was not deleted")
	}
	if codes, _ := deps.RecoveryCodeRepo.ListBySub(ctx, pgstore.ID("user-alice")); len(codes) != 0 {
		t.Fatal("recovery codes were not deleted")
	}
	stored, _ := userRepo.FindBySub(ctx, pgstore.ID("user-alice"))
	if stored.MfaEnrolled {
		t.Fatal("stored user MfaEnrolled was not recalculated to false")
	}
	wantTypes := []string{"AuthenticatorResetRequested", "AuthenticatorResetCompleted", "MfaEnrollmentBypassIssued"}
	for _, want := range wantTypes {
		if !containsEventType(*events, want) {
			t.Fatalf("expected event %q, got %v", want, eventTypes(*events))
		}
	}
}

// TestResetUserAuthenticatorsPartialResetKeepsMfaEnrolled は scenario
// "管理者が一部の認証器のみリセットした場合は残存要素でログインを継続できる" を固定する。
func TestResetUserAuthenticatorsPartialResetKeepsMfaEnrolled(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, userRepo, events := newAuthenticatorResetDeps(t)
	now := time.Date(2026, 7, 20, 9, 0, 0, 0, time.UTC)
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	if err := deps.MfaFactorRepo.Create(ctx, &totpdomain.MfaFactor{
		UserID: pgstore.ID("user-alice"), Type: spec.MfaFactorTOTP, Secret: &secret, CreatedAt: now,
	}); err != nil {
		t.Fatalf("seed totp factor: %v", err)
	}
	if err := deps.WebAuthnCredentialRepo.Create(ctx, &webauthndomain.WebAuthnCredential{
		CredentialID: "cred-1", UserID: pgstore.ID("user-alice"), PublicKey: "pub", CreatedAt: now,
	}); err != nil {
		t.Fatalf("seed webauthn credential: %v", err)
	}
	if err := testing_put.User(ctx, userRepo, &userdomain.User{
		ID: pgstore.ID("user-alice"), TenantID: pgstore.DefaultTenant, PreferredUsername: "alice", PasswordHash: "unused",
		MfaEnrolled: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	result, err := mfausecases.ResetUserAuthenticators(
		ctx, deps, pgstore.ID("admin-1"), pgstore.ID("user-alice"),
		[]spec.AuthenticatorResetTarget{spec.AuthenticatorResetWebauthn},
		now,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !result.MfaEnrolled {
		t.Fatal("MfaEnrolled should stay true because TOTP factor remains")
	}
	if result.ReenrollmentRequired || result.Bypass != nil {
		t.Fatalf("no bypass should be issued for a partial reset, got %#v", result)
	}
	if factor, _ := deps.MfaFactorRepo.Find(ctx, pgstore.ID("user-alice"), spec.MfaFactorTOTP); factor == nil {
		t.Fatal("TOTP factor should not have been touched")
	}
	if creds, _ := deps.WebAuthnCredentialRepo.ListBySub(ctx, pgstore.ID("user-alice")); len(creds) != 0 {
		t.Fatal("WebAuthn credential was not deleted")
	}
	if containsEventType(*events, "MfaEnrollmentBypassIssued") {
		t.Fatalf("no MfaEnrollmentBypassIssued expected, got %v", eventTypes(*events))
	}
}

func TestResetUserAuthenticatorsRejectsEmptyTargets(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, _, _ := newAuthenticatorResetDeps(t)
	now := time.Date(2026, 7, 20, 9, 0, 0, 0, time.UTC)
	if _, err := mfausecases.ResetUserAuthenticators(ctx, deps, pgstore.ID("admin-1"), pgstore.ID("user-alice"), nil, now); !errors.Is(err, mfausecases.ErrAuthenticatorResetNotAllowed) {
		t.Fatalf("error=%v, want ErrAuthenticatorResetNotAllowed", err)
	}
}

func TestResetUserAuthenticatorsRejectsCrossTenantTarget(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, userRepo, _ := newAuthenticatorResetDeps(t)
	now := time.Date(2026, 7, 20, 9, 0, 0, 0, time.UTC)
	if err := testing_put.User(ctx, userRepo, &userdomain.User{
		ID: pgstore.ID("user-bob"), TenantID: pgstore.ID("other-tenant"), PreferredUsername: "bob", PasswordHash: "unused",
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := mfausecases.ResetUserAuthenticators(
		ctx, deps, pgstore.ID("admin-1"), pgstore.ID("user-bob"),
		[]spec.AuthenticatorResetTarget{spec.AuthenticatorResetTotp}, now,
	); !errors.Is(err, mfausecases.ErrAuthenticatorResetNotAllowed) {
		t.Fatalf("error=%v, want ErrAuthenticatorResetNotAllowed", err)
	}
}
