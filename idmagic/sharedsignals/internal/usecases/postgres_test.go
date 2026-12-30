package usecases_test

import (
	"os"
	"testing"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/oauth2"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"

	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/sharedsignals"
)

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

// ssStores は、そのテストのデータベースを使う Shared Signals の保存先を返す。
func ssStores(t *testing.T) sharedsignals.Module {
	t.Helper()
	return sharedsignals.NewPostgresModule(rows.Isolated(t))
}

// ensureStream は、設定と配送の親になる送信ストリームを、なければ作る。
func ensureStream(t *testing.T, tenantID, id string) {
	t.Helper()
	streams := ssStores(t).StreamRepo
	found, err := streams.FindByID(t.Context(), tenantID, id)
	if err != nil {
		t.Fatalf("find stream: %v", err)
	}
	if found != nil {
		return
	}
	if err := streams.Create(t.Context(), &ssdomain.SsfStream{
		ID: id, TenantID: tenantID, Direction: ssdomain.SsfStreamDirectionTransmit, Status: ssdomain.SsfStreamStatusEnabled,
		EventTypes: ssdomain.TransmittableEventTypes, CreatedAt: pgtest.Now(),
	}); err != nil {
		t.Fatalf("seed stream: %v", err)
	}
}

// ensureOwner は、Agent の所有者になる利用者を、なければ作る。
//
//nolint:contextcheck,nolintlint // テストの文脈で照会するので、呼び出し側の文脈は引き継がない。
func ensureOwner(t *testing.T, tenantID, id string) {
	t.Helper()
	users := idmanagement.NewPostgresModule(rows.Isolated(t)).UserRepo
	found, err := users.FindBySubIncludingDeleted(t.Context(), id)
	if err != nil {
		t.Fatalf("find owner: %v", err)
	}
	if found != nil {
		return
	}
	now := pgtest.Now()
	if err := testing_put.User(t.Context(), users, &userdomain.User{
		ID: id, TenantID: tenantID, PreferredUsername: "owner-" + id, CreatedAt: now, UpdatedAt: now,
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive},
	}); err != nil {
		t.Fatalf("seed owner: %v", err)
	}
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
