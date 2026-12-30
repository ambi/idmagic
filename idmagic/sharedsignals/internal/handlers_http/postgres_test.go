package handlers_http_test

import (
	"os"
	"testing"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

// ensureOwner は、tenantID の Agent の所有者になる利用者を、なければ作り、その ID を返す。
// 既定テナントでは管理者が所有する。
//
//nolint:contextcheck,nolintlint // テストの文脈で照会するので、呼び出し側の文脈は引き継がない。
func ensureOwner(t *testing.T, tenantID string) string {
	t.Helper()
	id := exampleAdmin
	if tenantID == exampleOtherTenant {
		id = rows.ID("other-owner")
	}
	users := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	found, err := users.FindBySubIncludingDeleted(t.Context(), id)
	if err != nil {
		t.Fatalf("find owner: %v", err)
	}
	if found != nil {
		return id
	}
	now := pgtest.Now()
	if err := testing_put.User(t.Context(), users, &userdomain.User{
		ID: id, TenantID: tenantID, PreferredUsername: "owner-" + id, CreatedAt: now, UpdatedAt: now,
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive},
	}); err != nil {
		t.Fatalf("seed owner: %v", err)
	}
	return id
}

// ensureClient は、Agent の資格情報として束縛するクライアントを、なければ作る。
//
//nolint:contextcheck,nolintlint // テストの文脈で照会するので、呼び出し側の文脈は引き継がない。
func ensureClient(t *testing.T, tenantID, id string) {
	t.Helper()
	clients := oauth2.NewPostgresModule(rows.Isolated(t)).ClientRepo
	found, err := clients.FindByID(t.Context(), tenantID, id)
	if err != nil {
		t.Fatalf("find client: %v", err)
	}
	if found != nil {
		return
	}
	now := pgtest.Now()
	if err := testing_oauth2.PutClient(t.Context(), clients, &oauthdomain.OAuth2Client{
		TenantID: tenantID, ClientID: id, ClientType: spec.ClientConfidential,
		GrantTypes:               []spec.GrantType{spec.GrantClientCredentials},
		TokenEndpointAuthMethod:  oauthdomain.AuthMethodClientSecretBasic,
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
		FapiProfile:              oauthdomain.FapiNone,
		CreatedAt:                now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("seed client: %v", err)
	}
}
