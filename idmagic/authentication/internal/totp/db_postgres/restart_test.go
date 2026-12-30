package db_postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	totpdomain "github.com/ambi/idmagic/idmagic/authentication/totp/domain"
	"github.com/ambi/idmagic/idmagic/datakeys"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext/cleartexttest"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_crypto"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/idmagic/shared/testing/fixtures_postgres"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/jackc/pgx/v5/pgxpool"
)

// processCipher は 1 つのプロセスの起動に相当する。DEK は PostgreSQL に置き、
// マスター鍵の提供元は master が決める。
func processCipher(t *testing.T, db *pgxpool.Pool, master envelope_crypto.MasterKeyProvider) *datakeys.FieldCipher {
	t.Helper()
	module, err := datakeys.NewPostgresModule(context.Background(), db, envelope_crypto.NewTinkEnvelopeCrypto(master))
	if err != nil {
		t.Fatalf("NewPostgresModule: %v", err)
	}
	return module.FieldCipher()
}

//spec:covers REQ-DATAKEYS-012: 同じ鍵セットを読む別のプロセス（再起動後の API や worker）は、前のプロセスが PostgreSQL に保存した TOTP のシードを復号する。別の鍵セットを読むプロセスでは復号できないことを対照にする。
func TestTOTPSecretSurvivesAProcessRestartWithTheSameMasterKeyset(t *testing.T) {
	db := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, db)
	user := pgfixtures.SeedUser(t, idmanagement.NewPostgresModule(db).UserRepo, tenant.ID)
	ctx := tenantports.WithTenant(context.Background(), tenant, "", "")

	keysetJSON, err := envelope_cleartext.GenerateKeysetJSON()
	if err != nil {
		t.Fatalf("GenerateKeysetJSON: %v", err)
	}
	fromKeyset := func() envelope_crypto.MasterKeyProvider {
		master, err := envelope_cleartext.NewKeysetMasterKeyProvider(keysetJSON)
		if err != nil {
			t.Fatalf("NewKeysetMasterKeyProvider: %v", err)
		}
		return master
	}

	before := &MfaFactorRepository{Pool: db, Cipher: processCipher(t, db, fromKeyset())}
	factor := &totpdomain.MfaFactor{
		UserID: user.ID, Type: spec.MfaFactorTOTP, Secret: new("JBSWY3DPEHPK3PXP"), CreatedAt: pgfixtures.TestClock(),
	}
	if err := before.Create(ctx, factor); err != nil {
		t.Fatalf("save: %v", err)
	}

	after := &MfaFactorRepository{Pool: db, Cipher: processCipher(t, db, fromKeyset())}
	got, err := after.Find(ctx, user.ID, spec.MfaFactorTOTP)
	if err != nil || got == nil || got.Secret == nil || *got.Secret != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("a restarted process reading the same keyset must decrypt the TOTP seed: err=%v factor=%+v", err, got)
	}

	otherKeyset, err := cleartexttest.NewMasterKeyProvider()
	if err != nil {
		t.Fatal(err)
	}
	other := &MfaFactorRepository{Pool: db, Cipher: processCipher(t, db, otherKeyset)}
	if _, err := other.Find(ctx, user.ID, spec.MfaFactorTOTP); !errors.Is(err, envelope_crypto.ErrDataKeyUnavailable) {
		t.Fatalf("control: a process reading another keyset must not decrypt, err=%v", err)
	}
}
