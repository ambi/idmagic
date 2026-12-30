package server_http_test

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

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

// seedUserRow は、認証要素やセッションより先に要る利用者の行を置く。
func seedUserRow(t *testing.T, id, username string) {
	t.Helper()
	now := time.Now().UTC()
	mustSave(t, testing_put.User(context.Background(), idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo, &userdomain.User{
		ID: id, TenantID: tenancydomain.DefaultTenantID, PreferredUsername: username, PasswordHash: "unused",
		CreatedAt: now, UpdatedAt: now,
	}))
}

// linkOIDCApplication は、OIDC クライアントの行へ、それを所有する Application を結び付ける。
// Application とクライアントの保存の後に呼ぶ。
func linkOIDCApplication(t *testing.T, applicationID, clientID string) {
	t.Helper()
	tx, err := rows.Isolated(t).Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	mustSave(t, oauth2.LinkApplicationInTx(context.Background(), tx, tenancydomain.DefaultTenantID, applicationID, clientID))
	mustSave(t, tx.Commit(context.Background()))
}

// federateWsFedApplication は、保存した Application へ WS-Federation の依拠先を結び付け、Entra と連携させる。
func federateWsFedApplication(ctx context.Context, t *testing.T, applicationID, entraTenantID string) {
	t.Helper()
	tx, err := rows.Isolated(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	mustSave(t, wsfederation.CreateEntraInTx(ctx, tx, tenancydomain.DefaultTenantID, applicationID, entraTenantID))
	mustSave(t, tx.Commit(ctx))
}
