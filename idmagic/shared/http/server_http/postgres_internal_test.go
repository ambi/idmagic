package server_http

import (
	"context"
	"testing"

	samlports "github.com/ambi/idmagic/idmagic/saml/ports"
	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"

	"github.com/jackc/pgx/v5"

	"github.com/ambi/idmagic/idmagic/application"
	"github.com/ambi/idmagic/idmagic/authentication"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	"github.com/ambi/idmagic/idmagic/oauth2"
	"github.com/ambi/idmagic/idmagic/saml"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/tenancy"
	"github.com/ambi/idmagic/idmagic/wsfederation"
)

// appModule は、そのテストのデータベースへ、本番と同じ結び付けで Application を保存するモジュールを返す。
func appModule(t *testing.T) application.Module {
	t.Helper()
	return application.NewPostgresModule(rows.Isolated(t), application.ProtocolLinkers{
		OIDC: oauth2.LinkApplicationInTx, SAML: saml.LinkApplicationInTx, WsFed: wsfederation.LinkApplicationInTx,
		CreateEntra:          wsfederation.CreateEntraInTx,
		PrepareWsFedDeletion: wsfederation.PrepareApplicationDeletionInTx,
		DeleteOIDC: func(ctx context.Context, tx pgx.Tx, tenantID, clientID string) (int, error) {
			count, err := oauth2.PrepareApplicationDeletionInTx(ctx, tx, tenantID, clientID)
			if err != nil {
				return 0, err
			}
			return count, idmanagement.DeleteClientBindingsInTx(ctx, tx, tenantID, clientID)
		},
		QuotaInTx: tenancy.QuotaRepositoryInTx,
	})
}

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
