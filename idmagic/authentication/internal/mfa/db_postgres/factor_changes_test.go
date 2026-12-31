package db_postgres

import (
	"context"
	"sync"
	"testing"
	"time"

	mfaports "github.com/ambi/idmagic/idmagic/authentication/internal/mfa/ports"
	totppostgres "github.com/ambi/idmagic/idmagic/authentication/internal/totp/db_postgres"
	webauthnpostgres "github.com/ambi/idmagic/idmagic/authentication/internal/webauthn/db_postgres"
	totpdomain "github.com/ambi/idmagic/idmagic/authentication/totp/domain"
	webauthndomain "github.com/ambi/idmagic/idmagic/authentication/webauthn/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/idmagic/shared/testing/fixtures_postgres"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

type plaintextCipher struct{}

func (plaintextCipher) Encrypt(_ context.Context, _, _, _, _, _, plaintext string) (int, []byte, error) {
	return 1, []byte(plaintext), nil
}

func (plaintextCipher) Decrypt(_ context.Context, _, _, _, _, _ string, _ int, ciphertext []byte) (string, error) {
	return string(ciphertext), nil
}

// 二つの変更を、どちらも User の行を待つところまで進めてから同時に放す。要素を行の固定の前に数えると、
// 互いのまだ確定していない変更を見落とし、要素がないのに mfa_enrolled が真のまま残る。
//
//spec:covers REQ-AUTHENTICATION-011, REQ-AUTHENTICATION-012, REQ-AUTHENTICATION-038: 二つの要素の登録と解除が重なっても、mfa_enrolled が残った要素の有無と一致すること。
func TestConcurrentFactorChangesKeepMfaEnrolledConsistent(t *testing.T) {
	db := pgtest.Require(t)
	module := idmanagement.NewPostgresModule(db)
	tenant := pgfixtures.SeedTenant(t, db)
	factors := &totppostgres.MfaFactorRepository{Pool: db, Cipher: plaintextCipher{}}
	credentials := &webauthnpostgres.WebAuthnCredentialRepository{Pool: db}
	store := &FactorChangeStore{Pool: db, Factors: factors, UsersInTx: idmanagement.UserWriterInTx}
	now := pgfixtures.TestClock()
	secret := "JBSWY3DPEHPK3PXP"

	for _, tc := range []struct {
		name               string
		totp, webAuthn     bool
		enrollTOTP         bool
		registerCredential bool
		want               bool
	}{
		{name: "両方の解除", totp: true, webAuthn: true, want: false},
		{name: "TOTP の登録と WebAuthn の解除", webAuthn: true, enrollTOTP: true, want: true},
		{name: "TOTP の解除と WebAuthn の登録", totp: true, registerCredential: true, want: true},
		{name: "両方の登録", enrollTOTP: true, registerCredential: true, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := tenantports.WithTenantID(t.Context(), tenant.ID)
			user := pgfixtures.SeedUser(t, module.UserRepo, tenant.ID)
			factor := &totpdomain.MfaFactor{UserID: user.ID, Type: spec.MfaFactorTOTP, Secret: &secret, CreatedAt: now}
			credential := &webauthndomain.WebAuthnCredential{CredentialID: "credential-" + user.ID, UserID: user.ID, PublicKey: "key", CreatedAt: now}
			apply := func(write mfaports.FactorWrite) error {
				_, err := store.ApplyFactorChange(ctx, mfaports.FactorChange{
					UserID: user.ID, Write: write, Reason: spec.TrustedDeviceMfaChange, Now: now,
				})
				return err
			}
			writes := []mfaports.FactorWrite{mfaports.RemoveTOTP{AcceptedStep: 1}, mfaports.RemoveWebAuthn{CredentialID: credential.CredentialID}}
			if tc.enrollTOTP {
				writes[0] = mfaports.EnrollTOTP{Factor: factor}
			}
			if tc.registerCredential {
				writes[1] = mfaports.RegisterWebAuthn{Credential: credential}
			}
			if tc.totp {
				if err := apply(mfaports.EnrollTOTP{Factor: factor}); err != nil {
					t.Fatal(err)
				}
			}
			if tc.webAuthn {
				if err := apply(mfaports.RegisterWebAuthn{Credential: credential}); err != nil {
					t.Fatal(err)
				}
			}

			holder, err := db.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = holder.Rollback(ctx) }()
			if _, err := holder.Exec(ctx, "SELECT 1 FROM users WHERE id = $1 FOR UPDATE", user.ID); err != nil {
				t.Fatal(err)
			}
			errs := make([]error, len(writes))
			var wg sync.WaitGroup
			for i, write := range writes {
				wg.Go(func() { errs[i] = apply(write) })
			}
			waitForBlocked(t, len(writes))
			if err := holder.Rollback(ctx); err != nil {
				t.Fatal(err)
			}
			wg.Wait()
			for i, err := range errs {
				if err != nil {
					t.Fatalf("%T: %v", writes[i], err)
				}
			}

			storedFactor, err := factors.Find(ctx, user.ID, spec.MfaFactorTOTP)
			if err != nil {
				t.Fatal(err)
			}
			storedCredentials, err := credentials.ListBySub(ctx, user.ID)
			if err != nil {
				t.Fatal(err)
			}
			stored, err := module.UserRepo.FindBySub(ctx, user.ID)
			if err != nil || stored == nil {
				t.Fatalf("user=%+v err=%v", stored, err)
			}
			if exists := storedFactor != nil || len(storedCredentials) > 0; exists != tc.want || stored.MfaEnrolled != tc.want {
				t.Fatalf("要素の有無=%v mfa_enrolled=%v、どちらも %v のはず", exists, stored.MfaEnrolled, tc.want)
			}
		})
	}
}

// waitForBlocked は、want 個の接続がロックを待つまで待つ。
func waitForBlocked(t *testing.T, want int) {
	t.Helper()
	db := pgtest.Require(t)
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		var blocked int
		if err := db.QueryRow(t.Context(), `SELECT count(*) FROM pg_stat_activity
			WHERE wait_event_type = 'Lock' AND datname = current_database()`).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked >= want {
			return
		}
	}
	t.Fatalf("%d 個の変更がロックを待たない", want)
}
