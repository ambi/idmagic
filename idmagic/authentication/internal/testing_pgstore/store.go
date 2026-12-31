// Package testing_pgstore は、Authentication のテストに PostgreSQL の保存先を渡す。
package testing_pgstore

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	federationpg "github.com/ambi/idmagic/idmagic/authentication/internal/federation/db_postgres"
	mfapg "github.com/ambi/idmagic/idmagic/authentication/internal/mfa/db_postgres"
	securitynotificationpg "github.com/ambi/idmagic/idmagic/authentication/internal/securitynotification/db_postgres"
	sessionpg "github.com/ambi/idmagic/idmagic/authentication/internal/session/db_postgres"
	webauthnpg "github.com/ambi/idmagic/idmagic/authentication/internal/webauthn/db_postgres"

	recoverypg "github.com/ambi/idmagic/idmagic/authentication/internal/recovery/db_postgres"
	signinriskpg "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/db_postgres"
	totppg "github.com/ambi/idmagic/idmagic/authentication/internal/totp/db_postgres"
	trusteddevicepg "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/db_postgres"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
)

type SessionRepository = sessionpg.SessionRepository

// DefaultTenant は、テナントを指定しない文脈が指すデフォルトテナントである。
const DefaultTenant = rows.DefaultTenant

// DB は、テナントだけが入ったデータベースを返す。使い方の制約は testing_rows.DB に従う。
func DB(tb testing.TB) sharedpg.DB {
	tb.Helper()
	return rows.DB(tb)
}

// ID は、テストで使う名前に決まった UUID を割り当てる。
func ID(name string) string { return rows.ID(name) }

func NewRecoveryCodeRepository(tb testing.TB) *recoverypg.RecoveryCodeRepository {
	tb.Helper()
	return &recoverypg.RecoveryCodeRepository{Pool: DB(tb)}
}

func NewSignInRiskRepository(tb testing.TB) *signinriskpg.Repository {
	tb.Helper()
	return &signinriskpg.Repository{Pool: DB(tb)}
}

// NewMfaFactorRepository は、TOTP のシークレットを暗号化しない保存先を返す。暗号化は totp の db_postgres のテストが確かめる。
func NewMfaFactorRepository(tb testing.TB) *totppg.MfaFactorRepository {
	tb.Helper()
	return &totppg.MfaFactorRepository{Pool: DB(tb), Cipher: plaintextCipher{}}
}

// NewFactorChangeStore は、NewMfaFactorRepository と同じ形で要素を保存する FactorChangeStore を返す。
func NewFactorChangeStore(tb testing.TB, usersInTx func(pgx.Tx) userports.UserWriter) *mfapg.FactorChangeStore {
	tb.Helper()
	return &mfapg.FactorChangeStore{Pool: DB(tb), Factors: NewMfaFactorRepository(tb), UsersInTx: usersInTx}
}

type plaintextCipher struct{}

func (plaintextCipher) Encrypt(_ context.Context, _, _, _, _, _, plaintext string) (int, []byte, error) {
	return 1, []byte(plaintext), nil
}

func (plaintextCipher) Decrypt(_ context.Context, _, _, _, _, _ string, _ int, ciphertext []byte) (string, error) {
	return string(ciphertext), nil
}

func NewTrustedDeviceRepository(tb testing.TB) *trusteddevicepg.TrustedDeviceRepository {
	tb.Helper()
	return &trusteddevicepg.TrustedDeviceRepository{Pool: DB(tb)}
}

func NewMfaEnrollmentBypassRepository(tb testing.TB) *mfapg.MfaEnrollmentBypassRepository {
	tb.Helper()
	return &mfapg.MfaEnrollmentBypassRepository{Pool: DB(tb)}
}

func NewPreferenceRepository(tb testing.TB) *securitynotificationpg.PreferenceRepository {
	tb.Helper()
	return &securitynotificationpg.PreferenceRepository{Pool: DB(tb)}
}

func NewKnownDeviceRepository(tb testing.TB) *securitynotificationpg.KnownDeviceRepository {
	tb.Helper()
	return &securitynotificationpg.KnownDeviceRepository{Pool: DB(tb)}
}

func NewSessionRepository(tb testing.TB) *sessionpg.SessionRepository {
	tb.Helper()
	return &sessionpg.SessionRepository{Pool: DB(tb)}
}

func NewWebAuthnCredentialRepository(tb testing.TB) *webauthnpg.WebAuthnCredentialRepository {
	tb.Helper()
	return &webauthnpg.WebAuthnCredentialRepository{Pool: DB(tb)}
}

func NewFederationReplayStore(tb testing.TB) *federationpg.ReplayStore {
	tb.Helper()
	return &federationpg.ReplayStore{Pool: DB(tb)}
}

type FederationRepositories struct {
	Connections *federationpg.ConnectionRepository
	Identities  *federationpg.IdentityRepository
	Attempts    *federationpg.AttemptStore
	Replay      *federationpg.ReplayStore
}

func NewFederationRepositories(tb testing.TB) FederationRepositories {
	tb.Helper()
	db := DB(tb)
	return FederationRepositories{
		Connections: &federationpg.ConnectionRepository{Pool: db},
		Identities:  &federationpg.IdentityRepository{Pool: db},
		Attempts:    &federationpg.AttemptStore{Pool: db},
		Replay:      &federationpg.ReplayStore{Pool: db},
	}
}

const seedUsers = `INSERT INTO users (id, tenant_id, preferred_username, preferred_username_key, password_hash, roles, created_at, updated_at)
SELECT id::uuid, $1::uuid, id, id, 'unused', '[]', now(), now() FROM unnest($2::text[]) AS t(id)
ON CONFLICT DO NOTHING`

// SeedUsers は、外部キーの親になる User の行だけを、まだなければ作る。ID は UUID で渡す。
func SeedUsers(tb testing.TB, tenantID string, userIDs ...string) {
	tb.Helper()
	//sql:raw IdentityManagement のモジュールに依存せず、外部キーの親の行だけを作る。
	if _, err := DB(tb).Exec(tb.Context(), seedUsers, tenantID, userIDs); err != nil {
		tb.Fatalf("seed users: %v", err)
	}
}

// RefuseWrites は、table への operation を DB の側で失敗させ、元に戻す関数を返す。
func RefuseWrites(tb testing.TB, operation, table string) (restore func()) {
	tb.Helper()
	exec := func(statement string) {
		tb.Helper()
		//sql:raw トリガーの作成と削除は DDL であり、sqlc の問い合わせにできない。
		if _, err := DB(tb).Exec(context.Background(), statement); err != nil {
			tb.Fatal(err)
		}
	}
	name := "refuse_" + table
	drop := "DROP TRIGGER IF EXISTS " + name + " ON " + table
	exec("CREATE OR REPLACE FUNCTION " + name + "() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected failure'; END $$")
	exec("CREATE TRIGGER " + name + " BEFORE " + operation + " ON " + table + " FOR EACH ROW EXECUTE FUNCTION " + name + "()")
	tb.Cleanup(func() { exec(drop) })
	return func() { exec(drop) }
}
