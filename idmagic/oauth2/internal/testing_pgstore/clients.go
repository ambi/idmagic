package testing_pgstore

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	clientpg "github.com/ambi/idmagic/idmagic/oauth2/internal/client/db_postgres"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
)

// OAuth2ClientRepository は、前提のクライアントを保存する Seed を、本番の実装に足す。
type OAuth2ClientRepository struct {
	*clientpg.OAuth2ClientRepository
	tb testing.TB
}

// Seed は、テストが指定しない必須の項目を補ってクライアントを保存し、失敗したらテストを止める。
// 補った値は client に残るので、読み出した値と比べられる。
func (r *OAuth2ClientRepository) Seed(client *oauthdomain.OAuth2Client) {
	r.tb.Helper()
	FillRequired(client)
	if err := testing_oauth2.PutClient(context.Background(), r.OAuth2ClientRepository, client); err != nil {
		r.tb.Fatalf("seed client %s: %v", client.ClientID, err)
	}
	if client.ApplicationID != "" {
		seedOwningApplication(r.tb, client)
	}
}

const (
	insertOwningApplication = `INSERT INTO applications (tenant_id, id, name, kind, status, protocol_type)
VALUES ($1::uuid, $2::uuid, 'Test', 'federated', 'active', 'oidc')`
	linkOwningApplication = `UPDATE oauth2_clients SET application_id = $2::uuid WHERE tenant_id = $1::uuid AND client_id = $3`
)

// seedOwningApplication は、クライアントを所有する Application を作って結ぶ。
// 本番ではカタログの作成が同じトランザクションで結び、クライアントの保存では結ばない。
func seedOwningApplication(tb testing.TB, client *oauthdomain.OAuth2Client) {
	tb.Helper()
	db := DB(tb)
	//sql:raw Application のモジュールに依存せず、外部キーの親の行だけを作る。
	if _, err := db.Exec(tb.Context(), insertOwningApplication, client.TenantID, client.ApplicationID); err != nil {
		tb.Fatalf("seed application: %v", err)
	}
	//sql:raw 本番の結び付けはカタログの作成だけが呼ぶので、テストの前提として直接結ぶ。
	if _, err := db.Exec(tb.Context(), linkOwningApplication, client.TenantID, client.ApplicationID, client.ClientID); err != nil {
		tb.Fatalf("link application: %v", err)
	}
}

// FillRequired は、テストが指定しない必須の項目を補う。
func FillRequired(client *oauthdomain.OAuth2Client) {
	setDefault(&client.TenantID, DefaultTenant)
	setDefault(&client.ClientType, spec.ClientConfidential)
	if client.ClientType == spec.ClientPublic {
		setDefault(&client.TokenEndpointAuthMethod, oauthdomain.AuthMethodNone)
	}
	setDefault(&client.TokenEndpointAuthMethod, oauthdomain.AuthMethodClientSecretBasic)
	setDefault(&client.IDTokenSignedResponseAlg, signingdomain.SigAlgPS256)
	setDefault(&client.FapiProfile, oauthdomain.FapiNone)
	if len(client.GrantTypes) == 0 {
		client.GrantTypes = []spec.GrantType{spec.GrantClientCredentials}
	}
	if len(client.RedirectURIs) == 0 && slices.Contains(client.GrantTypes, spec.GrantAuthorizationCode) {
		client.RedirectURIs = []string{"https://client.example/cb"}
	}
	if client.TokenEndpointAuthMethod == oauthdomain.AuthMethodPrivateKeyJwt && client.JWKS == nil && client.JwksURI == nil {
		// 登録に必要な形だけの公開鍵である。この鍵では認証できない。
		client.JWKS = map[string]any{"keys": []any{map[string]any{"kty": "RSA", "kid": "unused", "n": "AQAB", "e": "AQAB"}}}
	}
	setDefault(&client.CreatedAt, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	setDefault(&client.UpdatedAt, client.CreatedAt)
}

func setDefault[T comparable](field *T, value T) {
	var zero T
	if *field == zero {
		*field = value
	}
}
