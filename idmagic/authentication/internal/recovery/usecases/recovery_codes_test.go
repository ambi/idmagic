package usecases_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	recoveryusecases "github.com/ambi/idmagic/idmagic/authentication/internal/recovery/usecases"
	recoverydomain "github.com/ambi/idmagic/idmagic/authentication/recovery/domain"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

func newRecoveryDeps(t *testing.T) (recoveryusecases.RecoveryCodesDeps, *[]spec.DomainEvent) {
	t.Helper()
	userRepo := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	now := time.Date(2026, 7, 8, 12, 0, 0, 0, time.UTC)
	if err := testing_put.User(testing_tenant.Default(context.Background()), userRepo, &userdomain.User{
		ID: pgstore.ID("user-alice"), TenantID: pgstore.DefaultTenant, PreferredUsername: "alice", PasswordHash: "unused",
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	var events []spec.DomainEvent
	deps := recoveryusecases.RecoveryCodesDeps{
		UserRepo:         userRepo,
		RecoveryCodeRepo: pgstore.NewRecoveryCodeRepository(t),
		Hasher:           testing_passwords.NewHasher(),
		Emit:             func(e spec.DomainEvent) { events = append(events, e) },
	}
	return deps, &events
}

func TestGenerateRecoveryCodesReturnsPlaintextOnce(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, events := newRecoveryDeps(t)
	now := time.Date(2026, 7, 8, 12, 0, 0, 0, time.UTC)

	result, err := recoveryusecases.GenerateRecoveryCodes(ctx, deps, pgstore.ID("user-alice"), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Codes) != 10 {
		t.Fatalf("code count=%d, want 10", len(result.Codes))
	}
	seen := map[string]bool{}
	for _, c := range result.Codes {
		if len(c) != 10 {
			t.Fatalf("code length=%d, want 10 (%q)", len(c), c)
		}
		if seen[c] {
			t.Fatalf("duplicate code %q", c)
		}
		seen[c] = true
	}
	status, err := recoveryusecases.RecoveryCodeStatusFor(ctx, deps.RecoveryCodeRepo, pgstore.ID("user-alice"))
	if err != nil {
		t.Fatal(err)
	}
	if status.Total != 10 || status.Remaining != 10 {
		t.Fatalf("status=%#v, want total/remaining=10", status)
	}
	if len(*events) != 1 || (*events)[0].EventType() != "RecoveryCodesGenerated" {
		t.Fatalf("unexpected events: %#v", *events)
	}
}

// 流出した一式から総当たりでコードを復元させない保存形式を固定する。
//
//spec:covers REQ-AUTHENTICATION-036: 生成した復旧コードがどれも Argon2id の PHC の文字列として保存され、コードそのものと素の SHA-256 が残らないこと。別の一式とは salt を共有しないこと。
func TestRecoveryCodesAreStoredAsSaltedArgon2id(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, _ := newRecoveryDeps(t)
	now := time.Date(2026, 7, 8, 12, 0, 0, 0, time.UTC)

	saltOfNewSet := func() string {
		t.Helper()
		result, err := recoveryusecases.GenerateRecoveryCodes(ctx, deps, pgstore.ID("user-alice"), now)
		if err != nil {
			t.Fatal(err)
		}
		stored, err := deps.RecoveryCodeRepo.ListBySub(ctx, pgstore.ID("user-alice"))
		if err != nil || len(stored) != len(result.Codes) {
			t.Fatalf("stored=%d err=%v", len(stored), err)
		}
		salt := ""
		for _, code := range stored {
			parts := strings.Split(code.CodeHash, "$")
			if len(parts) != 6 || parts[1] != "argon2id" || parts[4] == "" {
				t.Fatalf("保存形式が Argon2id の PHC ではない: %q", code.CodeHash)
			}
			salt = parts[4]
		}
		return salt
	}
	if first, second := saltOfNewSet(), saltOfNewSet(); first == second {
		t.Fatalf("再生成した一式が salt を使い回した: %q", first)
	}
}

// 以前の形式（素の SHA-256）で保存された行は、正しいコードでも受け付けない。
func TestConsumeRecoveryCodeRejectsUnsaltedHash(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, _ := newRecoveryDeps(t)
	now := time.Date(2026, 7, 8, 12, 0, 0, 0, time.UTC)
	sum := sha256.Sum256([]byte("abcdefghij"))
	if err := deps.RecoveryCodeRepo.ReplaceAll(ctx, pgstore.ID("user-alice"), []*recoverydomain.RecoveryCode{{
		UserID: pgstore.ID("user-alice"), CodeHash: hex.EncodeToString(sum[:]), GeneratedAt: now,
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := recoveryusecases.ConsumeRecoveryCode(ctx, deps, pgstore.ID("user-alice"), "abcdefghij", now); !errors.Is(err, recoveryusecases.ErrRecoveryCodeInvalid) {
		t.Fatalf("error=%v, want ErrRecoveryCodeInvalid", err)
	}
}

func TestConsumeRecoveryCodeSingleUse(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, events := newRecoveryDeps(t)
	now := time.Date(2026, 7, 8, 12, 0, 0, 0, time.UTC)

	result, err := recoveryusecases.GenerateRecoveryCodes(ctx, deps, pgstore.ID("user-alice"), now)
	if err != nil {
		t.Fatal(err)
	}
	code := result.Codes[0]

	remaining, err := recoveryusecases.ConsumeRecoveryCode(ctx, deps, pgstore.ID("user-alice"), code, now)
	if err != nil {
		t.Fatal(err)
	}
	if remaining != 9 {
		t.Fatalf("remaining=%d, want 9", remaining)
	}
	// 再利用は拒否される。
	if _, err := recoveryusecases.ConsumeRecoveryCode(ctx, deps, pgstore.ID("user-alice"), code, now); !errors.Is(err, recoveryusecases.ErrRecoveryCodeInvalid) {
		t.Fatalf("reuse error=%v, want ErrRecoveryCodeInvalid", err)
	}
	// 未知コードも拒否される。
	if _, err := recoveryusecases.ConsumeRecoveryCode(ctx, deps, pgstore.ID("user-alice"), "zzzzzzzzzz", now); !errors.Is(err, recoveryusecases.ErrRecoveryCodeInvalid) {
		t.Fatalf("unknown error=%v, want ErrRecoveryCodeInvalid", err)
	}
	last := (*events)[len(*events)-1]
	if last.EventType() != "BackupCodeConsumed" {
		t.Fatalf("last event=%s, want BackupCodeConsumed", last.EventType())
	}
}

func TestConsumeRecoveryCodeIgnoresFormattingAndCase(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, _ := newRecoveryDeps(t)
	now := time.Date(2026, 7, 8, 12, 0, 0, 0, time.UTC)

	result, err := recoveryusecases.GenerateRecoveryCodes(ctx, deps, pgstore.ID("user-alice"), now)
	if err != nil {
		t.Fatal(err)
	}
	// 表示上のハイフン / 大文字 / 空白を含めても正規化して一致する。
	decorated := " " + strings.ToUpper(result.Codes[0][:5]) + "-" + strings.ToUpper(result.Codes[0][5:]) + " "
	if _, err := recoveryusecases.ConsumeRecoveryCode(ctx, deps, pgstore.ID("user-alice"), decorated, now); err != nil {
		t.Fatalf("normalized consume failed: %v", err)
	}
}

func TestRegenerateReplacesExistingSet(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, _ := newRecoveryDeps(t)
	now := time.Date(2026, 7, 8, 12, 0, 0, 0, time.UTC)

	first, err := recoveryusecases.GenerateRecoveryCodes(ctx, deps, pgstore.ID("user-alice"), now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := recoveryusecases.GenerateRecoveryCodes(ctx, deps, pgstore.ID("user-alice"), now); err != nil {
		t.Fatal(err)
	}
	// 旧 set のコードはもう使えない。
	if _, err := recoveryusecases.ConsumeRecoveryCode(ctx, deps, pgstore.ID("user-alice"), first.Codes[0], now); !errors.Is(err, recoveryusecases.ErrRecoveryCodeInvalid) {
		t.Fatalf("old code error=%v, want ErrRecoveryCodeInvalid", err)
	}
	status, _ := recoveryusecases.RecoveryCodeStatusFor(ctx, deps.RecoveryCodeRepo, pgstore.ID("user-alice"))
	if status.Total != 10 || status.Remaining != 10 {
		t.Fatalf("status after regenerate=%#v", status)
	}
}

func TestRevokeRecoveryCodes(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, events := newRecoveryDeps(t)
	now := time.Date(2026, 7, 8, 12, 0, 0, 0, time.UTC)

	if _, err := recoveryusecases.GenerateRecoveryCodes(ctx, deps, pgstore.ID("user-alice"), now); err != nil {
		t.Fatal(err)
	}
	if err := recoveryusecases.RevokeRecoveryCodes(ctx, deps, pgstore.ID("user-alice"), now); err != nil {
		t.Fatal(err)
	}
	status, _ := recoveryusecases.RecoveryCodeStatusFor(ctx, deps.RecoveryCodeRepo, pgstore.ID("user-alice"))
	if status.Total != 0 || status.Remaining != 0 {
		t.Fatalf("status after revoke=%#v", status)
	}
	last := (*events)[len(*events)-1]
	if last.EventType() != "RecoveryCodesRevoked" {
		t.Fatalf("last event=%s, want RecoveryCodesRevoked", last.EventType())
	}
}
