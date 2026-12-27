// Package testing_pgstore は、Authentication のテストに PostgreSQL の保存先を渡す。
package testing_pgstore

import (
	"context"
	"testing"

	recoverypg "github.com/ambi/idmagic/idmagic/authentication/internal/recovery/db_postgres"
	signinriskpg "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/db_postgres"
	totppg "github.com/ambi/idmagic/idmagic/authentication/internal/totp/db_postgres"
	trusteddevicepg "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/db_postgres"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
)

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
