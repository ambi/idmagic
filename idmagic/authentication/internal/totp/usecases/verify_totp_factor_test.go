package usecases

// 主要ユースケース追跡: REQ-AUTHENTICATION-011。

import (
	"context"
	"testing"
	"time"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	totpdomain "github.com/ambi/idmagic/idmagic/authentication/totp/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

func TestVerifyTOTPFactorReturnsNoFactor(t *testing.T) {
	pgstore.SeedUsers(t, pgstore.DefaultTenant, pgstore.ID("user-1"))
	repo := pgstore.NewMfaFactorRepository(t)
	result, err := VerifyTOTPFactor(testing_tenant.Default(context.Background()), repo, pgstore.ID("user-1"), "123456", time.Unix(59, 0))
	if err != nil {
		t.Fatalf("verify totp factor: %v", err)
	}
	if result.OK || result.Reason != "no_factor" {
		t.Fatalf("result=%+v, want no_factor", result)
	}
}

func TestVerifyTOTPFactorUpdatesLastUsedAt(t *testing.T) {
	pgstore.SeedUsers(t, pgstore.DefaultTenant, pgstore.ID("user-1"))
	repo := pgstore.NewMfaFactorRepository(t)
	secret := rfc6238SHA1SecretBase32
	created := time.Unix(1, 0).UTC()
	now := time.Unix(59, 0).UTC()
	if err := repo.Create(testing_tenant.Default(context.Background()), &totpdomain.MfaFactor{
		UserID: pgstore.ID("user-1"), Type: spec.MfaFactorTOTP, Secret: &secret, CreatedAt: created,
	}); err != nil {
		t.Fatalf("save factor: %v", err)
	}
	code, err := GenerateTOTP(secret, now.Unix())
	if err != nil {
		t.Fatalf("generate totp: %v", err)
	}
	result, err := VerifyTOTPFactor(testing_tenant.Default(context.Background()), repo, pgstore.ID("user-1"), code, now)
	if err != nil {
		t.Fatalf("verify totp factor: %v", err)
	}
	if !result.OK {
		t.Fatalf("result=%+v, want ok", result)
	}
	stored, err := repo.Find(testing_tenant.Default(context.Background()), pgstore.ID("user-1"), spec.MfaFactorTOTP)
	if err != nil {
		t.Fatalf("find factor: %v", err)
	}
	if stored.LastUsedAt == nil || !stored.LastUsedAt.Equal(now) {
		t.Fatalf("last_used_at=%v, want %v", stored.LastUsedAt, now)
	}
}

func TestVerifyTOTPFactorRejectsInvalidCode(t *testing.T) {
	pgstore.SeedUsers(t, pgstore.DefaultTenant, pgstore.ID("user-1"))
	repo := pgstore.NewMfaFactorRepository(t)
	secret := rfc6238SHA1SecretBase32
	if err := repo.Create(testing_tenant.Default(context.Background()), &totpdomain.MfaFactor{
		UserID: pgstore.ID("user-1"), Type: spec.MfaFactorTOTP, Secret: &secret, CreatedAt: time.Unix(1, 0).UTC(),
	}); err != nil {
		t.Fatalf("save factor: %v", err)
	}
	result, err := VerifyTOTPFactor(testing_tenant.Default(context.Background()), repo, pgstore.ID("user-1"), "000000", time.Unix(59, 0))
	if err != nil {
		t.Fatalf("verify totp factor: %v", err)
	}
	if result.OK || result.Reason != "invalid_code" {
		t.Fatalf("result=%+v, want invalid_code", result)
	}
}
