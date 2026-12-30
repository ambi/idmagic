package usecases_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
	"github.com/ambi/idmagic/idmagic/wsfederation"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
	wsfedusecases "github.com/ambi/idmagic/idmagic/wsfederation/internal/usecases"
)

const aliceID = "0b6f1c1e-6a0a-4f57-9d2d-5b7f3c2a9e10"

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }

//spec:covers REQ-WSFEDERATION-002: 別方式の既存セッションは WIA の要求を満たさず、HTTP が Kerberos を試せるよう要求を引き渡す。
func TestWIAWithPasswordSessionRequiresKerberos(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	tenantID := tenantports.TenantID(ctx)
	db := rows.Isolated(t)
	users := idmanagement.NewPostgresModule(db).UserRepo
	if err := testing_put.User(ctx, users, &userdomain.User{ID: aliceID, TenantID: tenantID, PreferredUsername: "alice", Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}, CreatedAt: time.Now(), UpdatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	parties := wsfederation.NewPostgresModule(db).RPRepo
	if err := parties.Create(ctx, &wsfeddomain.WsFedRelyingParty{TenantID: tenantID, Wtrealm: "urn:rp", ReplyURLs: []string{"https://rp.example/wsfed"}, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	service := wsfedusecases.SignInService{RPRepo: parties, UserRepo: users}
	outcome, err := service.Issue(ctx, wsfedusecases.SignInInput{TenantID: tenantID, Request: wsfeddomain.WsFedSignInRequest{Wa: wsfeddomain.WaSignIn, Wtrealm: "urn:rp", Wauth: "urn:federation:authentication:windows"}, Authn: &authdomain.AuthenticationContext{UserID: aliceID, AMR: []string{"pwd"}, AuthTime: time.Now().Unix()}})
	if err != nil || outcome.Kind != wsfedusecases.SignInNeedKerberos {
		t.Fatalf("outcome=%+v err=%v", outcome, err)
	}
}
