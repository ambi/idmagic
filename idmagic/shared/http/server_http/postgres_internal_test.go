package server_http

import (
	"context"
	"testing"

	samlports "github.com/ambi/idmagic/idmagic/saml/ports"
	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"

	"github.com/ambi/idmagic/idmagic/authentication"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	"github.com/ambi/idmagic/idmagic/saml"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
)

// mustSave は、組み立ての保存の失敗をその場で表に出す。
func mustSave(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// pgAuthn は、そのテストのデータベースを使う Authentication のモジュールを返す。
func pgAuthn(t *testing.T) authentication.Module {
	t.Helper()
	return authentication.NewPostgresModule(rows.Isolated(t), plaintextCipher{}, idmanagement.UserWriterInTx)
}

// plaintextCipher は暗号化しない。暗号化は totp の db_postgres のテストが確かめる。
type plaintextCipher struct{}

func (plaintextCipher) Encrypt(_ context.Context, _, _, _, _, _, plaintext string) (int, []byte, error) {
	return 1, []byte(plaintext), nil
}

func (plaintextCipher) Decrypt(_ context.Context, _, _, _, _, _ string, _ int, ciphertext []byte) (string, error) {
	return string(ciphertext), nil
}

// samlRepository は、SP と IdP profile の保存先を組み立て地点と同じ一つの値にまとめる。
func samlRepository(db postgres.DB) saml.ServiceProviderRepository {
	module := saml.NewPostgresModule(db)
	return struct {
		samlports.SamlServiceProviderRepository
		samlports.SamlIdentityProviderProfileRepository
	}{module.SPRepo, module.ProfileRepo}
}
